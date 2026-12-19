/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/storage"
)

var ErrStorageChanged = errors.New("drive: storage location changed")

// DerivativeRepair tells what a repair of the pictures of a file did.
type DerivativeRepair struct {
	FileID   string `json:"fileId"`
	Status   string `json:"status"`
	Repaired bool   `json:"repaired"`
}

// RepairDerivatives rebuilds the thumbnail and the public copy of a moved or
// missing derivative. The original is read first; a missing original is
// reported and never turned into a success.
func (s *Service) RepairDerivatives(ctx context.Context, fileID string) (DerivativeRepair, error) {
	file, err := s.FindFile(ctx, fileID)
	if err != nil {
		return DerivativeRepair{FileID: fileID, Status: "lookup_failed"}, err
	}
	if file == nil {
		return DerivativeRepair{FileID: fileID, Status: "drive_missing"}, nil
	}
	if file.IsLink {
		return DerivativeRepair{FileID: fileID, Status: "external_link"}, nil
	}

	original, err := s.ReadOriginal(ctx, file, 128<<20)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) || errors.Is(err, ErrStorageLocationUnknown) {
			return DerivativeRepair{FileID: fileID, Status: "original_missing"}, nil
		}
		return DerivativeRepair{FileID: fileID, Status: "original_unavailable"}, err
	}

	path, err := writeTempContent(original)
	if err != nil {
		return DerivativeRepair{FileID: fileID, Status: "temporary_file_failed"}, err
	}
	defer os.Remove(path)

	alts, err := s.makeAlts(ctx, path, file.Type)
	if err != nil {
		return DerivativeRepair{FileID: fileID, Status: "derivative_failed"}, err
	}
	if alts == nil || (len(alts.thumbnail) == 0 && len(alts.webpublic) == 0) {
		return DerivativeRepair{FileID: fileID, Status: "not_needed"}, nil
	}

	location, err := s.queries.DriveStorageOfFile(ctx, fileID)
	if err != nil {
		if isMissing(err) {
			return DerivativeRepair{FileID: fileID, Status: "location_unknown"}, nil
		}
		return DerivativeRepair{FileID: fileID, Status: "location_failed"}, err
	}
	if location.State != "ready" {
		return DerivativeRepair{FileID: fileID, Status: "not_ready"}, nil
	}
	store, err := s.storeAt(ctx, location)
	if err != nil {
		return DerivativeRepair{FileID: fileID, Status: storageStatus(err)}, nil
	}
	backend, ok := s.storage.ByKind(deref(location.BackendKind))
	if !ok {
		return DerivativeRepair{FileID: fileID, Status: storageStatus(ErrStorageLocationUnknown)}, nil
	}

	updated := *file
	updated.ThumbnailAccessKey = nil
	updated.ThumbnailURL = nil
	updated.WebpublicAccessKey = nil
	updated.WebpublicURL = nil
	updated.WebpublicType = nil

	objects := make([]uploadObject, 0, 2)
	if len(alts.thumbnail) > 0 {
		thumbnail, err := newUploadObject(backend, store, thumbnailPrefix, alts.thumbnailType,
			CorrectFilename(file.Name+".thumbnail", extensionOfKind(alts.thumbnailType)), bytes.NewReader(alts.thumbnail))
		if err != nil {
			return DerivativeRepair{FileID: fileID, Status: "key_failed"}, err
		}
		updated.ThumbnailAccessKey, updated.ThumbnailURL = &thumbnail.key, &thumbnail.url
		objects = append(objects, thumbnail)
	}
	if len(alts.webpublic) > 0 {
		webpublic, err := newUploadObject(backend, store, webpublicPrefix, alts.webpublicType,
			CorrectFilename(file.Name, extensionOfKind(alts.webpublicType)), bytes.NewReader(alts.webpublic))
		if err != nil {
			return DerivativeRepair{FileID: fileID, Status: "key_failed"}, err
		}
		updated.WebpublicAccessKey, updated.WebpublicURL, updated.WebpublicType = &webpublic.key, &webpublic.url, &alts.webpublicType
		objects = append(objects, webpublic)
	}

	uploaded := make([]string, 0, len(objects))
	removeUploaded := func() {
		for _, key := range uploaded {
			if err := store.Delete(context.WithoutCancel(ctx), key); err != nil {
				slog.Warn("a new derivative of a repaired file stayed in the storage",
					"file", fileID, "key", key, "error", withStoreContext(store, "delete", err))
			}
		}
	}
	for _, object := range objects {
		err := store.Put(ctx, object.key, object.content, storage.Options{
			ContentType:        objectContentType(object.mime),
			ContentDisposition: objectDisposition(object.name),
			CacheControl:       objectCacheControl,
		})
		if err != nil {
			removeUploaded()
			return DerivativeRepair{FileID: fileID, Status: "upload_failed"}, withStoreContext(store, "put", err)
		}
		uploaded = append(uploaded, object.key)
	}

	newKeys, newURLs := keysAndURLs(&updated)
	err = s.inTransaction(ctx, func(q *sqlc.Queries) error {
		// The Drive row is locked before the location row, as the reference
		// and retirement paths do.
		rows, err := q.DriveFileDerivativesSet(ctx, sqlc.DriveFileDerivativesSetParams{
			FileID: fileID, ThumbnailKey: updated.ThumbnailAccessKey, ThumbnailURL: updated.ThumbnailURL,
			WebpublicKey: updated.WebpublicAccessKey, WebpublicURL: updated.WebpublicURL,
			WebpublicType: updated.WebpublicType,
		})
		if err != nil {
			return err
		}
		if rows != 1 {
			return ErrStorageChanged
		}
		rows, err = q.DriveStorageReplaceKeys(ctx, sqlc.DriveStorageReplaceKeysParams{
			FileID: fileID, ObjectKeys: newKeys, PublicURLs: newURLs,
			OldObjectKeys: location.ObjectKeys, OldPublicURLs: location.PublicURLs,
		})
		if err != nil {
			return err
		}
		if rows != 1 {
			return ErrStorageChanged
		}
		return nil
	})
	if err != nil {
		// A lost COMMIT acknowledgement can leave these keys published.
		return DerivativeRepair{FileID: fileID, Status: "commit_failed"}, err
	}

	// Previously published derivatives may still be referenced by URL.

	return DerivativeRepair{FileID: fileID, Status: "repaired", Repaired: true}, nil
}

// ReviewDerivatives checks a page of published files and, when asked, repairs
// the derivatives that are missing. It never reports a file whose original is
// missing as repaired.
func (s *Service) ReviewDerivatives(ctx context.Context, after string, limit int32, repair bool) (DerivativeReview, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	limit = min(max(limit, 1), 50)
	rows, err := s.queries.DriveStorageReadyPage(ctx, sqlc.DriveStorageReadyPageParams{AfterID: after, PageSize: limit})
	if err != nil {
		return DerivativeReview{}, err
	}

	result := DerivativeReview{Items: make([]DerivativeReviewItem, 0, len(rows))}
	for i := range rows {
		file := &rows[i].DriveFile
		location := sqlc.DriveStorage{
			FileID: rows[i].LocationFileID, BackendID: rows[i].LocationBackendID,
			BackendKind: rows[i].LocationBackendKind, ObjectKeys: rows[i].LocationObjectKeys,
			PublicURLs: rows[i].LocationPublicUrls, State: rows[i].LocationState,
		}
		item := DerivativeReviewItem{FileID: file.ID, Status: s.derivativeStatus(ctx, file, location)}
		if repair && (item.Status == "derivative_missing" || item.Status == "derivative_absent") {
			repaired, err := s.RepairDerivatives(ctx, file.ID)
			if err != nil {
				item.Status = repaired.Status
			} else {
				item.Status = repaired.Status
				item.Repaired = repaired.Repaired
				if repaired.Repaired {
					result.Repaired++
				}
			}
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		result.Items = append(result.Items, item)
	}
	if len(rows) == int(limit) {
		result.Next = rows[len(rows)-1].LocationFileID
	}
	return result, nil
}

type DerivativeReviewItem struct {
	FileID   string `json:"fileId"`
	Status   string `json:"status"`
	Repaired bool   `json:"repaired"`
}

type DerivativeReview struct {
	Items    []DerivativeReviewItem `json:"items"`
	Next     string                 `json:"next"`
	Repaired int                    `json:"repaired"`
}

func (s *Service) derivativeStatus(ctx context.Context, file *sqlc.DriveFile, location sqlc.DriveStorage) string {
	store, err := s.storeAt(ctx, location)
	if err != nil {
		return storageStatus(err)
	}
	original := deref(file.AccessKey)
	if original == "" {
		return "original_missing"
	}
	if _, err := store.Head(ctx, original); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return "original_missing"
		}
		return storageStatus(err)
	}
	recorded := false
	for _, key := range []*string{file.ThumbnailAccessKey, file.WebpublicAccessKey} {
		if deref(key) == "" {
			continue
		}
		recorded = true
		if _, err := store.Head(ctx, *key); err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				return "derivative_missing"
			}
			return storageStatus(err)
		}
	}
	if !recorded && strings.HasPrefix(file.Type, "image/") {
		return "derivative_absent"
	}
	return "ok"
}

// StorageReconciliation is a read-only report of the journal and the objects
// it names.
type StorageReconciliation struct {
	Items         []StorageReconcileItem `json:"items"`
	Next          string                 `json:"next"`
	DuplicateKeys []StorageDuplicateKey  `json:"duplicateKeys"`
}

type StorageReconcileItem struct {
	FileID string `json:"fileId"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

type StorageDuplicateKey struct {
	BackendID string `json:"backendId"`
	ObjectKey string `json:"objectKey"`
	Uses      int64  `json:"uses"`
}

// ReconcileStorage reports the differences it can prove from the database and
// the configured stores. It never writes.
func (s *Service) ReconcileStorage(ctx context.Context, after string, limit int32) (StorageReconciliation, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	limit = min(max(limit, 1), 50)
	rows, err := s.queries.DriveStorageReconcilePage(ctx, sqlc.DriveStorageReconcilePageParams{
		AfterID: after, PageSize: limit,
	})
	if err != nil {
		return StorageReconciliation{}, err
	}
	duplicates, err := s.queries.DriveStorageDuplicateKeys(ctx, limit)
	if err != nil {
		return StorageReconciliation{}, err
	}

	result := StorageReconciliation{
		Items:         make([]StorageReconcileItem, 0, len(rows)),
		DuplicateKeys: make([]StorageDuplicateKey, 0, len(duplicates)),
	}
	for _, item := range duplicates {
		result.DuplicateKeys = append(result.DuplicateKeys, StorageDuplicateKey{
			BackendID: deref(item.BackendID), ObjectKey: fmt.Sprint(item.ObjectKey), Uses: item.Uses,
		})
	}
	for i := range rows {
		row := &rows[i]
		location := &row.DriveStorage
		reason := ""
		switch {
		case row.FileIDOfDrive == nil:
			reason = "drive_row_missing"
		case location.State == "writing":
			if time.Since(location.NextAttempt.Time) > time.Hour {
				reason = "stale_writing"
			}
		case location.State == "pending" || location.State == "quarantined":
			if !location.NextAttempt.Time.After(time.Now()) {
				reason = "overdue_task"
			}
		case location.State == "failed":
			reason = "failed"
		case location.State == "retained":
			reason = "retained"
		case location.State == "deleted":
			reason = "deleted"
		case location.State == "ready":
			reason = s.reconcileReady(ctx, location, row)
		}
		if reason == "" {
			continue
		}
		result.Items = append(result.Items, StorageReconcileItem{
			FileID: location.FileID, State: location.State, Reason: reason,
		})
	}
	if len(rows) == int(limit) {
		result.Next = rows[len(rows)-1].DriveStorage.FileID
	}
	return result, nil
}

func (s *Service) reconcileReady(ctx context.Context, location *sqlc.DriveStorage, row *sqlc.DriveStorageReconcilePageRow) string {
	store, err := s.storeAt(ctx, *location)
	if err != nil {
		return storageStatus(err)
	}
	original := deref(row.AccessKey)
	if original == "" || location.ObjectKeys[0] != original {
		return "original_key_mismatch"
	}
	if _, err := store.Head(ctx, original); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return "object_missing"
		}
		return storageStatus(err)
	}
	for _, key := range []*string{row.ThumbnailAccessKey, row.WebpublicAccessKey} {
		if deref(key) == "" {
			continue
		}
		if _, err := store.Head(ctx, *key); err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				return "derivative_missing"
			}
			return storageStatus(err)
		}
	}
	return ""
}

// CacheReview classifies the rows of another instance. The port stores remote
// media as links rather than as cached bytes, so the review recommends keeping
// every row and never removes one.
type CacheReview struct {
	Items []CacheReviewItem `json:"items"`
	Next  string            `json:"next"`
}

type CacheReviewItem struct {
	FileID         string `json:"fileId"`
	Classification string `json:"classification"`
	Action         string `json:"action"`
}

func (s *Service) ReviewCache(ctx context.Context, after string, limit int32) (CacheReview, error) {
	limit = min(max(limit, 1), 50)
	files, err := s.queries.DriveFilesRemotePage(ctx, sqlc.DriveFilesRemotePageParams{
		AfterID: &after, Limit: limit,
	})
	if err != nil {
		return CacheReview{}, err
	}
	result := CacheReview{Items: make([]CacheReviewItem, 0, len(files))}
	for i := range files {
		file := &files[i]
		classification := "remote_object"
		switch {
		case file.IsLink:
			classification = "external_link"
		case file.StoredInternal:
			classification = "remote_stored_local"
		case deref(file.AccessKey) == "":
			classification = "remote_without_object"
		}
		result.Items = append(result.Items, CacheReviewItem{
			FileID: file.ID, Classification: classification, Action: "retain",
		})
	}
	if len(files) == int(limit) {
		result.Next = files[len(files)-1].ID
	}
	return result, nil
}

func writeTempContent(content []byte) (string, error) {
	file, err := os.CreateTemp("", "miuno-derivative-*")
	if err != nil {
		return "", err
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}
