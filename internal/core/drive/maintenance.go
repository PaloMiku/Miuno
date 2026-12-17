/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"crypto/md5" //nolint:gosec // The historical Drive compatibility digest.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/storage"
	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

type StorageCheck struct {
	BackendID    string                     `json:"backendId"`
	Kind         string                     `json:"kind"`
	Status       string                     `json:"status"`
	Capabilities publicstorage.Capabilities `json:"capabilities"`
}

func (s *Service) CheckStorage(ctx context.Context, kind string) StorageCheck {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	instance, err := s.loadMeta(ctx)
	if err != nil {
		return StorageCheck{Kind: kind, Status: storageStatus(err)}
	}
	backend, ok := s.storage.ByKind(kind)
	if !ok {
		return StorageCheck{Kind: kind, Status: storageStatus(ErrStorageLocationUnknown)}
	}
	settings, err := storageConfig(instance)
	if err != nil {
		return StorageCheck{Kind: kind, Status: storageStatus(err)}
	}
	store, err := backend.Current(settings, s.instanceURL())
	if err != nil {
		return StorageCheck{Kind: kind, Status: storageStatus(err)}
	}
	var capabilities publicstorage.Capabilities
	if provider, ok := store.(publicstorage.CapabilityReporter); ok {
		capabilities = provider.Capabilities()
	}
	return StorageCheck{BackendID: store.ID(), Kind: kind, Status: storageStatus(store.Health(ctx)), Capabilities: capabilities}
}

type StorageReviewItem struct {
	FileID string `json:"fileId"`
	Reason string `json:"reason"`
}

type StorageReview struct {
	Items      []StorageReviewItem `json:"items"`
	Next       string              `json:"next"`
	Backfilled int                 `json:"backfilled"`
}

// ReviewStorage examines a single legacy page. A location is bound only when
// the configured backend holds the original with the stored size and digest
// and every recorded derivative. A file whose address merely looks like a
// configured bucket is never bound from its URL.
func (s *Service) ReviewStorage(ctx context.Context, after string, limit int32, backfill bool) (StorageReview, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	limit = min(max(limit, 1), 50)
	files, err := s.queries.DriveStorageLegacyPage(ctx, sqlc.DriveStorageLegacyPageParams{AfterID: after, PageSize: limit})
	if err != nil {
		return StorageReview{}, err
	}

	result := StorageReview{Items: make([]StorageReviewItem, 0, len(files))}
	for i := range files {
		if files[i].LocationFileID != nil {
			continue
		}
		file := &files[i].DriveFile
		reason, store := s.auditLegacyFile(ctx, file)
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if store != nil && backfill {
			added, err := s.bindLegacyFile(ctx, file, store)
			if err != nil {
				return result, err
			}
			if added {
				result.Backfilled++
			}
		}
		result.Items = append(result.Items, StorageReviewItem{file.ID, reason})
	}
	if len(files) == int(limit) {
		result.Next = files[len(files)-1].DriveFile.ID
	}
	return result, nil
}

// auditLegacyFile tells why a file has no location and, when it can be
// verified, which configured store holds it.
func (s *Service) auditLegacyFile(ctx context.Context, file *sqlc.DriveFile) (string, storage.Store) {
	switch {
	case file.IsLink:
		return "external_link", nil
	case deref(file.AccessKey) == "":
		return "original_key_missing", nil
	case file.Size < 0 || file.Size > 64<<20:
		return "original_requires_manual_verification", nil
	}

	stores := s.legacyStores(ctx, file.StoredInternal)
	if len(stores) == 0 {
		return "historical_backend_unverified", nil
	}

	var matched storage.Store
	reason := "object_missing"
	for _, store := range stores {
		ok, why := s.verifyStoredFile(ctx, store, file)
		if ok {
			if matched != nil {
				return "location_ambiguous", nil
			}
			matched = store
			reason = why
			continue
		}
		if why != "object_missing" {
			reason = why
		}
	}
	if matched == nil {
		return reason, nil
	}
	if matched.Kind() == "local" {
		return "local_verified", matched
	}
	if matched.Kind() == "s3" {
		return "s3_verified", matched
	}
	return matched.Kind() + "_verified", matched
}

// legacyStores returns the configured stores whose legacy marker matches the
// file. The URL of the file is not consulted.
func (s *Service) legacyStores(ctx context.Context, internal bool) []storage.Store {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil
	}
	var stores []storage.Store
	seen := make(map[string]bool)
	for _, snapshot := range s.metaSnapshots(instance) {
		for _, store := range s.storage.StoresForLegacy(snapshot, s.instanceURL(), internal) {
			if store == nil || seen[store.ID()] {
				continue
			}
			seen[store.ID()] = true
			stores = append(stores, store)
		}
	}
	return stores
}

// verifyStoredFile checks the original and the derivatives against the row.
// It reads the original so that a file whose key survived but whose bytes were
// replaced is not accepted.
func (s *Service) verifyStoredFile(ctx context.Context, store storage.Store, file *sqlc.DriveFile) (bool, string) {
	key := deref(file.AccessKey)
	info, err := store.Head(ctx, key)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return false, "object_missing"
		}
		return false, storageStatus(err)
	}
	if info.Size != int64(file.Size) {
		return false, "original_size_mismatch"
	}

	body, opened, err := store.Open(ctx, key)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return false, "object_missing"
		}
		return false, storageStatus(err)
	}
	legacyDigest := md5.New() //nolint:gosec // Verifies the digest stored by legacy uploads.
	strongDigest := sha256.New()
	n, err := io.Copy(io.MultiWriter(legacyDigest, strongDigest), io.LimitReader(body, int64(file.Size)+1))
	closeErr := body.Close()
	if err != nil || closeErr != nil {
		return false, storageStatus(errors.Join(err, closeErr))
	}
	if n != int64(file.Size) || opened.Size != n || hex.EncodeToString(legacyDigest.Sum(nil)) != file.MD5 {
		return false, "original_content_mismatch"
	}
	if file.SHA256 != "" && hex.EncodeToString(strongDigest.Sum(nil)) != file.SHA256 {
		return false, "original_content_mismatch"
	}

	for _, derivative := range []*string{file.ThumbnailAccessKey, file.WebpublicAccessKey} {
		if deref(derivative) == "" {
			continue
		}
		if _, err := store.Head(ctx, *derivative); err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				return false, "derivative_missing"
			}
			return false, storageStatus(err)
		}
	}
	return true, "ok"
}

// bindLegacyFile records the store that verified the historical file. The
// transaction rereads the row and its keys, so a concurrent edit or delete is
// not bound to a stale result.
func (s *Service) bindLegacyFile(ctx context.Context, file *sqlc.DriveFile, store storage.Store) (bool, error) {
	keys, urls := keysAndURLs(file)
	var added bool
	err := s.inTransaction(ctx, func(q *sqlc.Queries) error {
		current, err := q.DriveFileForDelete(ctx, file.ID)
		if isMissing(err) {
			return nil
		}
		if err != nil {
			return err
		}
		currentKeys, currentURLs := keysAndURLs(&current)
		if current.IsLink || current.StoredInternal != file.StoredInternal || current.MD5 != file.MD5 ||
			current.Size != file.Size || !slices.Equal(keys, currentKeys) || !slices.Equal(urls, currentURLs) {
			return nil
		}
		id, kind := store.ID(), store.Kind()
		rows, err := q.DriveStorageRecordVerified(ctx, sqlc.DriveStorageRecordVerifiedParams{
			FileID: file.ID, BackendID: &id, BackendKind: &kind, ObjectKeys: keys, PublicURLs: urls,
		})
		added = rows == 1
		return err
	})
	return added, err
}

type StorageJobStatus struct {
	FileID    string `json:"fileId"`
	BackendID string `json:"backendId"`
	State     string `json:"state"`
	Attempts  int32  `json:"attempts"`
	Reason    string `json:"reason"`
}

func (s *Service) StorageJobs(ctx context.Context, state, after string, limit int32) ([]StorageJobStatus, error) {
	jobs, err := s.queries.DriveStorageList(ctx, sqlc.DriveStorageListParams{
		AfterID: after, State: state, PageSize: min(max(limit, 1), 50),
	})
	if err != nil {
		return nil, err
	}
	items := make([]StorageJobStatus, 0, len(jobs))
	for _, job := range jobs {
		items = append(items, StorageJobStatus{job.FileID, deref(job.BackendID), job.State, job.Attempts, deref(job.LastError)})
	}
	return items, nil
}
