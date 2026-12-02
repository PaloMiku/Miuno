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
	"io"
	"log/slog"
	"os"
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

func newUploadObject(store storage.Store, prefix, mime, name string, content io.ReadSeeker) (uploadObject, error) {
	var id string
	var err error
	if store.Kind() == "s3" {
		id, err = newUUID()
		id += keyExtension(mime, name)
	} else {
		id, err = NewKey()
	}
	if err != nil {
		return uploadObject{}, err
	}
	key := store.Key(prefix + id)
	return uploadObject{key: key, url: store.URL(key), mime: mime, name: name, content: content}, nil
}

func (s *Service) createStoredFile(ctx context.Context, opts CreateOptions, info *fileInfo, instance *meta.Meta, name string, folderID *string) (*sqlc.DriveFile, bool, error) {
	store, err := s.defaultStore(instance)
	if err != nil {
		return nil, false, err
	}
	content, err := os.Open(opts.Path)
	if err != nil {
		return nil, false, fmt.Errorf("drive: open upload: %w", err)
	}
	defer content.Close()

	original, err := newUploadObject(store, "", info.mime, name, content)
	if err != nil {
		return nil, false, err
	}
	file := &sqlc.DriveFile{
		ID: mid.AID(time.Now()), UserID: userIDOf(opts), FolderID: folderID,
		MD5: info.md5, Name: name, Type: info.mime, Size: int32(info.size),
		Comment: opts.Comment, Properties: info.properties, Blurhash: info.blurhash,
		StoredInternal: store.Kind() == "local", URL: original.url, AccessKey: &original.key,
		IsSensitive: opts.Sensitive || info.forced, MaybeSensitive: info.sensitive, MaybePorn: info.porn,
	}

	alts, err := s.makeAlts(ctx, opts.Path, info.mime)
	if err != nil {
		return nil, false, err
	}
	objects := []uploadObject{original}
	if alts != nil && len(alts.thumbnail) > 0 {
		thumb, err := newUploadObject(store, thumbnailPrefix, alts.thumbnailType,
			CorrectFilename(name+".thumbnail", extensionOfKind(alts.thumbnailType)), bytes.NewReader(alts.thumbnail))
		if err != nil {
			return nil, false, err
		}
		file.ThumbnailAccessKey, file.ThumbnailURL = &thumb.key, &thumb.url
		objects = append(objects, thumb)
	}
	if alts != nil && len(alts.webpublic) > 0 {
		web, err := newUploadObject(store, webpublicPrefix, alts.webpublicType,
			CorrectFilename(name, extensionOfKind(alts.webpublicType)), bytes.NewReader(alts.webpublic))
		if err != nil {
			return nil, false, err
		}
		file.WebpublicAccessKey, file.WebpublicURL, file.WebpublicType = &web.key, &web.url, &alts.webpublicType
		objects = append(objects, web)
	}

	keys, urls := keysAndURLs(file)
	backendID, backendKind := store.ID(), store.Kind()
	if err := s.queries.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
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
			return nil, false, fmt.Errorf("drive: write storage object: %w", err)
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
			if matched, findErr := s.findByHash(ctx, info.md5, opts.User.ID); findErr == nil && matched != nil {
				return matched, false, nil
			}
		}
		return nil, false, err
	}
	return file, true, nil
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

func (s *Service) defaultStore(instance *meta.Meta) (storage.Store, error) {
	if instance.UseObjectStorage {
		return objectStoreOf(instance)
	}
	return localStoreOf(instance, s.instanceURL()), nil
}
