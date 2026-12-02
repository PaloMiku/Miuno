/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package accountmove moves an account to another account.
//
// The upstream backend moves an account with its AccountMoveService, which
// writes the new address of the account and hands its relations to the account
// it moved to. The port does the same.
package accountmove

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/muting"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/role"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/stream"
)

// ErrNoDestinationURI reports that the account of another instance that the
// account moves to holds no address in the vocabulary of the federation.
//
// The upstream backend refuses the move of an account to such an account.
//
// Source: packages/backend/src/server/api/endpoints/i/move.ts
var ErrNoDestinationURI = errors.New("accountmove: the destination account has no address")

// Service moves the accounts of the instance to other accounts of the instance.
type Service struct {
	queries  *sqlc.Queries
	pool     *db.Pool
	cfg      *config.Config
	users    *user.Service
	blocking *blocking.Service
	muting   *muting.Service
	roles    *role.Service

	// deliverer delivers the activities of the moves to the instances of the
	// other networks, and queue holds the jobs of the hooks of the blocks.
	deliverer Deliverer
	queue     queue.Backend
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		users:   user.NewService(pool, queries, cfg),
		muting:  muting.NewService(pool, queries, cfg),
		roles:   role.NewService(pool, queries, cfg),
	}
	for _, opt := range opts {
		opt(s)
	}
	s.blocking = blocking.NewService(pool, queries, cfg, blocking.WithDeliverer(s.deliverer), blocking.WithQueue(s.queue))
	return s
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithDeliverer makes the service deliver its activities through the given
// deliverer.
//
// A nil deliverer is ignored, and the service delivers nothing.
func WithDeliverer(d Deliverer) ServiceOption {
	return func(s *Service) {
		if d != nil {
			s.deliverer = d
		}
	}
}

// WithQueue makes the service put the jobs of the hooks of the blocks into
// the given queue.
//
// A nil queue is ignored.
func WithQueue(backend queue.Backend) ServiceOption {
	return func(s *Service) {
		if backend != nil {
			s.queue = backend
		}
	}
}

// Move moves the source account to the destination account.
//
// The rules are the ones of the upstream AccountMoveService: the source
// account points at the destination account, the accounts that blocked the
// source account block the destination account, the accounts that muted the
// source account mute the destination account, the roles of the source account
// are the roles of the destination account, the lists of the source account
// hold the destination account, the followers of the source account follow the
// destination account, and the source account follows no account any more.
//
// The upstream backend writes the relations of the accounts in a queue of its
// workers, and it waits a day before the source account stops following the
// accounts it followed. The port writes them right away, because it has no
// queue.
//
// The answer holds the account of the source account, the way the upstream
// endpoint answers with it.
func (s *Service) Move(ctx context.Context, src, dst *sqlc.User) (any, error) {
	// The upstream backend writes the address of the account of this instance
	// in the address of the web, and the address of the account of another
	// instance in the vocabulary of the federation.
	//
	// Source: packages/backend/src/core/entities/UserEntityService.ts
	destination := s.users.URIOf(dst.ID)
	if !dst.IsLocal() {
		if dst.URI == nil || *dst.URI == "" {
			return nil, ErrNoDestinationURI
		}
		destination = *dst.URI
	}

	// The source account points at the destination account.
	knownAs := sqlc.SplitSimpleArray(src.AlsoKnownAs)
	if !contains(knownAs, destination) {
		knownAs = append(knownAs, destination)
	}

	now := sqlc.Now()
	if err := s.queries.AccountMoveWrite(ctx, sqlc.AccountMoveWriteParams{
		AlsoKnownAs: sqlc.JoinSimpleArray(knownAs),
		MovedToURI:  &destination,
		MovedAt:     now,
		ID:          src.ID,
	}); err != nil {
		return nil, fmt.Errorf("accountmove: write the move of the account: %w", err)
	}
	src.AlsoKnownAs = sqlc.JoinSimpleArray(knownAs)
	src.MovedToURI = &destination
	src.MovedAt = now

	// The followers of the source account hear of the new document of it and
	// of the move, in that order, and before the relations of the account move
	// with it: the upstream backend delivers both while the followers of the
	// old account still follow it, because the move is delivered to the
	// followers of the account that moved.
	//
	// Source: packages/backend/src/core/AccountMoveService.ts:88
	s.notify(ctx, src, dst)

	// The source account is told that it changed.
	packed, err := s.users.Pack(ctx, src, user.PackOptions{
		Schema:         user.SchemaMeDetailed,
		Me:             src,
		IncludeSecrets: true,
	})
	if err != nil {
		return nil, err
	}
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: src.ID,
			Type:   "meUpdated",
			Body:   packed,
		},
	})

	// The relations of the source account move with it. The upstream backend
	// writes them in a queue and skips the ones that fail, so the port does
	// the same.
	s.copyBlocking(ctx, src, dst)
	s.copyMutings(ctx, src, dst)
	s.copyRoles(ctx, src, dst)
	// The followers of the source account follow the destination account, and
	// the source account follows no account any more.
	if err := s.moveFollowers(ctx, src, dst); err != nil {
		return nil, err
	}

	if err := s.dropFollowings(ctx, src); err != nil {
		return nil, err
	}

	return packed, nil
}

// notify tells the followers of the source account that its document changed
// and that it moved.
//
// A delivery that fails may not fail the call: the row of the account is
// written already, and a client cannot tell a move that was written from one
// that was not, so an error here is a retry of a call that answers that the
// account moved already.
//
// Source: packages/backend/src/core/AccountMoveService.ts:88
func (s *Service) notify(ctx context.Context, src, dst *sqlc.User) {
	deliverer := s.currentDeliverer()
	if deliverer == nil || src == nil || dst == nil || !src.IsLocal() {
		return
	}

	if err := deliverer.DeliverAccountUpdate(ctx, src); err != nil {
		slog.Default().Warn("the change of a moved account was not told to the followers",
			"user", src.ID, "error", err)
	}
	if err := deliverer.DeliverMove(ctx, src, dst); err != nil {
		slog.Default().Warn("the move of an account was not told to the followers",
			"user", src.ID, "error", err)
	}
}

// copyBlocking makes the accounts that blocked the source account block the
// destination account.
//
// The rules are the ones of the upstream AccountMoveService.copyBlocking: an
// account that already blocks the destination account blocks it only once.
func (s *Service) copyBlocking(ctx context.Context, src, dst *sqlc.User) {
	blockers, err := s.queries.AccountMoveBlockerIDs(ctx, src.ID)
	if err != nil {
		return
	}

	for _, blockerID := range blockers {
		if blockerID == dst.ID {
			continue
		}
		exists, err := s.blocking.Exists(ctx, blockerID, dst.ID)
		if err != nil || exists {
			continue
		}
		blocker, err := s.users.FindByID(ctx, blockerID)
		if err != nil || blocker == nil {
			continue
		}
		_ = s.blocking.Block(ctx, blocker, dst)
	}
}

// copyMutings makes the accounts that muted the source account mute the
// destination account.
//
// The rules are the ones of the upstream AccountMoveService.copyMutings: a
// muting that is over is left out, and an account that already mutes the
// destination account for good mutes it only once.
func (s *Service) copyMutings(ctx context.Context, src, dst *sqlc.User) {
	rows, err := s.queries.AccountMoveMutingsOfMutee(ctx, src.ID)
	if err != nil {
		return
	}

	type muting struct {
		muterID   string
		expiresAt *time.Time
	}
	mutings := []muting{}
	for _, row := range rows {
		m := muting{muterID: row.MuterID}
		if row.ExpiresAt.Valid {
			at := row.ExpiresAt.Time
			m.expiresAt = &at
		}
		mutings = append(mutings, m)
	}

	for _, m := range mutings {
		if m.muterID == dst.ID {
			continue
		}
		exists, err := s.mutedForGood(ctx, m.muterID, dst.ID)
		if err != nil || exists {
			continue
		}
		muter, err := s.users.FindByID(ctx, m.muterID)
		if err != nil || muter == nil {
			continue
		}
		_ = s.muting.Mute(ctx, muter, dst, m.expiresAt)
	}
}

// copyRoles gives the roles of the source account to the destination account.
//
// The rules are the ones of the upstream AccountMoveService.copyRoles: a role
// that does not keep its assignments when an account moves is left out, and a
// role that the destination account already holds is given only once.
func (s *Service) copyRoles(ctx context.Context, src, dst *sqlc.User) {
	rows, err := s.queries.AccountMoveRolesOfUser(ctx, src.ID)
	if err != nil {
		return
	}

	type assignment struct {
		roleID    string
		expiresAt *time.Time
	}
	assignments := []assignment{}
	for _, row := range rows {
		a := assignment{roleID: row.RoleID}
		if row.ExpiresAt.Valid {
			at := row.ExpiresAt.Time
			a.expiresAt = &at
		}
		assignments = append(assignments, a)
	}

	// The roles that keep their assignments when an account moves are the
	// only ones that move with it.
	roles, err := s.roles.List(ctx)
	if err != nil {
		return
	}
	kept := map[string]bool{}
	for _, r := range roles {
		if r.PreserveAssignmentOnMoveAccount {
			kept[r.ID] = true
		}
	}

	for _, a := range assignments {
		if !kept[a.roleID] {
			continue
		}
		exists, err := s.roleAssigned(ctx, dst.ID, a.roleID)
		if err != nil || exists {
			continue
		}
		_ = s.roles.Assign(ctx, dst.ID, a.roleID, a.expiresAt)
	}
}

// moveFollowers makes the followers of the source account follow the
// destination account.
//
// The rules are the ones of the upstream AccountMoveService: the followers
// that already follow the destination account keep it and lose the source
// account, and the source account has no follower any more.
func (s *Service) moveFollowers(ctx context.Context, src, dst *sqlc.User) error {
	followers, err := s.queries.AccountMoveFollowerIDs(ctx, src.ID)
	if err != nil {
		return err
	}
	if len(followers) == 0 {
		return nil
	}

	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The reads and the writes of the move ask the compiler through the
		// transaction, so that a follower whose relation moved but whose
		// counter did not never stays behind.
		q := s.queries.WithTx(tx)

		for _, followerID := range followers {
			if followerID == dst.ID {
				continue
			}

			exists, err := q.AccountMoveFollowExists(ctx, sqlc.AccountMoveFollowExistsParams{
				FollowerID: followerID,
				FolloweeID: dst.ID,
			})
			if err != nil {
				return fmt.Errorf("accountmove: read the follow of the destination: %w", err)
			}

			if exists {
				// The follower follows the destination account already, so the
				// relation to the source account is only dropped, and the
				// follower follows one account less.
				if err := q.AccountMoveFollowDelete(ctx, sqlc.AccountMoveFollowDeleteParams{
					FollowerID: followerID,
					FolloweeID: src.ID,
				}); err != nil {
					return fmt.Errorf("accountmove: drop the follow of the source: %w", err)
				}
				if err := q.AccountMoveFolloweeCount(ctx, followerID); err != nil {
					return fmt.Errorf("accountmove: count the follows of the follower: %w", err)
				}
				continue
			}

			if err := q.AccountMoveFollowingMove(ctx, sqlc.AccountMoveFollowingMoveParams{
				FollowerID:    followerID,
				OldFolloweeID: src.ID,
				NewFolloweeID: dst.ID,
			}); err != nil {
				return fmt.Errorf("accountmove: move the follow of the source: %w", err)
			}
			if err := q.AccountMoveFollowerCount(ctx, dst.ID); err != nil {
				return fmt.Errorf("accountmove: count the follower of the destination: %w", err)
			}
		}

		// The source account has no follower any more.
		if err := q.AccountMoveFollowerCountZero(ctx, src.ID); err != nil {
			return fmt.Errorf("accountmove: count the follower of the source: %w", err)
		}

		return nil
	})
}

// dropFollowings makes the source account follow no account any more.
//
// The rules are the ones of the upstream AccountMoveService: the accounts the
// source account followed lose a follower.
func (s *Service) dropFollowings(ctx context.Context, src *sqlc.User) error {
	followees, err := s.queries.AccountMoveFolloweeIDs(ctx, src.ID)
	if err != nil {
		return err
	}
	if len(followees) == 0 {
		return nil
	}

	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The writes ask the compiler through the transaction, so that the
		// follows of the source and the counters of the accounts it followed
		// are written or not written together.
		q := s.queries.WithTx(tx)

		for _, followeeID := range followees {
			if err := q.AccountMoveFollowerCountDown(ctx, followeeID); err != nil {
				return fmt.Errorf("accountmove: count the follower: %w", err)
			}
		}

		if err := q.AccountMoveFollowDeleteAll(ctx, src.ID); err != nil {
			return fmt.Errorf("accountmove: drop the follows of the source: %w", err)
		}
		if err := q.AccountMoveFolloweeCountZero(ctx, src.ID); err != nil {
			return fmt.Errorf("accountmove: count the follows of the source: %w", err)
		}

		return nil
	})
}

// mutedForGood reports whether the account mutes the target for good.
//
// The rules are the ones of the upstream AccountMoveService.copyMutings: only
// a muting that never ends keeps the destination account from being muted
// again.
func (s *Service) mutedForGood(ctx context.Context, muterID, muteeID string) (bool, error) {
	exists, err := s.queries.AccountMoveMutedForGood(ctx, sqlc.AccountMoveMutedForGoodParams{
		MuterID: muterID,
		MuteeID: muteeID,
	})
	if err != nil {
		return false, fmt.Errorf("accountmove: read the mute of the account: %w", err)
	}
	return exists, nil
}

// roleAssigned reports whether the account holds the role.
func (s *Service) roleAssigned(ctx context.Context, userID, roleID string) (bool, error) {
	exists, err := s.queries.AccountMoveRoleAssigned(ctx, sqlc.AccountMoveRoleAssignedParams{
		UserID: userID,
		RoleID: roleID,
	})
	if err != nil {
		return false, fmt.Errorf("accountmove: read the role of the account: %w", err)
	}
	return exists, nil
}

// contains reports whether the list holds the value.
func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
