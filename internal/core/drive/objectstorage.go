/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/filetype"
	"github.com/PaloMiku/miuno/internal/objectstorage"
	"github.com/PaloMiku/miuno/internal/storage"
)

const objectCacheControl = "max-age=31536000, immutable"

func objectStoreOf(instance *meta.Meta) (*storage.S3, error) {
	port := 0
	if instance.ObjectStoragePort != nil {
		port = *instance.ObjectStoragePort
	}

	return storage.NewS3(objectstorage.Config{
		UseSSL:         instance.ObjectStorageUseSSL,
		Endpoint:       deref(instance.ObjectStorageEndpoint),
		Region:         deref(instance.ObjectStorageRegion),
		AccessKey:      deref(instance.ObjectStorageAccessKey),
		SecretKey:      deref(instance.ObjectStorageSecretKey),
		Port:           port,
		Bucket:         deref(instance.ObjectStorageBucket),
		Prefix:         deref(instance.ObjectStoragePrefix),
		BaseURL:        deref(instance.ObjectStorageBaseURL),
		SetPublicRead:  instance.ObjectStorageSetPublicRead,
		ForcePathStyle: instance.ObjectStorageS3ForcePathStyle,
	})
}

// previousStoreOf opens a retained object storage location. The locations
// carry the same fields as the current one, so a file that was written to an
// older bucket is read with the address and the credentials it was written
// with.
func previousStoreOf(location meta.DriveS3Location) (*storage.S3, error) {
	return storage.NewS3(objectstorage.Config{
		Endpoint:       location.Endpoint,
		Region:         location.Region,
		Bucket:         location.Bucket,
		AccessKey:      location.AccessKey,
		SecretKey:      location.SecretKey,
		UseSSL:         location.UseSSL,
		ForcePathStyle: location.ForcePathStyle,
	})
}

func userIDOf(opts CreateOptions) *string {
	if opts.User == nil {
		return nil
	}
	return &opts.User.ID
}

// isDuplicateKey reports whether the database refused a row of the drive
// because a file of the same hash and owner is there.
//
// The index `drive_file_md5_user_unique` of the schema is what makes two
// uploads of one file by one account one file of the drive. An instance that
// was migrated before the index holds no such index, and the write is then a
// plain insert, which is what it was.
func isDuplicateKey(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// keyExtension returns the extension of the key of a file in the object
// storage.
//
// The rules are the ones of the upstream DriveService.save: the extension of
// the name of the file is the extension of the key, the kind of the contents
// names it when the name of the file holds none, and a kind the browser may
// not show leaves the key without an extension.
// keyExtension returns the extension of the key of a file in the object
// storage.
//
// The rules are the ones of the upstream DriveService.save: the extension of
// the key is the extension of the kind of the contents, and a kind the browser
// may not show leaves the key without an extension.
//
// The extension of the name of the file is not read: the name is written by the
// uploader, and the provider of the object storage tells the kind of an object
// by the extension of the key. An SVG that was named `page.png` was stored with
// the key of a PNG and the bytes of a page, and the provider served it as a page
// of the instance.
func keyExtension(mime, _ string) string {
	// The object storage of some providers tells the kind of the contents by
	// the extension of the key, so the key gets an extension only when the
	// browser may show the contents.
	if !filetype.IsBrowserSafe(mime) {
		return ""
	}

	ext := extensionOfKind(mime)
	if ext == "" {
		return ""
	}
	return "." + ext
}

// objectContentType returns the kind of the contents of an object.
//
// The rules are the ones of the upstream DriveService.upload: a picture that
// moves as a PNG is a PNG, and a kind the browser may not show is a stream of
// bytes.
func objectContentType(mime string) string {
	if mime == "image/apng" {
		return "image/png"
	}
	if !filetype.IsBrowserSafe(mime) {
		return "application/octet-stream"
	}
	return mime
}

// objectDisposition names an object of the object storage.
//
// The rules are the ones of the upstream DriveService.upload, which names the
// object with the name of the file.
func objectDisposition(name string) string {
	name = strings.ReplaceAll(name, `"`, "")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	return `inline; filename="` + name + `"`
}

// extensionOfKind returns the extension of a picture.
//
// The rules are the ones of the upstream misc/extension, which names the
// pictures the way the browser does.
// extensionOfKind returns the extension of a picture.
//
// The rules are the ones of the upstream misc/extension, which names the
// pictures the way the browser does.
func extensionOfKind(mime string) string {
	switch mime {
	case "image/png", "image/apng":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	case "image/avif":
		return "avif"
	case "image/svg+xml":
		return "svg"
	}

	// A kind that has no extension of its own keeps the key without one: an
	// extension of nothing is not the extension of the kind.
	return ""
}

// newUUID returns the identifier of a new file in the object storage.
//
// The rules are the ones of the upstream DriveService.save, which names every
// file of the object storage after an identifier of the fourth version of the
// universally unique identifier.
func newUUID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("drive: read the random bytes: %w", err)
	}

	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80

	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(buf[0:4]),
		hex.EncodeToString(buf[4:6]),
		hex.EncodeToString(buf[6:8]),
		hex.EncodeToString(buf[8:10]),
		hex.EncodeToString(buf[10:16])), nil
}
