/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package export

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/PaloMiku/miuno/internal/core/avatardecoration"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// AvatarDecorationsOptions describes an export of the avatar decorations.
type AvatarDecorationsOptions struct {
	// User is the account the archive belongs to.
	User *sqlc.User
}

// AvatarDecorationsResult tells what an export of the avatar decorations did.
type AvatarDecorationsResult struct {
	// File is the archive in the drive of the account.
	File *sqlc.DriveFile
	// Exported is the number of the decorations whose image is in the archive.
	Exported int
	// Missing is the number of the decorations whose image the archive misses.
	Missing int
	// Failures lists the decorations whose image the archive does not hold and
	// why, so that an omission is never silent.
	Failures []AvatarDecorationExportFailure
}

// AvatarDecorationExportFailure tells why the image of a decoration is not in
// the archive.
type AvatarDecorationExportFailure struct {
	// FileName is the name of the image in the archive.
	FileName string
	// Name is the name of the decoration.
	Name string
	// Reason is the reason the image was left out.
	Reason string
}

// AvatarDecorations writes an archive with the avatar decorations of the
// instance.
//
// The archive holds a meta that names the decorations and the images of them,
// the images that may not be read are left out, and the archive lands in the
// drive of the account.
func (s *Service) AvatarDecorations(ctx context.Context, opts AvatarDecorationsOptions) (*AvatarDecorationsResult, error) {
	if opts.User == nil {
		return nil, fmt.Errorf("export: the archive has no owner")
	}

	decorations, err := s.decorations.All(ctx)
	if err != nil {
		return nil, err
	}

	if len(decorations) > avatardecoration.ImportRecordCountLimit {
		return nil, fmt.Errorf("export: the instance holds %d avatar decorations, more than the import accepts (%d)",
			len(decorations), avatardecoration.ImportRecordCountLimit)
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

	records := make([]avatarDecorationExportRecord, 0, len(decorations))
	failures := []AvatarDecorationExportFailure{}
	exported := 0
	missing := 0
	readTotal := int64(0)

	for index, d := range decorations {
		fileName := fmt.Sprintf("avatar_decoration_%d%s", index+1, extension(nil))
		fail := func(reason string) {
			missing++
			failures = append(failures, AvatarDecorationExportFailure{
				FileName: fileName,
				Name:     d.Name,
				Reason:   reason,
			})
		}

		var downloaded bool
		switch {
		case readTotal >= avatardecoration.ImportImageTotalLimit:
			fail("the images of the archive are bigger than the import accepts")
		default:
			reader, size, kind, err := s.openImage(ctx, d.URL)
			if err != nil {
				fail(err.Error())
				break
			}
			fileName = fmt.Sprintf("avatar_decoration_%d%s", index+1, extension(kind))
			if size > avatardecoration.ImportFileSizeLimit {
				_ = reader.Close()
				fail("the image of the decoration is bigger than the import accepts")
				break
			}
			if readTotal+size > avatardecoration.ImportImageTotalLimit {
				_ = reader.Close()
				fail("the images of the archive are bigger than the import accepts")
				break
			}
			if err := archive.add(fileName, reader, size); err != nil {
				_ = reader.Close()
				return nil, err
			}
			if err := reader.Close(); err != nil {
				return nil, fmt.Errorf("export: close the image %q: %w", d.Name, err)
			}
			readTotal += size
			downloaded = true
			exported++
		}

		records = append(records, avatarDecorationExportRecord{
			FileName:         fileName,
			Downloaded:       downloaded,
			AvatarDecoration: avatarDecorationExportOf(d),
		})
	}

	meta := avatarDecorationExportMeta{
		MetaVersion:       1,
		Host:              s.host(),
		ExportedAt:        time.Now().String(),
		AvatarDecorations: records,
	}

	if err := archive.addMeta(meta); err != nil {
		return nil, err
	}
	if err := archive.close(); err != nil {
		return nil, err
	}
	closed = true
	defer os.Remove(path)

	if info, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("export: inspect the archive: %w", err)
	} else if info.Size() > avatardecoration.ImportArchiveSizeLimit {
		return nil, fmt.Errorf("export: the archive is bigger than the import accepts")
	}

	file, err := s.files.Create(ctx, drive.CreateOptions{
		User:  opts.User,
		Path:  path,
		Name:  "avatar-decorations-" + time.Now().Format("2006-01-02-15-04-05") + ".zip",
		Force: true,
	})
	if err != nil {
		return nil, err
	}

	return &AvatarDecorationsResult{
		File:     file,
		Exported: exported,
		Missing:  missing,
		Failures: failures,
	}, nil
}

// avatarDecorationExportMeta is the meta of an archive of the avatar
// decorations.
type avatarDecorationExportMeta struct {
	MetaVersion       int                            `json:"metaVersion"`
	Host              string                         `json:"host"`
	ExportedAt        string                         `json:"exportedAt"`
	AvatarDecorations []avatarDecorationExportRecord `json:"avatarDecorations"`
}

// avatarDecorationExportRecord is one decoration of the meta of an archive.
type avatarDecorationExportRecord struct {
	FileName         string                 `json:"fileName"`
	Downloaded       bool                   `json:"downloaded"`
	AvatarDecoration avatarDecorationExport `json:"avatarDecoration"`
}

// avatarDecorationExport is the row of a decoration of the meta of an archive.
type avatarDecorationExport struct {
	ID          string   `json:"id"`
	UpdatedAt   *string  `json:"updatedAt"`
	URL         string   `json:"url"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	RoleIDs     []string `json:"roleIdsThatCanBeUsedThisDecoration"`
	Category    *string  `json:"category"`
}

func avatarDecorationExportOf(d sqlc.AvatarDecoration) avatarDecorationExport {
	roles := d.RoleIDsThatCanBeUsedThisDecoration
	if roles == nil {
		roles = []string{}
	}
	var updatedAt *string
	if d.UpdatedAt.Valid {
		text := d.UpdatedAt.Time.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
		updatedAt = &text
	}
	return avatarDecorationExport{
		ID:          d.ID,
		UpdatedAt:   updatedAt,
		URL:         d.URL,
		Name:        d.Name,
		Description: d.Description,
		RoleIDs:     roles,
		Category:    d.Category,
	}
}
