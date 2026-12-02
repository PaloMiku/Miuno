/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/objectstorage"
	"github.com/PaloMiku/miuno/internal/storage"
)

var ErrStorageLocationUnknown = errors.New("drive: storage location is unavailable")

// storeAt resolves a location without falling through to an unrelated default.
func (s *Service) storeAt(ctx context.Context, location sqlc.DriveStorage) (storage.Store, error) {
	switch deref(location.BackendKind) {
	case "local":
		if s.storage.ID() == deref(location.BackendID) {
			return s.storage, nil
		}
		if s.cfg != nil {
			for _, folder := range s.cfg.Drive.PreviousFolders {
				store := storage.NewLocal(folder, s.cfg.URL)
				if store.ID() == deref(location.BackendID) {
					return store, nil
				}
			}
		}
	case "s3":
		instance, err := meta.Load(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		if store, err := objectStoreOf(instance); err == nil && store.ID() == deref(location.BackendID) {
			return store, nil
		}
		if s.cfg != nil {
			for _, previous := range s.cfg.Drive.PreviousS3 {
				store, err := storage.NewS3(objectstorage.Config{
					Endpoint: previous.Endpoint, Region: previous.Region, Bucket: previous.Bucket,
					AccessKey: previous.AccessKey, SecretKey: previous.SecretKey, UseSSL: previous.UseSSL,
					ForcePathStyle: previous.ForcePathStyle,
				})
				if err == nil && store.ID() == deref(location.BackendID) {
					return store, nil
				}
			}
		}
	}
	return nil, ErrStorageLocationUnknown
}

// FileObject pairs Drive metadata with its location from one database snapshot.
type FileObject struct {
	File     sqlc.DriveFile
	location *sqlc.DriveStorage
}

func (s *Service) FindObject(ctx context.Context, key string) (*FileObject, error) {
	row, err := s.queries.DriveFileAndStorageOfKey(ctx, key)
	if isMissing(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	object := &FileObject{File: row.DriveFile}
	if row.LocationFileID != nil {
		object.location = &sqlc.DriveStorage{
			BackendID: row.BackendID, BackendKind: row.BackendKind,
			ObjectKeys: row.ObjectKeys, State: deref(row.State),
		}
	}
	return object, nil
}

func (s *Service) storeForRead(ctx context.Context, object *FileObject, key string) (storage.Store, error) {
	file := &object.File
	if file.IsLink || !fileHasKey(file, key) {
		return nil, ErrStorageLocationUnknown
	}
	if object.location == nil && file.StoredInternal {
		// Historical local reads retain their existing path contract.
		return s.storage, nil
	}
	if object.location == nil || object.location.State != "ready" {
		return nil, ErrStorageLocationUnknown
	}
	for _, stored := range object.location.ObjectKeys {
		if stored == key {
			return s.storeAt(ctx, *object.location)
		}
	}
	return nil, ErrStorageLocationUnknown
}

func fileHasKey(file *sqlc.DriveFile, key string) bool {
	return key != "" && (key == deref(file.AccessKey) || key == deref(file.ThumbnailAccessKey) || key == deref(file.WebpublicAccessKey))
}

// OpenObject opens the original or a derivative of a stored Drive file.
func (s *Service) OpenObject(ctx context.Context, object *FileObject, key string) (io.ReadCloser, storage.Info, error) {
	store, err := s.storeForRead(ctx, object, key)
	if err != nil {
		return nil, storage.Info{}, err
	}
	return store.Open(ctx, key)
}

// ReadOriginal is for importers which already enforce file ownership and size.
func (s *Service) ReadOriginal(ctx context.Context, file *sqlc.DriveFile, limit int64) ([]byte, error) {
	key := deref(file.AccessKey)
	if key == "" || file.IsLink {
		return nil, ErrStorageLocationUnknown
	}
	location, err := s.queries.DriveStorageOfFile(ctx, file.ID)
	if err != nil && !isMissing(err) {
		return nil, err
	}
	object := &FileObject{File: *file}
	if err == nil {
		object.location = &location
	}
	reader, _, err := s.OpenObject(ctx, object, key)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	body, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("drive: storage object exceeds read limit")
	}
	return body, nil
}

func (s *Service) deleteFileRecord(ctx context.Context, id string) (*sqlc.DriveFile, error) {
	var removed *sqlc.DriveFile
	err := s.inTransaction(ctx, func(q *sqlc.Queries) error {
		// The reference path takes the advisory lock and then the Drive row.
		// Retirement must take them in the same order, or the two paths can
		// wait on each other.
		if err := q.DriveReferenceLock(ctx, id); err != nil {
			return err
		}
		file, err := q.DriveFileForDelete(ctx, id)
		if isMissing(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !file.IsLink {
			keys, urls := keysAndURLs(&file)
			// Keep the bytes because references outside the registry and older
			// snapshots can still name the published object. The location row is
			// read with a lock, after the Drive row and in the order of the
			// reference path, so a reference that committed after the snapshot
			// of the caller is seen rather than raced past.
			location, err := q.DriveStorageOfFileForUpdate(ctx, id)
			switch {
			case isMissing(err):
				if len(keys) != 0 {
					if err := q.DriveStorageRetainUnknown(ctx, sqlc.DriveStorageRetainUnknownParams{
						FileID: id, ObjectKeys: keys, PublicURLs: urls,
					}); err != nil {
						return err
					}
				}
			case err != nil:
				return err
			case location.State == "ready":
				references, err := q.DriveReferenceCount(ctx, id)
				if err != nil {
					return err
				}
				known, err := q.DriveStorageHasReferences(ctx, sqlc.DriveStorageHasReferencesParams{
					FileID: id, ObjectKeys: location.ObjectKeys, PublicURLs: location.PublicURLs,
				})
				if err != nil {
					return err
				}
				reason := "published_reclaim_disabled"
				if references > 0 || known {
					reason = "references_present"
				}
				if err := q.DriveStorageRetain(ctx, sqlc.DriveStorageRetainParams{
					FileID: id, FromState: "ready", Reason: &reason,
				}); err != nil {
					return err
				}
			default:
				return fmt.Errorf("drive: unexpected storage state for an existing file: %s", location.State)
			}
		}
		if err := q.DriveFileDelete(ctx, id); err != nil {
			return err
		}
		removed = &file
		return nil
	})
	return removed, err
}

const maxStorageAttempts = 6

// RunStorageRecovery reclaims proven unpublished writes. Older entries with
// ambiguous provenance stay retained for review.
func (s *Service) RunStorageRecovery(ctx context.Context, logger *slog.Logger) error {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if _, err := s.queries.DriveStorageRetainStaleWriting(ctx, 3600); err != nil && ctx.Err() == nil {
			logger.Warn("drive storage recovery could not review old reservations", "error", err)
		}
		for range 16 {
			found, err := s.recoverOne(ctx)
			if err != nil {
				if ctx.Err() == nil {
					logger.Warn("drive storage recovery could not process its journal")
				}
				break
			}
			if !found {
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// RequeueRetained retries compensation for a proven unpublished write.
func (s *Service) RequeueRetained(ctx context.Context, fileID string, reason *string) (bool, error) {
	rows, err := s.queries.DriveStorageRequeueRetained(ctx, sqlc.DriveStorageRequeueRetainedParams{
		FileID: fileID, Reason: reason,
	})
	if err != nil {
		return false, err
	}
	return rows == 1, nil
}

func (s *Service) recoverOne(ctx context.Context) (bool, error) {
	job, err := s.queries.DriveStorageClaim(ctx)
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var state, reason string
	delay := int32(0)
	if job.State != "pending" || !job.UnpublishedCompensation {
		state, reason = "retained", "reclaim_origin_unverified"
	} else if job.Attempts > maxStorageAttempts {
		state, reason = "failed", "attempts_exhausted"
	} else {
		workCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		state, reason = s.removeUnpublished(workCtx, job)
		if state == "pending" {
			if job.Attempts >= maxStorageAttempts {
				state = "failed"
			} else {
				delay = 5 << (job.Attempts - 1)
			}
		}
	}
	var detail *string
	if reason != "" {
		detail = &reason
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return true, s.queries.DriveStorageFinish(finishCtx, sqlc.DriveStorageFinishParams{
		FileID: job.FileID, Attempt: job.Attempts, State: state, Reason: detail, DelaySeconds: delay,
	})
}

func (s *Service) removeUnpublished(ctx context.Context, job sqlc.DriveStorage) (string, string) {
	if _, err := s.queries.DriveFileOfID(ctx, job.FileID); err == nil {
		return "retained", "published_drive_row"
	} else if !isMissing(err) {
		return "pending", "reference_check_failed"
	}
	references, err := s.queries.DriveReferenceCount(ctx, job.FileID)
	if err != nil {
		return "pending", "reference_check_failed"
	}
	known, err := s.queries.DriveStorageHasReferences(ctx, sqlc.DriveStorageHasReferencesParams{
		FileID: job.FileID, ObjectKeys: job.ObjectKeys, PublicURLs: job.PublicURLs,
	})
	if err != nil {
		return "pending", "reference_check_failed"
	}
	if references > 0 || known {
		return "retained", "referenced"
	}
	store, err := s.storeAt(ctx, job)
	if err != nil {
		return "pending", storageStatus(err)
	}
	for _, key := range job.ObjectKeys {
		if err := store.Delete(ctx, key); err != nil {
			return "pending", storageStatus(err)
		}
	}
	return "deleted", ""
}

func storageStatus(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrStorageLocationUnknown):
		return "backend_unavailable"
	case errors.Is(err, storage.ErrConfig):
		return "invalid_configuration"
	case errors.Is(err, storage.ErrAuth):
		return "access_denied"
	case errors.Is(err, storage.ErrConnection):
		return "connection_failed"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	default:
		return "operation_failed"
	}
}
