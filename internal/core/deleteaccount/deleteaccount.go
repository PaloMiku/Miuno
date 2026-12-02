/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package deleteaccount deletes the accounts of the instance.
//
// The upstream implementation lives in the DeleteAccountService
// (packages/backend/src/core/DeleteAccountService.ts) and in the processor of
// the queue of the database
// (packages/backend/src/queue/processors/DeleteAccountProcessorService.ts).
// The port does the work of the queue in the same call, because it has no
// queue.
package deleteaccount

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// ErrCannotDeleteRootAccount is returned when the account of the root of the
// instance is deleted.
var ErrCannotDeleteRootAccount = errors.New("deleteaccount: cannot delete a root account")

// ErrCannotDeleteSystemAccount is returned when the account of the system is
// deleted.
var ErrCannotDeleteSystemAccount = errors.New("deleteaccount: cannot delete a system account")

// Service deletes the accounts of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	storage *drive.StorageRegistry
}

// NewService returns a service that deletes the accounts of the instance.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, registries ...*drive.StorageRegistry) *Service {
	var registry *drive.StorageRegistry
	if len(registries) != 0 {
		registry = registries[0]
	}
	return &Service{pool: pool, queries: queries, cfg: cfg, storage: registry}
}

// Delete marks an account as deleted and puts the work of taking it away
// into the queue of the database.
//
// The rules are the ones of the upstream DeleteAccountService: the root
// account of the instance and the system account may not be deleted, the
// action is written to the log of the moderators when a moderator does it, and
// the account is marked as deleted at once.
//
// The notes and files of the account go with it, and the
// upstream backend takes them away in the queue of the database. The port
// takes them away in the queue of the database as well, and it takes them
// away itself when the instance holds no queue.
//
// The moderator is left out when the account of the caller deletes it, the
// way the upstream implementation leaves it out.
func (s *Service) Delete(ctx context.Context, target *sqlc.User, moderator *sqlc.User) error {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return err
	}

	if instance.RootUserID != nil && *instance.RootUserID == target.ID {
		return ErrCannotDeleteRootAccount
	}

	// The system account of the instance holds a name with a point in it,
	// the way the upstream backend knows it.
	if strings.Contains(target.Username, ".") {
		return ErrCannotDeleteSystemAccount
	}

	if moderator != nil {
		if err := moderationlog.New(s.queries).Log(ctx, moderator.ID, "deleteAccount", map[string]any{
			"userId":       target.ID,
			"userUsername": target.Username,
		}); err != nil {
			return err
		}
	}

	// The upstream backend marks the account as deleted and lets the queue of
	// the database take it away.
	if err := s.queries.UserMarkDeleted(ctx, target.ID); err != nil {
		return fmt.Errorf("deleteaccount: mark the account as deleted: %w", err)
	}

	// The charts of the instance stop counting the account.
	if err := chart.UsersUpdated(ctx, s.pool, target, false); err != nil {
		return err
	}

	return nil
}

// Purge takes an account away for good.
//
// The rules are the ones of the upstream processor of the queue of the
// database: the notes and files of the account go with it, and
// the account itself goes with them.
func (s *Service) Purge(ctx context.Context, target *sqlc.User) error {
	if err := s.deleteNotes(ctx, target); err != nil {
		return err
	}
	if err := s.deleteFiles(ctx, target); err != nil {
		return err
	}
	if err := s.queries.UserDelete(ctx, target.ID); err != nil {
		return fmt.Errorf("deleteaccount: delete the account: %w", err)
	}

	return nil
}

// deleteNotes takes the notes of an account away.
//
// The rules are the ones of the upstream processor of the queue of the
// database: the notes of the account go away one after the other, and the
// watchers of them are not told about it.
func (s *Service) deleteNotes(ctx context.Context, target *sqlc.User) error {
	found, err := s.queries.NoteOfUser(ctx, target.ID)
	if err != nil {
		return fmt.Errorf("deleteaccount: read the notes: %w", err)
	}

	notes := make([]*sqlc.Note, 0, len(found))
	for i := range found {
		notes = append(notes, &found[i])
	}

	service := note.NewService(s.pool, s.queries, s.cfg, note.WithStorageRegistry(s.storage))
	for _, n := range notes {
		if err := service.Delete(ctx, n, true); err != nil {
			return err
		}
	}

	return nil
}

// deleteFiles takes the files of an account away.
//
// The rules are the ones of the upstream processor of the queue of the
// database: the files of the account go away, and their contents leave the
// storage as well.
func (s *Service) deleteFiles(ctx context.Context, target *sqlc.User) error {
	accounts := user.NewService(s.pool, s.queries, s.cfg)
	service := drive.NewServiceWithStorageRegistry(s.pool, s.queries, s.cfg, accounts, s.storage)

	// The files are deleted one page at a time: an account of a large drive
	// held every file of it in memory before they were deleted.
	if _, err := service.DeleteFilesOfUser(ctx, target.ID); err != nil {
		return err
	}

	return nil
}
