/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/storage"
	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

var ErrStorageLocationUnknown = errors.New("drive: storage location is unavailable")

// storeAt resolves a location without falling through to an unrelated default.
func (s *Service) storeAt(ctx context.Context, location sqlc.DriveStorage) (storage.Store, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	metas := s.metaSnapshots(instance)
	backendID := deref(location.BackendID)
	for _, snapshot := range metas {
		_, configured, hasInstances, err := readConfiguredStorage(snapshot.DriveStorageConfig)
		if err != nil {
			return nil, err
		}
		if hasInstances {
			for _, item := range configured.Instances {
				if item.ID != backendID || item.Kind != deref(location.BackendKind) {
					continue
				}
				return s.storage.Instance(item.Kind, instanceSettings(item.Config), s.instanceURL(), item.ID)
			}
		}
	}
	for _, snapshot := range metas {
		for _, store := range s.storage.StoresOfKind(snapshot, s.instanceURL(), deref(location.BackendKind)) {
			if store.ID() == backendID {
				return store, nil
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
		return s.localStore(ctx)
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
	reader, info, err := store.Open(ctx, key)
	if err != nil {
		return nil, storage.Info{}, withStoreContext(store, "open", err)
	}
	return contextualStoreReader{ReadCloser: reader, store: store, operation: "read"}, info, nil
}

func (s *Service) HeadObject(ctx context.Context, object *FileObject, key string) (storage.Info, error) {
	store, err := s.storeForRead(ctx, object, key)
	if err != nil {
		return storage.Info{}, err
	}
	info, err := store.Head(ctx, key)
	return info, withStoreContext(store, "head", err)
}

func (s *Service) OpenObjectRange(ctx context.Context, object *FileObject, key string, start, length int64) (io.ReadCloser, storage.Info, error) {
	store, err := s.storeForRead(ctx, object, key)
	if err != nil {
		return nil, storage.Info{}, err
	}
	reader, info, err := openStoreRange(ctx, store, key, start, length)
	if err != nil {
		return nil, storage.Info{}, withStoreContext(store, "open range", err)
	}
	return contextualStoreReader{ReadCloser: reader, store: store, operation: "read range"}, info, nil
}

func withStoreContext(store storage.Store, operation string, err error) error {
	if err == nil || store == nil {
		return err
	}
	return &publicstorage.OperationError{Provider: store.Kind(), BackendID: store.ID(), Operation: operation, Err: err}
}

type contextualStoreReader struct {
	io.ReadCloser
	store     storage.Store
	operation string
}

func (r contextualStoreReader) Read(buffer []byte) (int, error) {
	n, err := r.ReadCloser.Read(buffer)
	if err == io.EOF {
		return n, err
	}
	return n, withStoreContext(r.store, r.operation, err)
}

func (r contextualStoreReader) Close() error {
	return withStoreContext(r.store, "close", r.ReadCloser.Close())
}

func openStoreRange(ctx context.Context, store storage.Store, key string, start, length int64) (io.ReadCloser, storage.Info, error) {
	if start < 0 || length <= 0 || start > math.MaxInt64-(length-1) {
		return nil, storage.Info{}, publicstorage.ErrRangeNotSatisfiable
	}
	if ranged, ok := store.(publicstorage.RangeStore); ok {
		reader, info, err := ranged.OpenRange(ctx, key, start, length)
		if err == nil {
			if reader == nil {
				return nil, storage.Info{}, errors.New("drive: range store returned no reader")
			}
			if info.Size < 0 || start >= info.Size || length > info.Size-start {
				_ = reader.Close()
				return nil, storage.Info{}, publicstorage.ErrRangeNotSatisfiable
			}
			return readCloser{Reader: &exactRangeReader{reader: reader, remaining: length}, Closer: reader}, info, nil
		}
		if reader != nil {
			_ = reader.Close()
		}
		if !errors.Is(err, publicstorage.ErrUnsupported) {
			return nil, storage.Info{}, err
		}
	}

	reader, info, err := store.Open(ctx, key)
	if err != nil {
		return nil, storage.Info{}, err
	}
	if reader == nil {
		return nil, storage.Info{}, errors.New("drive: storage returned no reader")
	}
	if info.Size < 0 || start >= info.Size || length > info.Size-start {
		_ = reader.Close()
		return nil, storage.Info{}, publicstorage.ErrRangeNotSatisfiable
	}
	if start != 0 {
		if _, err := io.CopyN(io.Discard, reader, start); err != nil {
			_ = reader.Close()
			return nil, storage.Info{}, fmt.Errorf("drive: skip to byte range: %w", err)
		}
	}
	return readCloser{Reader: &exactRangeReader{reader: reader, remaining: length}, Closer: reader}, info, nil
}

type exactRangeReader struct {
	reader    io.Reader
	remaining int64
}

func (r *exactRangeReader) Read(buffer []byte) (int, error) {
	if r.remaining == 0 {
		return 0, io.EOF
	}
	if int64(len(buffer)) > r.remaining {
		buffer = buffer[:r.remaining]
	}
	n, err := r.reader.Read(buffer)
	r.remaining -= int64(n)
	if errors.Is(err, io.EOF) && r.remaining > 0 {
		return n, io.ErrUnexpectedEOF
	}
	return n, err
}

type readCloser struct {
	io.Reader
	io.Closer
}

// OpenOriginal opens the original contents of a file and reports its size.
//
// The caller owns the returned reader and closes it. A negative size means
// the storage did not report the size of the object.
func (s *Service) OpenOriginal(ctx context.Context, file *sqlc.DriveFile) (io.ReadCloser, int64, error) {
	key := deref(file.AccessKey)
	if key == "" || file.IsLink {
		return nil, 0, ErrStorageLocationUnknown
	}
	location, err := s.queries.DriveStorageOfFile(ctx, file.ID)
	if err != nil && !isMissing(err) {
		return nil, 0, err
	}
	object := &FileObject{File: *file}
	if err == nil {
		object.location = &location
	}
	reader, info, err := s.OpenObject(ctx, object, key)
	if err != nil {
		return nil, 0, err
	}
	return reader, info.Size, nil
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
		if err := s.CleanupExpiredUploadSessions(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("drive upload session cleanup could not process expired data", "error", err)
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
			return "pending", storageStatus(withStoreContext(store, "delete", err))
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
