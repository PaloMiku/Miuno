/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// fileStore writes the files of the other instances into the drive of the
// instance, as links to them.
//
// The upstream backend hands the files of the other instances to the service
// `DriveService`, which either fetches the contents and keeps a copy of them
// in the storage of the instance, or links to them. The port fetches no
// contents, so the store takes the branch of the link: the row of the file
// holds the address of the file on the instance that holds it, and the client
// of the port reads the picture there.
//
// The store lives beside the service of the federation rather than inside the
// domain of the drive, because the shapes of the files of the federation are
// the shapes of the package `activitypub`, and the domain of the drive is
// below the federation and may not depend on it.
//
// Source: packages/backend/src/core/DriveService.ts (addFile, the isLink
// branch)
type fileStore struct {
	// pool is the database of the instance.
	pool *db.Pool
}

// queries returns the compiled queries of the database of the instance.
func (s *fileStore) queries() *sqlc.Queries {
	return sqlc.New(s.pool)
}

// UploadFromURL writes the file that the address names into the drive of the
// instance.
//
// The rules are the ones of the upstream `DriveService.addFile` with
// `isLink: true`: the row holds the address of the file on the instance of
// it, the keys of the local proxy are made at random, the size of the file is
// zero because the instance read no byte of it, and the checks of the kind of
// the contents and of the room of the drive of the account are left out,
// because the upstream backend makes them for the files that the account
// stores bytes of only.
//
// The file that the instance holds at the same address for the same account
// is not written twice: the port looks the row up before it writes it, and
// when two activities race behind that lookup, the unique index refuses the
// second row and the store reads the row that the first activity wrote.
//
// Source: packages/backend/src/core/DriveService.ts
func (s *fileStore) UploadFromURL(ctx context.Context, actor *activitypub.RemoteAccount, opts activitypub.RemoteFileOptions) (*activitypub.RemoteFile, error) {
	if opts.URL == "" {
		return nil, nil
	}

	existing, err := s.findByURI(ctx, opts.URI, actor)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return remoteFileOf(existing), nil
	}

	// The keys of the local proxy are made at random, the way the upstream
	// backend makes them for a link: they name nothing in the storage of the
	// instance, and the server of the files of the instance refuses them.
	accessKey, err := drive.NewKey()
	if err != nil {
		return nil, err
	}
	thumbnailKey, err := drive.NewKey()
	if err != nil {
		return nil, err
	}
	webpublicKey, err := drive.NewKey()
	if err != nil {
		return nil, err
	}

	// The name of the file is the name that the document of it gave. The
	// upstream backend names a file without a name `untitled`, with the
	// extension of the kind of the contents, which the port cannot read,
	// because the port read no byte of the file.
	name := "untitled"
	if opts.Comment != nil && *opts.Comment != "" {
		name = *opts.Comment
	}

	// The kind of the contents is the one the document of the file named,
	// and the kind of a file without a document is unknown to the instance,
	// because it read no byte of the file.
	mediaType := opts.MediaType
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}

	file := &sqlc.DriveFile{
		ID:   mid.AID(time.Now()),
		MD5:  "",
		Name: name,
		Type: mediaType,

		// The size is zero because the instance read no byte of the file.
		Size: 0,

		Comment: opts.Comment,

		UserID: nullableUserID(actor),

		URL: opts.URL,
		Src: &opts.URL,
		URI: &opts.URI,

		AccessKey:          &accessKey,
		ThumbnailAccessKey: &thumbnailKey,
		WebpublicAccessKey: &webpublicKey,

		UserHost:       hostOfAccount(actor),
		StoredInternal: false,
		IsSensitive:    opts.Sensitive,

		// The port reads no byte of the file, so the row always links to it.
		// A row that is neither stored nor a link would answer no content from
		// both /files and /proxy.
		IsLink: true,
	}

	inserted, err := s.insertLinkFile(ctx, file)
	if err != nil {
		return nil, err
	}
	if inserted != nil {
		return remoteFileOf(inserted), nil
	}

	return remoteFileOf(file), nil
}

// UpdateFileURL writes the address of the file into the database of the
// instance.
//
// The upstream backend writes it when the file that was found for a note of
// another instance answers at another address than the one of the document of
// it, which means the instance had read the same picture before, at the
// address it held then.
func (s *fileStore) UpdateFileURL(ctx context.Context, id string, url string, uri string) error {
	if err := s.queries().FederationDriveFileURLSet(ctx, sqlc.FederationDriveFileURLSetParams{
		ID:  id,
		URL: url,
		URI: &uri,
	}); err != nil {
		return fmt.Errorf("federation: write the address of the file of another instance: %w", err)
	}
	return nil
}

// FindFileByID returns the file of the instance with the identifier.
func (s *fileStore) FindFileByID(ctx context.Context, id string) (*activitypub.RemoteFile, error) {
	file, err := s.queries().DriveFileOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: read the file of another instance: %w", err)
	}
	return remoteFileOf(&file), nil
}

// findByURI returns the file of the account that the address of the
// federation names.
//
// The upstream backend looks the file of a note of another instance up by the
// address of it and the account of it, and the port does the same.
func (s *fileStore) findByURI(ctx context.Context, uri string, actor *activitypub.RemoteAccount) (*sqlc.DriveFile, error) {
	file, err := s.queries().FederationDriveFileOfURIAndUser(ctx, sqlc.FederationDriveFileOfURIAndUserParams{
		URI:    &uri,
		UserID: nullableUserID(actor),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: read the file of another instance: %w", err)
	}
	return &file, nil
}

// insertLinkFile writes a link of a file of another instance into the
// database of the instance, and it answers the row that another writer put
// there when the unique index of the address and the owner refuses the
// second row.
//
// Source: packages/backend/src/core/DriveService.ts (addFile, the duplicate
// branch)
func (s *fileStore) insertLinkFile(ctx context.Context, file *sqlc.DriveFile) (*sqlc.DriveFile, error) {
	if err := s.queries().FederationDriveFileLinkCreate(ctx, sqlc.FederationDriveFileLinkCreateParams{
		ID:                 file.ID,
		UserID:             file.UserID,
		UserHost:           file.UserHost,
		MD5:                file.MD5,
		Name:               file.Name,
		Type:               file.Type,
		Size:               file.Size,
		Comment:            file.Comment,
		URL:                file.URL,
		AccessKey:          file.AccessKey,
		ThumbnailAccessKey: file.ThumbnailAccessKey,
		WebpublicAccessKey: file.WebpublicAccessKey,
		IsSensitive:        file.IsSensitive,
		IsLink:             file.IsLink,
		URI:                file.URI,
		Src:                file.Src,
	}); err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" &&
			pgError.ConstraintName == "drive_file_uri_user_unique" {
			if file.URI == nil {
				return nil, fmt.Errorf("federation: read the file of another instance: the index refused a row with no address")
			}
			existing, readErr := s.queries().FederationDriveFileOfURIAndUser(ctx, sqlc.FederationDriveFileOfURIAndUserParams{
				URI:    file.URI,
				UserID: file.UserID,
			})
			if errors.Is(readErr, pgx.ErrNoRows) {
				return nil, fmt.Errorf("federation: the index refused the file of another instance, but its row is gone")
			}
			if readErr != nil {
				return nil, fmt.Errorf("federation: read the file of another instance: %w", readErr)
			}
			return &existing, nil
		}
		return nil, fmt.Errorf("federation: write the file of another instance: %w", err)
	}
	return nil, nil
}

// remoteFileOf reads the file of another instance out of the row of the drive
// of the instance.
func remoteFileOf(file *sqlc.DriveFile) *activitypub.RemoteFile {
	if file == nil {
		return nil
	}

	out := &activitypub.RemoteFile{
		ID:          file.ID,
		URL:         file.URL,
		Type:        file.Type,
		IsSensitive: file.IsSensitive,
		IsLink:      file.IsLink,
		Name:        pointerOfString(file.Name),
	}

	if file.URI != nil {
		out.URI = *file.URI
	}

	return out
}

// nullableUserID returns the identifier of the account of the federation in
// the shape the column of the drive holds it, and nothing when the account is
// nothing.
func nullableUserID(actor *activitypub.RemoteAccount) *string {
	if actor == nil || actor.ID == "" {
		return nil
	}
	return &actor.ID
}

// hostOfAccount returns the name of the host of the account of the
// federation, and nothing when the account holds no host.
func hostOfAccount(actor *activitypub.RemoteAccount) *string {
	if actor == nil || actor.Host == "" {
		return nil
	}
	return &actor.Host
}

// momentOf returns the moment a column holds, and nothing when the column
// holds none.
//
// The rows of the tree hold their moments in the type of the driver, and the
// documents of the network hold them as the moments of the language, which
// are nothing when they are not there.
func momentOf(column pgtype.Timestamptz) *time.Time {
	if !column.Valid {
		return nil
	}
	moment := column.Time
	return &moment
}

// pointerOfString returns the address of a text.
func pointerOfString(value string) *string {
	return &value
}
