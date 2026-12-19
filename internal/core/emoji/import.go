/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The limits of an import of the custom emojis.
//
// The rules are the ones of the upstream ImportCustomEmojisProcessorService.
const (
	// ImportMetaSizeLimit is the number of bytes the meta of the archive may
	// hold.
	ImportMetaSizeLimit = 64 * 1024 * 1024
	// ImportFileSizeLimit is the number of bytes the image of an emoji may
	// hold.
	ImportFileSizeLimit = 32 * 1024 * 1024
	// ImportNameLengthLimit is the number of characters the name of a file or
	// of an emoji may hold.
	ImportNameLengthLimit = 255
	// ImportArchiveSizeLimit is the number of bytes the archive itself may
	// hold.
	ImportArchiveSizeLimit = 256 * 1024 * 1024
	// ImportImageTotalLimit is the number of bytes the images of the archive
	// may hold together after they are read.
	ImportImageTotalLimit = 512 * 1024 * 1024
	// ImportEntryCountLimit is the number of entries the archive may hold.
	//
	// The meta of the archive is an entry of its own, so the limit keeps room
	// for a record count at the full limit.
	ImportEntryCountLimit = ImportRecordCountLimit + 1
	// ImportRecordCountLimit is the number of emojis the meta may name.
	ImportRecordCountLimit = 10000
)

// importMeta is the meta of an archive of the custom emojis.
//
// The rules are the ones of the upstream ExportCustomEmojisProcessorService,
// which writes the meta of the archive in this form.
type importMeta struct {
	// Host is the address of the instance the emojis come from.
	Host string `json:"host"`
	// Emojis lists the emojis of the archive.
	Emojis []importRecord `json:"emojis"`
}

// importRecord is one emoji of the meta of an archive.
type importRecord struct {
	// FileName is the name of the image of the emoji in the archive.
	FileName string `json:"fileName"`
	// Downloaded reports whether the image of the emoji is in the archive.
	Downloaded bool `json:"downloaded"`
	// Emoji holds the row of the emoji.
	Emoji importEmoji `json:"emoji"`
}

// importEmoji is the row of an emoji of the meta of an archive.
type importEmoji struct {
	// Name is the name of the emoji.
	Name string `json:"name"`
	// Category is the category of the emoji.
	Category *string `json:"category"`
	// Aliases lists the other names of the emoji.
	Aliases []string `json:"aliases"`
	// License is the license of the emoji.
	License *string `json:"license"`
	// IsSensitive marks the emoji as sensitive.
	IsSensitive bool `json:"isSensitive"`
	// LocalOnly keeps the emoji on this instance.
	LocalOnly bool `json:"localOnly"`
	// RoleIDs lists the roles that may use the emoji as a reaction.
	RoleIDs []string `json:"roleIdsThatCanBeUsedThisEmojiAsReaction"`
}

// ImportOptions describes an import of the custom emojis.
type ImportOptions struct {
	// Content holds the archive.
	Content []byte
	// Files is the drive of the instance, which keeps the images.
	Files *drive.Service
}

// ImportFailure tells why an emoji of the archive did not come in.
type ImportFailure struct {
	// FileName is the name of the image of the emoji in the archive.
	FileName string
	// Name is the name of the emoji.
	Name string
	// Reason is the reason the emoji was left out.
	Reason string
}

// ImportResult tells what an import of the custom emojis did.
//
// An import works one emoji at a time: an emoji that fails leaves the others
// and the emoji it would have replaced as they are, so that a partly failed
// import is a result rather than a rollback of everything.
type ImportResult struct {
	// Imported is the number of the emojis the import brought in.
	Imported int
	// Replaced is the number of the emojis that replaced an emoji of the same
	// name of this instance.
	Replaced int
	// Skipped is the number of the entries the import left out before it read
	// them: an invalid entry or an image the archive does not hold.
	Skipped int
	// Failed is the number of the entries the import tried and could not
	// bring in.
	Failed int
	// Errors lists the entries that did not come in and why.
	Errors []ImportFailure
	// Warnings lists the entries that came in but could not keep all of their
	// properties, such as the role restrictions of another instance.
	Warnings []ImportFailure
}

// note records an entry that did not come in.
func (r *ImportResult) note(record importRecord, reason string) {
	if len(r.Errors) >= ImportRecordCountLimit {
		return
	}
	r.Errors = append(r.Errors, ImportFailure{
		FileName: record.FileName,
		Name:     record.Emoji.Name,
		Reason:   reason,
	})
}

// warn records an entry that came in with a property that could not be
// restored.
func (r *ImportResult) warn(record importRecord, reason string) {
	if len(r.Warnings) >= ImportRecordCountLimit {
		return
	}
	r.Warnings = append(r.Warnings, ImportFailure{
		FileName: record.FileName,
		Name:     record.Emoji.Name,
		Reason:   reason,
	})
}

// Import brings the custom emojis of an archive into the instance.
//
// The rules are the ones of the upstream ImportCustomEmojisProcessorService:
// the archive holds a meta that names the emojis and the images of them, an
// emoji that the instance holds already is taken away before the new one is
// made, and an entry that the import may not read is left out.
//
// Unlike the upstream backend, the port prepares the file of an emoji before
// it takes the old emoji away, and it takes the old emoji away and makes the
// new one in one transaction. A failure at any step therefore leaves the old
// emoji and its image as they are, and the file the import made for the failed
// emoji is thrown away.
func (s *Service) Import(ctx context.Context, opts ImportOptions) (*ImportResult, error) {
	if opts.Files == nil {
		return nil, fmt.Errorf("emoji: import the emojis without a drive")
	}
	if int64(len(opts.Content)) > ImportArchiveSizeLimit {
		return nil, fmt.Errorf("emoji: the archive is bigger than the import accepts")
	}

	archive, err := zip.NewReader(bytes.NewReader(opts.Content), int64(len(opts.Content)))
	if err != nil {
		return nil, fmt.Errorf("emoji: read the archive: %w", err)
	}
	if len(archive.File) > ImportEntryCountLimit {
		return nil, fmt.Errorf("emoji: the archive holds more entries than the import accepts")
	}

	meta, err := readImportMeta(archive)
	if err != nil {
		return nil, err
	}
	if len(meta.Emojis) > ImportRecordCountLimit {
		return nil, fmt.Errorf("emoji: the meta names more emojis than the import accepts")
	}

	// The records of the meta that name an image of the archive. The names of
	// the files and of the emojis are checked here, before anything is read or
	// written: both patterns hold no slash, so an entry that names a path
	// outside the archive can never match a record.
	wanted := map[string][]importRecord{}
	result := &ImportResult{}

	for _, record := range meta.Emojis {
		if !record.Downloaded {
			result.Skipped++
			result.note(record, "the archive holds no image of the emoji")
			continue
		}
		if !validImportFileName(record.FileName) {
			result.Skipped++
			result.note(record, "the archive names a file whose name the import does not accept")
			continue
		}
		name, err := CanonicalName(record.Emoji.Name)
		if err != nil {
			result.Skipped++
			result.note(record, "the archive names an emoji whose name the import does not accept")
			continue
		}
		aliases, err := AliasesOf(record.Emoji.Aliases)
		if err != nil {
			result.Skipped++
			result.note(record, "the archive names an alias the import does not accept")
			continue
		}
		record.Emoji.Name = name
		record.Emoji.Aliases = aliases
		record.Emoji.Category = NormalizeCategory(record.Emoji.Category)
		wanted[record.FileName] = append(wanted[record.FileName], record)
	}

	var readTotal int64

	for _, entry := range archive.File {
		// The name of an entry is read as a name of the meta, and a name of the
		// meta holds no separator. The check keeps an entry that names a path
		// out of the archive from reaching the import even if a pattern grows
		// a separator later.
		if !safeImportEntryName(entry.Name) {
			continue
		}
		records, ok := wanted[entry.Name]
		if !ok {
			continue
		}
		delete(wanted, entry.Name)

		content, err := readImportFile(entry, ImportFileSizeLimit)
		if err != nil {
			result.Skipped += len(records)
			for _, record := range records {
				result.note(record, err.Error())
			}
			continue
		}

		readTotal += int64(len(content))
		if readTotal > ImportImageTotalLimit {
			result.Skipped += len(records)
			for _, record := range records {
				result.note(record, "the images of the archive are bigger than the import accepts")
			}
			break
		}

		for _, record := range records {
			replaced, warnings, err := s.importEmoji(ctx, opts.Files, record, content)
			if err != nil {
				result.Failed++
				result.note(record, err.Error())
				continue
			}
			result.Imported++
			if replaced {
				result.Replaced++
			}
			for _, reason := range warnings {
				result.warn(record, reason)
			}
		}
	}

	// The records of the meta that name an image that the archive does not
	// hold are left out.
	for _, records := range wanted {
		result.Skipped += len(records)
		for _, record := range records {
			result.note(record, "the archive holds no image of the emoji")
		}
	}

	return result, nil
}

// importEmoji brings one emoji of an archive into the instance.
//
// It tells whether the emoji replaced an emoji of the same name of this
// instance. The emoji that replaces one is written into the row of the emoji
// it replaces, so that the identifier of the emoji stays the same and the
// clients keep holding it. The role restrictions of an emoji that is replaced
// are kept, because the roles of the archive may be roles of another instance.
func (s *Service) importEmoji(ctx context.Context, files *drive.Service, record importRecord, content []byte) (bool, []string, error) {
	path, err := writeImportFile(record.FileName, content)
	if err != nil {
		return false, nil, err
	}
	defer os.Remove(path)

	file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{
		Path: path,
		Name: record.FileName,
	})
	if err != nil {
		return false, nil, fmt.Errorf("emoji: add the image of %q to the drive: %w", record.FileName, err)
	}

	discardFile := func() {
		if deleteErr := files.DeleteFile(ctx, file); deleteErr != nil {
			slog.Default().Warn("the file of a failed import of a custom emoji stayed in the drive",
				"error", deleteErr, "fileId", file.ID)
		}
	}

	// The image of an emoji has to be an image of a kind the instance accepts.
	// The drive tells the kind from the contents, so an image whose contents
	// are not a picture is refused as well.
	if !IsImageType(file.Type) {
		discardFile()
		return false, nil, fmt.Errorf("emoji: the file %q of the archive is not an accepted image", record.FileName)
	}

	aliases := record.Emoji.Aliases
	if aliases == nil {
		aliases = []string{}
	}

	var (
		replaced  bool
		warnings  []string
		published *Detailed
	)

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		existing, err := q.EmojiOfName(ctx, record.Emoji.Name)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("emoji: look the emoji up: %w", err)
		}

		if err == nil {
			replaced = true
			name := record.Emoji.Name
			category := record.Emoji.Category
			license := record.Emoji.License
			kind := file.Type
			publicURL := file.URL
			if len(record.Emoji.RoleIDs) > 0 && !slices.Equal(record.Emoji.RoleIDs, existing.RoleIDs) {
				warnings = append(warnings, "the role restrictions of the existing emoji were kept")
			}
			if err := q.EmojiUpdate(ctx, sqlc.EmojiUpdateParams{
				GivenName:        true,
				Name:             &name,
				GivenCategory:    true,
				Category:         category,
				GivenAliases:     true,
				Aliases:          aliases,
				GivenLicense:     true,
				License:          license,
				GivenIsSensitive: true,
				IsSensitive:      &record.Emoji.IsSensitive,
				GivenLocalOnly:   true,
				LocalOnly:        &record.Emoji.LocalOnly,
				GivenOriginalURL: true,
				OriginalURL:      &file.URL,
				GivenPublicURL:   true,
				PublicURL:        &publicURL,
				GivenType:        true,
				Type:             &kind,
				UpdatedAt:        sqlc.Now(),
				ID:               existing.ID,
			}); err != nil {
				return fmt.Errorf("emoji: update the emoji: %w", asDuplicateName(err))
			}
			published = &Detailed{
				ID:          existing.ID,
				UpdatedAt:   sqlc.Moment(sqlc.Now()),
				Name:        name,
				Aliases:     aliases,
				Category:    category,
				PublicURL:   publicURL,
				OriginalURL: file.URL,
				Type:        &kind,
				License:     license,
				IsSensitive: record.Emoji.IsSensitive,
				LocalOnly:   record.Emoji.LocalOnly,
				RoleIDs:     existing.RoleIDs,
			}
			return nil
		}

		roleIDs := []string{}
		if len(record.Emoji.RoleIDs) > 0 {
			found, err := q.EmojiRoles(ctx, record.Emoji.RoleIDs)
			if err != nil {
				return fmt.Errorf("emoji: read the roles of the emoji: %w", err)
			}
			known := make(map[string]struct{}, len(found))
			for _, role := range found {
				known[role.ID] = struct{}{}
			}
			missing := make([]string, 0)
			for _, id := range record.Emoji.RoleIDs {
				if _, ok := known[id]; ok {
					roleIDs = append(roleIDs, id)
				} else {
					missing = append(missing, id)
				}
			}
			if len(missing) > 0 {
				warnings = append(warnings, "the roles "+strings.Join(missing, ", ")+" of the emoji are not on this instance and were not restored")
			}
		}

		params := newCreateParams(AddOptions{
			Name:        record.Emoji.Name,
			Category:    record.Emoji.Category,
			Aliases:     aliases,
			OriginalURL: file.URL,
			PublicURL:   file.URL,
			Type:        &file.Type,
			License:     record.Emoji.License,
			IsSensitive: record.Emoji.IsSensitive,
			LocalOnly:   record.Emoji.LocalOnly,
			RoleIDs:     roleIDs,
		})

		if err := q.EmojiCreate(ctx, params); err != nil {
			return fmt.Errorf("emoji: insert the emoji: %w", asDuplicateName(err))
		}
		published = detailedOfCreate(params)
		return nil
	})
	if err != nil {
		discardFile()
		return false, nil, err
	}

	if replaced {
		publishUpdated(s.PackDetailed(published))
	} else {
		publishAdded(s.PackDetailed(published))
	}

	return replaced, warnings, nil
}

// readImportMeta reads the meta of an archive of the custom emojis.
//
// The rules are the ones of the upstream ImportCustomEmojisProcessorService:
// the archive holds a meta, and the meta holds the emojis.
func readImportMeta(archive *zip.Reader) (*importMeta, error) {
	for _, entry := range archive.File {
		if entry.Name != "meta.json" {
			continue
		}

		content, err := readImportFile(entry, ImportMetaSizeLimit)
		if err != nil {
			return nil, err
		}

		var meta importMeta
		if err := json.Unmarshal(content, &meta); err != nil {
			return nil, fmt.Errorf("emoji: read the meta of the archive: %w", err)
		}
		return &meta, nil
	}

	return nil, fmt.Errorf("emoji: the archive holds no meta")
}

// readImportFile reads one entry of an archive of the custom emojis.
//
// The rules are the ones of the upstream ImportCustomEmojisProcessorService:
// an entry that is too big is left out.
func readImportFile(entry *zip.File, limit int64) ([]byte, error) {
	if entry.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("emoji: the file %q of the archive is too big", entry.Name)
	}

	reader, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf("emoji: open the file %q of the archive: %w", entry.Name, err)
	}
	defer reader.Close()

	content, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, fmt.Errorf("emoji: read the file %q of the archive: %w", entry.Name, err)
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("emoji: the file %q of the archive is too big", entry.Name)
	}

	return content, nil
}

// safeImportEntryName reports whether the name of an entry of an archive may
// name an image of an emoji.
//
// The name holds no separator, so an entry cannot name a path outside the
// directory of the import.
func safeImportEntryName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	return path.Base(name) == name
}

// validImportFileName reports whether the name of a file of an archive may be
// used by an import.
//
// The name of the file is independent of the name of the emoji: the archive
// may name the image of a Chinese or Japanese emoji with its own name, or with
// any name its exporter made up. The name may not be longer than the limit and
// it may not name a path.
func validImportFileName(value string) bool {
	if value == "" || utf8.RuneCountInString(value) > ImportNameLengthLimit {
		return false
	}
	if value == "meta.json" || value == "." || value == ".." {
		return false
	}
	for _, r := range value {
		if r == '/' || r == '\\' || r == '\x00' || unicode.IsControl(r) {
			return false
		}
	}
	return path.Base(value) == value
}

// writeImportFile writes the contents of an image of an archive to a file of
// the disk.
//
// The rules are the ones of the upstream ImportCustomEmojisProcessorService,
// which writes every image to a file of its own before it takes it into the
// drive.
func writeImportFile(_ string, content []byte) (string, error) {
	file, err := os.CreateTemp("", "miuno-emoji-*")
	if err != nil {
		return "", fmt.Errorf("emoji: create the file of the image: %w", err)
	}

	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return "", fmt.Errorf("emoji: write the file of the image: %w", err)
	}

	if err := file.Close(); err != nil {
		_ = os.Remove(file.Name())
		return "", fmt.Errorf("emoji: close the file of the image: %w", err)
	}

	return file.Name(), nil
}
