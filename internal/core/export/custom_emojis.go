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
	"os"
	"regexp"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// emojiNamePattern matches the name of a custom emoji.
//
// The rules are the ones of the upstream ExportCustomEmojisProcessorService:
// the name of an emoji holds letters, digits and underscores.
var emojiNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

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

	records := []exportRecord{}
	images := []exportImage{}
	exported := 0
	missing := 0

	for _, e := range emojis {
		// The upstream backend leaves out an emoji whose name may not be a
		// name of a file.
		if !emojiNamePattern.MatchString(e.Name) {
			continue
		}

		fileName := e.Name + extension(e.Type)

		content, err := s.image(ctx, e.OriginalURL)
		downloaded := err == nil
		if downloaded {
			images = append(images, exportImage{Name: fileName, Content: content})
			exported++
		} else {
			missing++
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

	path, err := writeArchive(meta, images)
	if err != nil {
		return nil, err
	}
	defer os.Remove(path)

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
	}, nil
}

// host returns the address of the instance.
func (s *Service) host() string {
	if s.cfg == nil {
		return ""
	}
	return s.cfg.Host
}

// image reads the image of an emoji out of the drive of the instance.
//
// The upstream backend reads the image over the network, and the port reads it
// out of the drive, which holds the same file.
func (s *Service) image(ctx context.Context, url string) ([]byte, error) {
	file, err := s.files.FindFileByURL(ctx, url)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, fmt.Errorf("export: the drive holds no file with the address %q", url)
	}
	if file.AccessKey == nil || *file.AccessKey == "" {
		return nil, fmt.Errorf("export: the file %q has no key", file.ID)
	}

	return s.files.ReadOriginal(ctx, file, int64(file.Size))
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

// exportImage is one image of an archive of the custom emojis.
type exportImage struct {
	// Name is the name of the file of the image in the archive.
	Name string
	// Content holds the contents of the image.
	Content []byte
}

// writeArchive writes the archive of the custom emojis to a file of the disk.
//
// The rules are the ones of the upstream ExportCustomEmojisProcessorService:
// the archive holds the meta of the emojis and the images of them.
func writeArchive(meta exportMeta, images []exportImage) (string, error) {
	content, err := json.Marshal(meta)
	if err != nil {
		return "", fmt.Errorf("export: write the meta of the archive: %w", err)
	}

	file, err := os.CreateTemp("", "miuno-emojis-*.zip")
	if err != nil {
		return "", fmt.Errorf("export: create the archive: %w", err)
	}
	path := file.Name()

	archive := zip.NewWriter(file)

	entry, err := archive.Create("meta.json")
	if err != nil {
		file.Close()
		os.Remove(path)
		return "", fmt.Errorf("export: write the meta of the archive: %w", err)
	}
	if _, err := entry.Write(content); err != nil {
		archive.Close()
		file.Close()
		os.Remove(path)
		return "", fmt.Errorf("export: write the meta of the archive: %w", err)
	}

	for _, image := range images {
		entry, err := archive.Create(image.Name)
		if err != nil {
			archive.Close()
			file.Close()
			os.Remove(path)
			return "", fmt.Errorf("export: write the image %q of the archive: %w", image.Name, err)
		}
		if _, err := entry.Write(image.Content); err != nil {
			archive.Close()
			file.Close()
			os.Remove(path)
			return "", fmt.Errorf("export: write the image %q of the archive: %w", image.Name, err)
		}
	}

	if err := archive.Close(); err != nil {
		file.Close()
		os.Remove(path)
		return "", fmt.Errorf("export: close the archive: %w", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("export: close the archive: %w", err)
	}

	return path, nil
}
