/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package export writes the things of the instance into archives.
//
// The upstream backend writes them in the queues of its workers, and the files
// of the archives land in the drive of the account that asked for them. The
// port does the work in the process itself, so that the archive lands in the
// drive right away.
package export

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/avatardecoration"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// extensions holds the extension of the kinds of the images of the emojis.
//
// The rules are the ones of the mime-types of the upstream backend, which name
// the extension of the kind of the contents.
var extensions = map[string]string{
	"image/png":     "png",
	"image/jpeg":    "jpg",
	"image/gif":     "gif",
	"image/webp":    "webp",
	"image/svg+xml": "svg",
	"image/apng":    "apng",
	"image/avif":    "avif",
}

// Service writes the archives of the instance.
type Service struct {
	pool          *db.Pool
	cfg           *config.Config
	emojis        *emoji.Service
	decorations   *avatardecoration.Service
	files         *drive.Service
	notifications *notification.Service
}

// NewService returns a Service that writes the archives of the instance.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, registries ...*drive.StorageRegistry) *Service {
	var registry *drive.StorageRegistry
	if len(registries) != 0 {
		registry = registries[0]
	}
	return &Service{
		pool:          pool,
		cfg:           cfg,
		emojis:        emoji.NewService(pool, queries),
		decorations:   avatardecoration.New(pool, queries),
		files:         drive.NewServiceWithStorageRegistry(pool, queries, cfg, nil, registry),
		notifications: notification.NewService(pool, queries, cfg),
	}
}

// CustomEmojisOptions describes an export of the custom emojis.
type CustomEmojisOptions struct {
	// User is the account the archive belongs to.
	User *sqlc.User
}

// CustomEmojisResult tells what an export of the custom emojis did.
type CustomEmojisResult struct {
	// File is the archive in the drive of the account.
	File *sqlc.DriveFile
	// Exported is the number of the emojis whose image is in the archive.
	Exported int
	// Missing is the number of the emojis whose image the archive misses.
	Missing int
	// Failures lists the emojis whose image the archive does not hold and
	// why, so that an omission is never silent.
	Failures []CustomEmojiExportFailure
}

// CustomEmojiExportFailure tells why the image of an emoji is not in the
// archive.
type CustomEmojiExportFailure struct {
	// FileName is the name of the image in the archive.
	FileName string
	// Name is the name of the emoji.
	Name string
	// Reason is the reason the image was left out.
	Reason string
}

// CustomEmojis writes an archive with the custom emojis of the instance.
//
// The rules are the ones of the upstream ExportCustomEmojisProcessorService:
// the archive holds a meta that names the emojis and the images of them, the
// images that may not be read are left out, and the archive lands in the drive
// of the account.
func (s *Service) CustomEmojis(ctx context.Context, opts CustomEmojisOptions) (*CustomEmojisResult, error) {
	if opts.User == nil {
		return nil, fmt.Errorf("export: the archive has no owner")
	}

	emojis, err := s.emojis.All(ctx)
	if err != nil {
		return nil, err
	}

	if len(emojis) > emoji.ImportRecordCountLimit {
		return nil, fmt.Errorf("export: the instance holds %d emojis, more than the import accepts (%d)",
			len(emojis), emoji.ImportRecordCountLimit)
	}

	archive, err := newArchiveWriter()
	if err != nil {
		return nil, err
	}
	path := archive.path
	closed := false
	defer func() {
		if !closed {
			archive.discard()
		}
	}()

	records := make([]exportRecord, 0, len(emojis))
	failures := []CustomEmojiExportFailure{}
	exported := 0
	missing := 0
	readTotal := int64(0)

	for index, e := range emojis {
		// The name of the file of the archive is independent of the name of
		// the emoji, so that every name the instance accepts - the names of
		// the Chinese and Japanese scripts and the names with + or - - is
		// exported as it is.
		fileName := fmt.Sprintf("emoji_%d%s", index+1, extension(e.Type))
		fail := func(reason string) {
			missing++
			failures = append(failures, CustomEmojiExportFailure{
				FileName: fileName,
				Name:     e.Name,
				Reason:   reason,
			})
		}

		var downloaded bool
		switch {
		case readTotal >= emoji.ImportImageTotalLimit:
			fail("the images of the archive are bigger than the import accepts")
		default:
			reader, size, _, err := s.openImage(ctx, e.OriginalURL)
			if err != nil {
				fail(err.Error())
				break
			}
			if size > emoji.ImportFileSizeLimit {
				_ = reader.Close()
				fail("the image of the emoji is bigger than the import accepts")
				break
			}
			if readTotal+size > emoji.ImportImageTotalLimit {
				_ = reader.Close()
				fail("the images of the archive are bigger than the import accepts")
				break
			}
			if err := archive.add(fileName, reader, size); err != nil {
				_ = reader.Close()
				return nil, err
			}
			if err := reader.Close(); err != nil {
				return nil, fmt.Errorf("export: close the image %q: %w", e.Name, err)
			}
			readTotal += size
			downloaded = true
			exported++
		}

		records = append(records, exportRecord{
			FileName:   fileName,
			Downloaded: downloaded,
			Emoji:      exportEmojiOf(e),
		})
	}

	meta := exportMeta{
		MetaVersion: 2,
		Host:        s.host(),
		ExportedAt:  time.Now().String(),
		Emojis:      records,
	}

	if err := archive.addMeta(meta); err != nil {
		return nil, err
	}
	if err := archive.close(); err != nil {
		return nil, err
	}
	closed = true
	defer os.Remove(path)

	// A backup that the import may not read is no backup. The archive itself
	// has to fit the limit the import reads.
	if info, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("export: inspect the archive: %w", err)
	} else if info.Size() > emoji.ImportArchiveSizeLimit {
		return nil, fmt.Errorf("export: the archive is bigger than the import accepts")
	}

	file, err := s.files.Create(ctx, drive.CreateOptions{
		User:  opts.User,
		Path:  path,
		Name:  "custom-emojis-" + time.Now().Format("2006-01-02-15-04-05") + ".zip",
		Force: true,
	})
	if err != nil {
		return nil, err
	}

	// The upstream backend tells the account that the archive is ready.
	if err := s.notifications.Create(ctx, opts.User.ID, sqlc.Notification{
		Type:           "exportCompleted",
		ExportedEntity: "customEmoji",
		FileID:         file.ID,
	}); err != nil {
		return nil, err
	}

	return &CustomEmojisResult{
		File:     file,
		Exported: exported,
		Missing:  missing,
		Failures: failures,
	}, nil
}

// host returns the address of the instance.
func (s *Service) host() string {
	if s.cfg == nil {
		return ""
	}
	return s.cfg.Host
}

// openImage opens the image of an emoji out of the drive of the instance.
//
// The upstream backend reads the image over the network, and the port reads it
// out of the drive, which holds the same file.
func (s *Service) openImage(ctx context.Context, url string) (io.ReadCloser, int64, *string, error) {
	file, err := s.files.FindFileByURL(ctx, url)
	if err != nil {
		return nil, 0, nil, err
	}
	if file == nil {
		return nil, 0, nil, fmt.Errorf("export: the drive holds no file with the address %q", url)
	}
	if file.AccessKey == nil || *file.AccessKey == "" {
		return nil, 0, nil, fmt.Errorf("export: the file %q has no key", file.ID)
	}

	kind := file.Type
	reader, size, err := s.files.OpenOriginal(ctx, file)
	if err != nil {
		return nil, 0, nil, err
	}
	if size >= 0 {
		return reader, size, &kind, nil
	}

	// Some storages do not report the size of an object. Spool that image to
	// a temporary file so that the archive still streams and the limits of
	// the import are checked before an entry is written.
	temp, err := os.CreateTemp("", "miuno-emoji-image-*")
	if err != nil {
		_ = reader.Close()
		return nil, 0, nil, fmt.Errorf("export: buffer the image %q: %w", url, err)
	}
	tempPath := temp.Name()
	written, copyErr := io.Copy(temp, io.LimitReader(reader, emoji.ImportFileSizeLimit+1))
	_ = reader.Close()
	if copyErr != nil {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return nil, 0, nil, copyErr
	}
	if written > emoji.ImportFileSizeLimit {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return nil, 0, nil, fmt.Errorf("the image of the emoji is bigger than the import accepts")
	}
	if _, err := temp.Seek(0, io.SeekStart); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return nil, 0, nil, fmt.Errorf("export: buffer the image %q: %w", url, err)
	}
	return &tempReadCloser{File: temp, path: tempPath}, written, &kind, nil
}

// tempReadCloser removes the temporary file when the reader is closed.
type tempReadCloser struct {
	*os.File
	path string
}

// Close closes and removes the temporary file.
func (t *tempReadCloser) Close() error {
	err := t.File.Close()
	_ = os.Remove(t.path)
	return err
}

// extension returns the extension of the name of the image of an emoji.
//
// The rules are the ones of the upstream mime-types: the kind of the contents
// names the extension, and an unknown kind of the contents names none.
func extension(kind *string) string {
	if kind == nil {
		return ".png"
	}
	ext, ok := extensions[*kind]
	if !ok {
		return ""
	}
	return "." + ext
}

// exportMeta is the meta of an archive of the custom emojis.
//
// The rules are the ones of the upstream ExportCustomEmojisProcessorService,
// which writes the meta of the archive in this form.
type exportMeta struct {
	// MetaVersion is the version of the meta.
	MetaVersion int `json:"metaVersion"`
	// Host is the address of the instance the emojis come from.
	Host string `json:"host"`
	// ExportedAt is the moment the archive was made.
	ExportedAt string `json:"exportedAt"`
	// Emojis lists the emojis of the archive.
	Emojis []exportRecord `json:"emojis"`
}

// exportRecord is one emoji of the meta of an archive.
type exportRecord struct {
	// FileName is the name of the image of the emoji in the archive.
	FileName string `json:"fileName"`
	// Downloaded reports whether the image of the emoji is in the archive.
	Downloaded bool `json:"downloaded"`
	// Emoji holds the row of the emoji.
	Emoji exportEmoji `json:"emoji"`
}

// exportEmoji is the row of an emoji of the meta of an archive.
type exportEmoji struct {
	// ID is the identifier of the emoji.
	ID string `json:"id"`
	// UpdatedAt is the moment the emoji changed.
	UpdatedAt string `json:"updatedAt"`
	// Name is the name of the emoji.
	Name string `json:"name"`
	// OriginalURL is the address the emoji had before it was moved.
	OriginalURL string `json:"originalUrl"`
	// Type is the kind of the contents of the emoji.
	Type *string `json:"type"`
	// Aliases lists the other names of the emoji.
	Aliases []string `json:"aliases"`
	// Category is the category of the emoji.
	Category *string `json:"category"`
	// PublicURL is the address of the emoji.
	PublicURL string `json:"publicUrl"`
	// License is the license of the emoji.
	License *string `json:"license"`
	// LocalOnly keeps the emoji on this instance.
	LocalOnly bool `json:"localOnly"`
	// IsSensitive marks the emoji as sensitive.
	IsSensitive bool `json:"isSensitive"`
	// RoleIDs lists the roles that may use the emoji as a reaction.
	RoleIDs []string `json:"roleIdsThatCanBeUsedThisEmojiAsReaction"`
}

// exportEmojiOf renders the row of an emoji for the meta of an archive.
func exportEmojiOf(e *emoji.Detailed) exportEmoji {
	aliases := e.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	roleIDs := e.RoleIDs
	if roleIDs == nil {
		roleIDs = []string{}
	}

	return exportEmoji{
		ID:          e.ID,
		UpdatedAt:   e.UpdatedAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		Name:        e.Name,
		OriginalURL: e.OriginalURL,
		Type:        e.Type,
		Aliases:     aliases,
		Category:    e.Category,
		PublicURL:   e.PublicURL,
		License:     e.License,
		LocalOnly:   e.LocalOnly,
		IsSensitive: e.IsSensitive,
		RoleIDs:     roleIDs,
	}
}

// archiveWriter streams the entries of an archive to a file of the disk.
type archiveWriter struct {
	file *os.File
	path string
	zip  *zip.Writer
}

// newArchiveWriter creates an empty archive file.
func newArchiveWriter() (*archiveWriter, error) {
	file, err := os.CreateTemp("", "miuno-emojis-*.zip")
	if err != nil {
		return nil, fmt.Errorf("export: create the archive: %w", err)
	}
	return &archiveWriter{
		file: file,
		path: file.Name(),
		zip:  zip.NewWriter(file),
	}, nil
}

// add streams the contents of an image into the archive.
func (a *archiveWriter) add(name string, reader io.Reader, size int64) error {
	entry, err := a.zip.Create(name)
	if err != nil {
		return fmt.Errorf("export: write the image %q of the archive: %w", name, err)
	}
	written, err := io.Copy(entry, io.LimitReader(reader, size+1))
	if err != nil {
		return fmt.Errorf("export: write the image %q of the archive: %w", name, err)
	}
	if written != size {
		return fmt.Errorf("export: the image %q of the archive changed while it was written", name)
	}
	return nil
}

// addMeta writes the meta of the archive.
func (a *archiveWriter) addMeta(meta any) error {
	content, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("export: write the meta of the archive: %w", err)
	}
	entry, err := a.zip.Create("meta.json")
	if err != nil {
		return fmt.Errorf("export: write the meta of the archive: %w", err)
	}
	if _, err := entry.Write(content); err != nil {
		return fmt.Errorf("export: write the meta of the archive: %w", err)
	}
	return nil
}

// close finishes the archive.
func (a *archiveWriter) close() error {
	if err := a.zip.Close(); err != nil {
		a.discard()
		return fmt.Errorf("export: close the archive: %w", err)
	}
	if err := a.file.Close(); err != nil {
		a.discard()
		return fmt.Errorf("export: close the archive: %w", err)
	}
	return nil
}

// discard closes and removes the unfinished archive.
func (a *archiveWriter) discard() {
	_ = a.zip.Close()
	_ = a.file.Close()
	_ = os.Remove(a.path)
}
