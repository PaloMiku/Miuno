/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package avatardecoration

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
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/filetype"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The limits of an import of the avatar decorations.
//
// They are the limits of the import of the custom emojis: an archive holds a
// meta that names the entries and the images of them, and the same bounds keep
// one archive from exhausting the instance.
const (
	ImportMetaSizeLimit    = 64 * 1024 * 1024
	ImportFileSizeLimit    = 32 * 1024 * 1024
	ImportNameLengthLimit  = 255
	ImportArchiveSizeLimit = 256 * 1024 * 1024
	ImportImageTotalLimit  = 512 * 1024 * 1024
	ImportEntryCountLimit  = ImportRecordCountLimit + 1
	ImportRecordCountLimit = 10000
)

const (
	maxDecorationNameLength        = 256
	maxDecorationDescriptionLength = 2048
	maxDecorationCategoryLength    = 128
)

// importMeta is the meta of an archive of the avatar decorations.
type importMeta struct {
	// Host is the address of the instance the decorations come from.
	Host string `json:"host"`
	// AvatarDecorations lists the decorations of the archive.
	AvatarDecorations []importRecord `json:"avatarDecorations"`
}

// importRecord is one decoration of the meta of an archive.
type importRecord struct {
	// FileName is the name of the image of the decoration in the archive.
	FileName string `json:"fileName"`
	// Downloaded reports whether the image of the decoration is in the archive.
	Downloaded bool `json:"downloaded"`
	// AvatarDecoration holds the row of the decoration.
	AvatarDecoration importDecoration `json:"avatarDecoration"`
}

// importDecoration is the row of a decoration of the meta of an archive.
type importDecoration struct {
	// Name is the name of the decoration.
	Name string `json:"name"`
	// Description describes the decoration.
	Description string `json:"description"`
	// Category is the group the decoration is shown in.
	Category *string `json:"category"`
	// RoleIDs holds the identifiers of the roles whose accounts may use the
	// decoration.
	RoleIDs []string `json:"roleIdsThatCanBeUsedThisDecoration"`
}

// ImportOptions describes an import of the avatar decorations.
type ImportOptions struct {
	// Content holds the archive.
	Content []byte
	// Files is the drive of the instance, which keeps the images.
	Files *drive.Service
}

// ImportFailure tells why a decoration of the archive did not come in.
type ImportFailure struct {
	// FileName is the name of the image of the decoration in the archive.
	FileName string
	// Name is the name of the decoration.
	Name string
	// Reason is the reason the decoration was left out.
	Reason string
}

// ImportResult tells what an import of the avatar decorations did.
type ImportResult struct {
	// Imported is the number of the decorations the import brought in.
	Imported int
	// Replaced is the number of the decorations that replaced a decoration of
	// the same name of this instance.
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

func (r *ImportResult) note(record importRecord, reason string) {
	if len(r.Errors) >= ImportRecordCountLimit {
		return
	}
	r.Errors = append(r.Errors, ImportFailure{
		FileName: record.FileName,
		Name:     record.AvatarDecoration.Name,
		Reason:   reason,
	})
}

func (r *ImportResult) warn(record importRecord, reason string) {
	if len(r.Warnings) >= ImportRecordCountLimit {
		return
	}
	r.Warnings = append(r.Warnings, ImportFailure{
		FileName: record.FileName,
		Name:     record.AvatarDecoration.Name,
		Reason:   reason,
	})
}

// Import brings the avatar decorations of an archive into the instance.
//
// The archive holds a meta that names the decorations and the images of them,
// a decoration that the instance holds already under the same name is updated
// in place, and an entry that the import may not read is left out.
func (s *Service) Import(ctx context.Context, opts ImportOptions) (*ImportResult, error) {
	if opts.Files == nil {
		return nil, fmt.Errorf("avatardecoration: import the decorations without a drive")
	}
	if int64(len(opts.Content)) > ImportArchiveSizeLimit {
		return nil, fmt.Errorf("avatardecoration: the archive is bigger than the import accepts")
	}

	archive, err := zip.NewReader(bytes.NewReader(opts.Content), int64(len(opts.Content)))
	if err != nil {
		return nil, fmt.Errorf("avatardecoration: read the archive: %w", err)
	}
	if len(archive.File) > ImportEntryCountLimit {
		return nil, fmt.Errorf("avatardecoration: the archive holds more entries than the import accepts")
	}

	meta, err := readImportMeta(archive)
	if err != nil {
		return nil, err
	}
	if len(meta.AvatarDecorations) > ImportRecordCountLimit {
		return nil, fmt.Errorf("avatardecoration: the meta names more decorations than the import accepts")
	}

	wanted := map[string][]importRecord{}
	result := &ImportResult{}

	for _, record := range meta.AvatarDecorations {
		if !record.Downloaded {
			result.Skipped++
			result.note(record, "the archive holds no image of the decoration")
			continue
		}
		if !validImportFileName(record.FileName) {
			result.Skipped++
			result.note(record, "the archive names a file whose name the import does not accept")
			continue
		}
		if reason := invalidDecorationReason(record.AvatarDecoration); reason != "" {
			result.Skipped++
			result.note(record, reason)
			continue
		}
		wanted[record.FileName] = append(wanted[record.FileName], record)
	}

	var readTotal int64

	for _, entry := range archive.File {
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
			replaced, warnings, err := s.importDecoration(ctx, opts.Files, record, content)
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

	for _, records := range wanted {
		result.Skipped += len(records)
		for _, record := range records {
			result.note(record, "the archive holds no image of the decoration")
		}
	}

	return result, nil
}

func (s *Service) importDecoration(ctx context.Context, files *drive.Service, record importRecord, content []byte) (bool, []string, error) {
	filePath, err := writeImportFile(content)
	if err != nil {
		return false, nil, err
	}
	defer os.Remove(filePath)

	file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{
		Path: filePath,
		Name: record.FileName,
	})
	if err != nil {
		return false, nil, fmt.Errorf("avatardecoration: add the image of %q to the drive: %w", record.FileName, err)
	}

	discardFile := func() {
		if deleteErr := files.DeleteFile(ctx, file); deleteErr != nil {
			slog.Default().Warn("the file of a failed import of an avatar decoration stayed in the drive",
				"error", deleteErr, "fileId", file.ID)
		}
	}

	if !strings.HasPrefix(file.Type, "image/") || !filetype.IsBrowserSafe(file.Type) {
		discardFile()
		return false, nil, fmt.Errorf("avatardecoration: the file %q of the archive is not an accepted image", record.FileName)
	}

	var (
		replaced bool
		warnings []string
	)

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		decoration := record.AvatarDecoration

		existing, err := q.AvatarDecorationOfName(ctx, decoration.Name)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("avatardecoration: look the decoration up: %w", err)
		}

		if err == nil {
			replaced = true
			if len(decoration.RoleIDs) > 0 && !slices.Equal(decoration.RoleIDs, existing.RoleIDsThatCanBeUsedThisDecoration) {
				warnings = append(warnings, "the role restrictions of the existing decoration were kept")
			}
			name := decoration.Name
			description := decoration.Description
			category := decoration.Category
			url := file.URL
			if err := q.AvatarDecorationUpdate(ctx, sqlc.AvatarDecorationUpdateParams{
				ID:            existing.ID,
				URL:           &url,
				Name:          &name,
				Description:   &description,
				Category:      category,
				ClearCategory: category == nil,
			}); err != nil {
				return fmt.Errorf("avatardecoration: update the decoration: %w", err)
			}
			return nil
		}

		roleIDs := []string{}
		if len(decoration.RoleIDs) > 0 {
			found, err := q.AvatarDecorationRoleIDs(ctx, decoration.RoleIDs)
			if err != nil {
				return fmt.Errorf("avatardecoration: read the roles of the decoration: %w", err)
			}
			known := make(map[string]struct{}, len(found))
			for _, id := range found {
				known[id] = struct{}{}
			}
			missing := make([]string, 0)
			for _, id := range decoration.RoleIDs {
				if _, ok := known[id]; ok {
					roleIDs = append(roleIDs, id)
				} else {
					missing = append(missing, id)
				}
			}
			if len(missing) > 0 {
				warnings = append(warnings, "the roles "+strings.Join(missing, ", ")+" of the decoration are not on this instance and were not restored")
			}
		}

		if err := q.AvatarDecorationCreate(ctx, sqlc.AvatarDecorationCreateParams{
			ID:          mid.AID(time.Now()),
			URL:         file.URL,
			Name:        decoration.Name,
			Description: decoration.Description,
			RoleIDs:     roleIDs,
			Category:    decoration.Category,
		}); err != nil {
			return fmt.Errorf("avatardecoration: insert the decoration: %w", err)
		}
		return nil
	})
	if err != nil {
		discardFile()
		return false, nil, err
	}

	return replaced, warnings, nil
}

func invalidDecorationReason(decoration importDecoration) string {
	if decoration.Name == "" {
		return "the archive names a decoration without a name"
	}
	if utf8.RuneCountInString(decoration.Name) > maxDecorationNameLength {
		return "the archive names a decoration whose name is too long"
	}
	if utf8.RuneCountInString(decoration.Description) > maxDecorationDescriptionLength {
		return "the archive names a decoration whose description is too long"
	}
	if decoration.Category != nil && utf8.RuneCountInString(*decoration.Category) > maxDecorationCategoryLength {
		return "the archive names a decoration whose category is too long"
	}
	return ""
}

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
			return nil, fmt.Errorf("avatardecoration: read the meta of the archive: %w", err)
		}
		return &meta, nil
	}
	return nil, fmt.Errorf("avatardecoration: the archive holds no meta")
}

func readImportFile(entry *zip.File, limit int64) ([]byte, error) {
	if entry.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("avatardecoration: the file %q of the archive is too big", entry.Name)
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf("avatardecoration: open the file %q of the archive: %w", entry.Name, err)
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, fmt.Errorf("avatardecoration: read the file %q of the archive: %w", entry.Name, err)
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("avatardecoration: the file %q of the archive is too big", entry.Name)
	}
	return content, nil
}

func safeImportEntryName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	return path.Base(name) == name
}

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

func writeImportFile(content []byte) (string, error) {
	file, err := os.CreateTemp("", "miuno-avatar-decoration-*")
	if err != nil {
		return "", fmt.Errorf("avatardecoration: create the file of the image: %w", err)
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return "", fmt.Errorf("avatardecoration: write the file of the image: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(file.Name())
		return "", fmt.Errorf("avatardecoration: close the file of the image: %w", err)
	}
	return file.Name(), nil
}
