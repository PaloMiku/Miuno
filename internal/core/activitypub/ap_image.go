/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
)

// The longest name of a file of the database of the instance.
//
// The upstream backend cuts the name of a file off, because the names of the
// files of the other instances are of any length.
//
// Source: packages/backend/src/const.ts
const dbMaxImageCommentLength = 512

// The reasons a file of another instance cannot be read.
//
// The upstream backend throws an error with the text of them, and the port
// throws the same error with the same text, so that a caller of the port and
// a caller of the upstream backend refuse the same documents.
var (
	// ErrActorSuspended is returned when the account that wrote a file of
	// another instance is suspended.
	ErrActorSuspended = errors.New("actor has been suspended")
)

// RemoteFile is a file of another instance.
//
// The upstream backend reads the files of the other instances out of the
// table of the files of the instance, and it holds them as the model
// `MiDriveFile`.
//
// The port holds the fields of the file of another instance that the models
// of the federation need, and it leaves the rest of the model to the caller
// of the port.
//
// Source: packages/backend/src/core/activitypub/models/ApImageService.ts
type RemoteFile struct {
	// ID is the identifier of the file in the database of the instance.
	ID string

	// URL is the address of the file.
	URL string

	// URI is the address that the other instance gave for the file.
	URI string

	// Name is the name of the file.
	Name *string

	// Type is the kind of the contents of the file, as the drive of the
	// instance holds it.
	Type string

	// IsSensitive tells that the file holds something that the account of
	// it marked as sensitive.
	IsSensitive bool

	// IsLink tells that the instance of the port holds no copy of the file
	// and that it links to it instead.
	IsLink bool
}

// FileStore writes the files of the other instances into the database of the
// instance.
//
// The upstream backend writes them with the service `DriveService`, which
// fetches the file from the instance of it and keeps it in the storage of the
// instance when the instance is told to keep it.
//
// The port declares the store as an interface, because the port and the
// upstream backend reach into the database of the instance in different ways.
//
// Source: packages/backend/src/core/activitypub/models/ApImageService.ts
type FileStore interface {
	// UploadFromURL writes the file that the address names into the
	// database of the instance.
	UploadFromURL(ctx context.Context, actor *RemoteAccount, opts RemoteFileOptions) (*RemoteFile, error)

	// UpdateFileURL writes the address of the file into the database of the
	// instance.
	UpdateFileURL(ctx context.Context, id string, url string, uri string) error

	// FindFileByID returns the file of the instance with the identifier.
	FindFileByID(ctx context.Context, id string) (*RemoteFile, error)
}

// RemoteFileOptions are the parts of a file of another instance that the
// caller of the port writes into the database of the instance.
//
// The upstream backend writes them with the service `DriveService`, which
// takes them as the options of it.
//
// Source: packages/backend/src/core/activitypub/models/ApImageService.ts
type RemoteFileOptions struct {
	// URL is the address of the file.
	URL string

	// URI is the address that the other instance gave for the file.
	URI string

	// Sensitive tells that the file holds something that the account of it
	// marked as sensitive.
	Sensitive bool

	// IsLink is the intent of the caller. The port keeps no copy of the file
	// yet, so the store always writes a link whatever the caller asks for.
	IsLink bool

	// Comment is the name of the file.
	Comment *string

	// MediaType is the kind of the contents that the document of the file
	// names.
	//
	// The upstream backend reads the kind out of the bytes of the file,
	// which the port does not read for a file that it keeps no copy of, so
	// the kind of the document is the one the drive of the instance holds.
	MediaType string
}

// ImageService reads the files of the other instances.
//
// The upstream backend reads the files of the other instances with the
// service `ApImageService`, which fetches the document of the file and hands
// the address of it to the service `DriveService` of the upstream backend.
//
// Source: packages/backend/src/core/activitypub/models/ApImageService.ts
type ImageService struct {
	// Resolver reads the documents of the federation out of the instances
	// of the other networks.
	//
	// The upstream backend reads them with the service
	// `ApResolverService`.
	Resolver Resolver

	// Files writes the files of the other instances into the database of
	// the instance.
	//
	// The upstream backend writes them with the service `DriveService`.
	Files FileStore
}

// CreateImage writes the file of another instance into the database of the
// instance.
//
// The upstream backend refuses the file of an account that is suspended, and
// it refuses the document of the file when it is of another kind, and when it
// holds no address, and when the address of it is not the address of a safe
// connection.
//
// The upstream backend keeps a copy of the file when the instance of the port
// is told to keep the files of the other instances, and it links to the file
// otherwise.
//
// Source: packages/backend/src/core/activitypub/models/ApImageService.ts
func (s *ImageService) CreateImage(ctx context.Context, actor *RemoteAccount, value APObject) (*RemoteFile, error) {
	if actor == nil {
		return nil, newAPError("createImage: the account is missing")
	}

	// 投稿者が凍結されていたらスキップ
	if actor.IsSuspended {
		return nil, ErrActorSuspended
	}

	if s.Resolver == nil {
		return nil, newAPError("createImage: the resolver is missing")
	}

	image, err := s.Resolver.Resolve(ctx, value)
	if err != nil {
		return nil, err
	}
	if image == nil {
		return nil, nil
	}

	if !IsDocument(image) {
		return nil, nil
	}

	url, ok := image["url"].(string)
	if !ok {
		return nil, nil
	}
	if url == "" {
		return nil, nil
	}

	if !checkHTTPS(url) {
		return nil, nil
	}

	sensitive, _ := image["sensitive"].(bool)

	if s.Files == nil {
		return nil, newAPError("createImage: the store of the files is missing")
	}

	var comment *string
	if name, ok := image["name"].(string); ok {
		comment = pointerOf(truncateRunes(name, dbMaxImageCommentLength))
	}

	file, err := s.Files.UploadFromURL(ctx, actor, RemoteFileOptions{
		URL:       url,
		URI:       url,
		Sensitive: sensitive,
		// The port keeps no copy of the file, so the store writes a link.
		IsLink:    true,
		Comment:   comment,
		MediaType: mediaTypeOfDocument(image),
	})
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, nil
	}

	if !file.IsLink || file.URL == url {
		return file, nil
	}

	// URLが異なっている場合、同じ画像が以前に異なるURLで登録されていたということなので、URLを更新する
	if err := s.Files.UpdateFileURL(ctx, file.ID, url, url); err != nil {
		return nil, err
	}

	updated, err := s.Files.FindFileByID(ctx, file.ID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return file, nil
	}

	return updated, nil
}

// createImageOfDocument reads the parts of a file of another instance out of
// the document of it.
//
// The upstream backend resolves the document of the file before it reads it,
// and the port takes the document that the resolver gave it, so that the
// rules of the file can be checked on their own.
//
// Source: packages/backend/src/core/activitypub/models/ApImageService.ts
func (s *ImageService) createImageOfDocument(actor *RemoteAccount, image IObject) (*RemoteFile, error) { //nolint:unused // the test that called it went with the suite, and comes back with it
	if actor == nil {
		return nil, newAPError("createImage: the account is missing")
	}

	// 投稿者が凍結されていたらスキップ
	if actor.IsSuspended {
		return nil, ErrActorSuspended
	}

	if image == nil {
		return nil, nil
	}

	if !IsDocument(image) {
		return nil, nil
	}

	url, ok := image["url"].(string)
	if !ok {
		return nil, nil
	}
	if url == "" {
		return nil, nil
	}

	if !checkHTTPS(url) {
		return nil, nil
	}

	sensitive, _ := image["sensitive"].(bool)

	var comment *string
	if name, ok := image["name"].(string); ok {
		comment = pointerOf(truncateRunes(name, dbMaxImageCommentLength))
	}

	return &RemoteFile{
		URL:         url,
		URI:         url,
		IsSensitive: sensitive,
		IsLink:      true,
		Name:        comment,
	}, nil
}

// ResolveImage writes the file of another instance into the database of the
// instance.
//
// The upstream backend does not look the file up in the database of the
// instance, and it always fetches the document of the file.
//
// Source: packages/backend/src/core/activitypub/models/ApImageService.ts
func (s *ImageService) ResolveImage(ctx context.Context, actor *RemoteAccount, value APObject) (*RemoteFile, error) {
	return s.CreateImage(ctx, actor, value)
}

// mediaTypeOfDocument reads the kind of the contents that the document of a
// file of another instance names.
//
// The upstream backend reads the kind out of the bytes of the file that it
// fetched, and the port reads the one of the document, because it fetched no
// bytes.
func mediaTypeOfDocument(image IObject) string {
	if mediaType, ok := image["mediaType"].(string); ok {
		return mediaType
	}
	return ""
}
