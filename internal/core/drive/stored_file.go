/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/storage"
)

type uploadObject struct {
	key, url, mime, name string
	content              io.ReadSeeker
}

func newUploadObject(backend StorageBackend, store storage.Store, prefix, mime, name string, content io.ReadSeeker) (uploadObject, error) {
	id, err := backend.ObjectID(mime, name)
	if err != nil {
		return uploadObject{}, err
	}
	key := store.Key(prefix + id)
	return uploadObject{key: key, url: store.URL(key), mime: mime, name: name, content: content}, nil
}

func (s *Service) createStoredFile(ctx context.Context, opts CreateOptions, info *fileInfo, instance *meta.Meta, name string, folderID *string) (*sqlc.DriveFile, bool, error) {
	var backend StorageBackend
	var store storage.Store
	var err error
	if opts.StorageInstanceID != "" {
		backend, store, err = s.storageInstanceByID(ctx, instance, opts.StorageInstanceID)
	} else {
		backend, store, err = s.storageForPurpose(instance, opts.StoragePurpose)
	}
	if err != nil {
		return nil, false, err
	}
	content, err := os.Open(opts.Path)
	if err != nil {
		return nil, false, fmt.Errorf("drive: open upload: %w", err)
	}
	defer content.Close()

	original, err := newUploadObject(backend, store, "", info.mime, name, content)
	if err != nil {
		return nil, false, err
	}
	file := &sqlc.DriveFile{
		ID: mid.AID(time.Now()), UserID: userIDOf(opts), FolderID: folderID,
		MD5: info.md5, SHA256: info.sha256, Name: name, Type: info.mime, Size: int32(info.size),
		Comment: opts.Comment, Properties: info.properties, Blurhash: info.blurhash,
		StoredInternal: backend.StoredInternal(), URL: original.url, AccessKey: &original.key,
		IsSensitive: opts.Sensitive || info.forced, MaybeSensitive: info.sensitive, MaybePorn: info.porn,
	}

	alts, err := s.makeAltsWithPicture(ctx, opts.Path, info.mime, info.picture)
	info.releaseImageProcessing()
	if err != nil {
		return nil, false, err
	}
	objects := []uploadObject{original}
	if alts != nil && len(alts.thumbnail) > 0 {
		thumb, err := newUploadObject(backend, store, thumbnailPrefix, alts.thumbnailType,
			CorrectFilename(name+".thumbnail", extensionOfKind(alts.thumbnailType)), bytes.NewReader(alts.thumbnail))
		if err != nil {
			return nil, false, err
		}
		file.ThumbnailAccessKey, file.ThumbnailURL = &thumb.key, &thumb.url
		objects = append(objects, thumb)
	}
	if alts != nil && len(alts.webpublic) > 0 {
		web, err := newUploadObject(backend, store, webpublicPrefix, alts.webpublicType,
			CorrectFilename(name, extensionOfKind(alts.webpublicType)), bytes.NewReader(alts.webpublic))
		if err != nil {
			return nil, false, err
		}
		file.WebpublicAccessKey, file.WebpublicURL, file.WebpublicType = &web.key, &web.url, &alts.webpublicType
		objects = append(objects, web)
	}

	keys, urls := keysAndURLs(file)
	backendID, backendKind := store.ID(), store.Kind()
	if err := s.reserveStorage(ctx, store, sqlc.DriveStorageReserveParams{
		FileID: file.ID, BackendID: &backendID, BackendKind: &backendKind, ObjectKeys: keys, PublicURLs: urls,
	}); err != nil {
		return nil, false, fmt.Errorf("drive: reserve object keys: %w", err)
	}

	for _, object := range objects {
		err := store.Put(ctx, object.key, object.content, storage.Options{
			ContentType: objectContentType(object.mime), ContentDisposition: objectDisposition(object.name),
			CacheControl: objectCacheControl,
		})
		if err != nil {
			// The failed Put may have been applied, or the destination may be
			// occupied by an untracked legacy object. Preserve the journal.
			s.abandonUpload(ctx, file.ID, "put_outcome_unknown")
			return nil, false, fmt.Errorf("drive: write storage object: %w", withStoreContext(store, "put", err))
		}
	}

	err = s.inTransaction(ctx, func(q *sqlc.Queries) error {
		updated, err := q.DriveStorageMakeReady(ctx, file.ID)
		if err != nil {
			return err
		}
		if updated != 1 {
			return errors.New("drive: storage reservation is no longer active")
		}
		return insert(ctx, q, file)
	})
	if err != nil {
		// Enqueue only from writing. If COMMIT actually succeeded, ready and
		// Drive metadata became visible atomically and the job is untouched.
		s.abandonUpload(ctx, file.ID, "")
		if isDuplicateKey(err) && opts.User != nil {
			if matched, findErr := s.findByDigest(ctx, info.sha256, info.md5, opts.User.ID); findErr == nil && matched != nil {
				matches, matchErr := s.fileMatchesDigests(ctx, matched, info)
				if matchErr != nil {
					return nil, false, matchErr
				}
				if !matches {
					return nil, false, ErrFileDigestCollision
				}
				return matched, false, nil
			}
		}
		return nil, false, err
	}
	return file, true, nil
}

func (s *Service) reserveStorage(ctx context.Context, store storage.Store, params sqlc.DriveStorageReserveParams) error {
	return s.inTransaction(ctx, func(q *sqlc.Queries) error {
		if strings.HasPrefix(deref(params.BackendID), "store_") {
			configuredStore, hasConfig := store.(interface{ InstanceConfig() json.RawMessage })
			if !hasConfig {
				return ErrStorageInstanceChanged
			}
			if _, err := q.DriveStorageSettingsLock(ctx); err != nil {
				return err
			}
			encoded, err := q.MetaAdmin(ctx)
			if err != nil {
				return err
			}
			var settings struct {
				DriveStorageConfig json.RawMessage `json:"driveStorageConfig"`
			}
			if err := json.Unmarshal(encoded, &settings); err != nil {
				return err
			}
			rawConfigs := []json.RawMessage{s.configuredStorageConfig(settings.DriveStorageConfig)}
			if !jsonEqual(rawConfigs[0], settings.DriveStorageConfig) {
				rawConfigs = append(rawConfigs, settings.DriveStorageConfig)
			}
			valid := false
			var validationErr error
			for _, rawConfig := range rawConfigs {
				_, configured, hasInstances, err := readConfiguredStorage(rawConfig)
				if err != nil {
					validationErr = err
					continue
				}
				if !hasInstances {
					continue
				}
				for _, item := range configured.Instances {
					if item.ID != deref(params.BackendID) || item.Kind != deref(params.BackendKind) {
						continue
					}
					if !jsonEqual(item.Config, configuredStore.InstanceConfig()) {
						validationErr = ErrStorageInstanceChanged
						continue
					}
					valid = item.Enabled
					if !valid {
						// A session pins its selected instance. Disabling it blocks new
						// sessions but lets an already active session finish there.
						valid, err = q.DriveUploadSessionBackendReferenced(ctx, item.ID)
						if err != nil {
							return err
						}
					}
					break
				}
				if valid {
					break
				}
			}
			if validationErr != nil && !valid {
				return validationErr
			}
			if !valid {
				return ErrStorageInstanceNotFound
			}
		}
		return q.DriveStorageReserve(ctx, params)
	})
}

func (s *Service) abandonUpload(ctx context.Context, fileID, reason string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var err error
	if reason != "" {
		err = s.queries.DriveStorageRetain(ctx, sqlc.DriveStorageRetainParams{
			FileID: fileID, FromState: "writing", Reason: &reason,
		})
	} else {
		err = s.queries.DriveStorageEnqueue(ctx, sqlc.DriveStorageEnqueueParams{
			FileID: fileID, FromState: "writing",
		})
	}
	if err != nil {
		slog.Warn("drive storage compensation deferred", "file", fileID)
	}
}

func keysAndURLs(file *sqlc.DriveFile) ([]string, []string) {
	var keys, urls []string
	for _, pair := range []struct {
		key *string
		url string
	}{
		{file.AccessKey, file.URL}, {file.ThumbnailAccessKey, deref(file.ThumbnailURL)},
		{file.WebpublicAccessKey, deref(file.WebpublicURL)},
	} {
		if pair.key != nil && *pair.key != "" {
			keys = append(keys, *pair.key)
			urls = append(urls, pair.url)
		}
	}
	return keys, urls
}

func (s *Service) storageForPurpose(instance *meta.Meta, purpose string) (StorageBackend, storage.Store, error) {
	if instance == nil {
		return nil, nil, storage.ErrConfig
	}
	_, configured, hasInstances, err := readConfiguredStorage(instance.DriveStorageConfig)
	if err != nil {
		return nil, nil, err
	}
	var selected *configuredStorageInstance
	if purpose != "" {
		if !hasInstances {
			if s.configuresStorageProvider() {
				return s.storage.Current(instance, s.instanceURL())
			}
			return nil, nil, ErrStoragePurposeNotFound
		}
		for _, item := range configured.Instances {
			if !strings.EqualFold(strings.TrimSpace(item.Purpose), strings.TrimSpace(purpose)) {
				continue
			}
			if selected != nil {
				return nil, nil, ErrStoragePurposeAmbiguous
			}
			selected = &item
		}
		if selected == nil || !selected.Enabled {
			return nil, nil, ErrStoragePurposeNotFound
		}
	} else if hasInstances && configured.DefaultInstanceID != "" {
		for i := range configured.Instances {
			if configured.Instances[i].ID == configured.DefaultInstanceID {
				selected = &configured.Instances[i]
				break
			}
		}
		if selected == nil {
			return nil, nil, ErrStorageInstanceNotFound
		}
		if !selected.Enabled {
			return nil, nil, ErrStorageInstanceDefault
		}
	}
	if selected != nil {
		backend, ok := s.storage.ByKind(selected.Kind)
		if !ok {
			return nil, nil, ErrStorageBackendNotConfigured
		}
		store, err := s.storage.Instance(selected.Kind, instanceSettings(selected.Config), s.instanceURL(), selected.ID)
		return backend, store, err
	}
	return s.storage.Current(instance, s.instanceURL())
}

func (s *Service) storageInstanceByID(ctx context.Context, instance *meta.Meta, id string) (StorageBackend, storage.Store, error) {
	if instance == nil || id == "" {
		return nil, nil, ErrStorageInstanceNotFound
	}
	snapshots := []*meta.Meta{instance}
	if s.pool != nil {
		if database, err := meta.Load(ctx, s.pool); err == nil && database != instance {
			snapshots = append(snapshots, database)
		}
	}
	for _, snapshot := range snapshots {
		_, configured, hasInstances, err := readConfiguredStorage(snapshot.DriveStorageConfig)
		if err != nil {
			return nil, nil, err
		}
		if !hasInstances {
			continue
		}
		for _, item := range configured.Instances {
			if item.ID != id {
				continue
			}
			backend, ok := s.storage.ByKind(item.Kind)
			if !ok {
				return nil, nil, ErrStorageBackendNotConfigured
			}
			store, err := s.storage.Instance(item.Kind, instanceSettings(item.Config), s.instanceURL(), item.ID)
			return backend, store, err
		}
	}
	return nil, nil, ErrStorageInstanceNotFound
}
