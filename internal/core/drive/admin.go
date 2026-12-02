/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package drive holds the files of the accounts of the instance.
//
// The upstream backend holds them in the service `DriveService` and in the
// repository of the drive of it, and the port holds them in the same way.
//
// Source: packages/backend/src/core/DriveService.ts
package drive

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// AdminListOptions describes a request for a list of the files of the drive of
// the whole instance.
type AdminListOptions struct {
	// Limit is the number of the files of the list.
	Limit int
	// SinceID is the identifier of the newest file of the list.
	SinceID *string
	// UntilID is the identifier of the oldest file of the list.
	UntilID *string
	// SinceDate is the moment of the newest file of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest file of the list.
	UntilDate *time.Time
	// UserID keeps only the files of that account.
	UserID *string
	// Type keeps only the files of that kind.
	Type string
	// Origin keeps only the files of this instance, or only the files of the
	// other instances. An empty value keeps them all.
	Origin string
	// Hostname keeps only the files of that instance.
	Hostname *string
}

// AdminListFiles returns the files of the drive of the whole instance that
// match the given options.
//
// The rules are the ones of the upstream admin/drive/files endpoint: the order
// of the list is the one of the pagination, and the account and the kind of
// the file narrow the list down.
//
// The upstream backend applies the filter of the origin and the filter of the
// instance only when the caller names no account, because the account
// narrows the list down far enough on its own.
func (s *Service) AdminListFiles(ctx context.Context, opts AdminListOptions) ([]*sqlc.DriveFile, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	kind, pattern := typeFilter(opts.Type)

	// The upstream backend applies the filter of the origin and the filter of
	// the instance only when the caller names no account, because the account
	// narrows the list down far enough on its own.
	origin := ""
	var hostname *string
	if opts.UserID != nil {
		hostname = nil
	} else {
		origin = opts.Origin
		hostname = opts.Hostname
	}

	files, err := s.queries.DriveFilesAdmin(ctx, sqlc.DriveFilesAdminParams{
		UserID:    opts.UserID,
		Hostname:  hostname,
		Origin:    origin,
		Type:      kind,
		TypeLike:  pattern,
		SinceID:   bounds.SinceID,
		UntilID:   bounds.UntilID,
		Ascending: bounds.Ascending,
		Limit:     int32(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(files))
	for i := range files {
		out = append(out, &files[i])
	}
	return out, nil
}

// OrphanedFiles returns the files that no account owns.
//
// The rules are the ones of the upstream admin/drive/cleanup endpoint: a file
// of the instance itself has no account.
func (s *Service) OrphanedFiles(ctx context.Context) ([]*sqlc.DriveFile, error) {
	files, err := s.queries.DriveFilesOrphanedPage(ctx, sqlc.DriveFilesOrphanedPageParams{
		AfterID: nil,
		Limit:   filesPageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(files))
	for i := range files {
		out = append(out, &files[i])
	}
	return out, nil
}

// FilesOfUser returns the files of an account.
//
// The rules are the ones of the upstream admin/delete-all-files-of-a-user
// endpoint: the list holds every file of the account.
func (s *Service) FilesOfUser(ctx context.Context, userID string) ([]*sqlc.DriveFile, error) {
	files, err := s.queries.DriveFilesOfUserPage(ctx, sqlc.DriveFilesOfUserPageParams{
		UserID:  userID,
		AfterID: nil,
		Limit:   filesPageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(files))
	for i := range files {
		out = append(out, &files[i])
	}
	return out, nil
}

// filesPageSize is the number of the files that one page of a cleanup holds.
const filesPageSize = 500

// DeleteFilesOfUser deletes the files of an account, one page at a time.
//
// The rules are the ones of the upstream admin/delete-all-files-of-a-user
// endpoint: the list holds every file of the account.
func (s *Service) DeleteFilesOfUser(ctx context.Context, userID string) (int, error) {
	return s.deleteFiles(ctx, func(ctx context.Context, after *string) ([]sqlc.DriveFile, error) {
		return s.queries.DriveFilesOfUserPage(ctx, sqlc.DriveFilesOfUserPageParams{
			UserID:  userID,
			AfterID: after,
			Limit:   filesPageSize,
		})
	})
}

// deleteFiles removes Drive entries for an explicit account deletion in
// stable ID order, keeping no more than one page in memory.
func (s *Service) deleteFiles(ctx context.Context, page func(context.Context, *string) ([]sqlc.DriveFile, error)) (int, error) {
	after := (*string)(nil)
	deleted := 0

	for {
		files, err := page(ctx, after)
		if err != nil {
			return deleted, err
		}
		if len(files) == 0 {
			return deleted, nil
		}

		for i := range files {
			if err := s.DeleteFile(ctx, &files[i]); err != nil {
				return deleted, err
			}
			deleted++
		}

		last := files[len(files)-1].ID
		after = &last
		if len(files) < filesPageSize {
			return deleted, nil
		}
	}
}
