/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package userlist holds the lists of accounts an account keeps.
//
// The upstream implementation lives in
// packages/backend/src/core/UserListService.ts and
// packages/backend/src/core/entities/UserListEntityService.ts. The three
// tables of the feature survived its retirement, so a list an installation
// kept through the retirement is served again as it was, and the lists are
// read and written where the upstream backend keeps them.
//
// The package holds the rules and the tables; the limits of a role are read by
// the endpoint and handed in, because a service that reads the policies of an
// account would need the role domain, and the role domain reads the accounts.
package userlist

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors a caller reacts to.
var (
	// ErrNoSuchList is returned when the list is not there, or when it
	// belongs to another account.
	ErrNoSuchList = errors.New("userlist: the list is not there")
	// ErrTooManyLists is returned when the account owns as many lists as its
	// role allows.
	ErrTooManyLists = errors.New("userlist: the account owns as many lists as its role allows")
	// ErrTooManyMembers is returned when the list holds as many accounts as
	// the role of the owner allows.
	ErrTooManyMembers = errors.New("userlist: the list holds as many accounts as the role allows")
	// ErrAlreadyMember is returned when the account is a member of the list
	// already.
	ErrAlreadyMember = errors.New("userlist: the account is a member of the list already")
	// ErrNotMember is returned when the account is not a member of the list.
	ErrNotMember = errors.New("userlist: the account is not a member of the list")
	// ErrBlockedByTarget is returned when the account that is pushed blocks
	// the owner of the list.
	ErrBlockedByTarget = errors.New("userlist: the account blocks the owner of the list")
)

// Service keeps the lists of the accounts of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{queries: queries, pool: pool, cfg: cfg}
}

// Create makes a list of the account.
//
// The rules are the ones of the upstream users/lists/create endpoint: a list
// is private until its owner publishes it, and an account may not own more
// lists than its role allows.
func (s *Service) Create(ctx context.Context, owner *sqlc.User, name string, limit int) (*sqlc.UserList, error) {
	if err := s.checkListLimit(ctx, owner.ID, limit); err != nil {
		return nil, err
	}
	return s.insert(ctx, owner, name)
}

// insert writes a private list of the account without reading its limit.
func (s *Service) insert(ctx context.Context, owner *sqlc.User, name string) (*sqlc.UserList, error) {
	list := sqlc.UserList{
		ID:     mid.AID(time.Now()),
		UserID: owner.ID,
		Name:   name,
	}
	if err := s.queries.UserListCreate(ctx, sqlc.UserListCreateParams(list)); err != nil {
		return nil, fmt.Errorf("userlist: write the list: %w", err)
	}
	return &list, nil
}

// CreateFromPublic copies a public list into a list of the account.
//
// The rules are the ones of the upstream users/lists/create-from-public
// endpoint: the source list is read as anybody reads it, the members keep
// whether their replies are in the timeline of the list, and an account that
// blocks the owner is not copied.
func (s *Service) CreateFromPublic(ctx context.Context, owner *sqlc.User, name, sourceID string, listLimit, memberLimit int) (*sqlc.UserList, error) {
	public, err := s.queries.UserListExistsPublic(ctx, sourceID)
	if err != nil {
		return nil, fmt.Errorf("userlist: look up the list: %w", err)
	}
	if !public {
		return nil, ErrNoSuchList
	}

	if err := s.checkListLimit(ctx, owner.ID, listLimit); err != nil {
		return nil, err
	}

	list, err := s.insert(ctx, owner, name)
	if err != nil {
		return nil, err
	}

	members, err := s.queries.UserListMembershipAll(ctx, sourceID)
	if err != nil {
		return nil, fmt.Errorf("userlist: read the members of the list: %w", err)
	}

	for _, member := range members {
		// A membership whose account is gone is left behind rather than
		// failing the copy: the account cannot be pushed any more, and a
		// list that cannot be copied because of a row the upstream backend
		// cannot read either would hide the rest of the list.
		target, err := s.user(ctx, member.UserID)
		if err != nil {
			return nil, err
		}
		if target == nil {
			continue
		}
		if err := s.Push(ctx, owner, list, target, member.WithReplies, memberLimit); err != nil {
			if errors.Is(err, ErrBlockedByTarget) || errors.Is(err, ErrAlreadyMember) {
				continue
			}
			return nil, err
		}
	}
	return list, nil
}

// Delete removes a list of the account.
//
// The members and the favorites of the list go with it, as the foreign keys
// of the tables say.
func (s *Service) Delete(ctx context.Context, ownerID, listID string) error {
	list, err := s.OfOwner(ctx, ownerID, listID)
	if err != nil {
		return err
	}
	if err := s.queries.UserListDelete(ctx, list.ID); err != nil {
		return fmt.Errorf("userlist: delete the list: %w", err)
	}
	return nil
}

// Update changes the name of a list, whether it is public, or both.
//
// A field that the caller does not name keeps its value, which is what the
// upstream endpoint does: it hands the columns of the row to the update and
// the undefined ones are left alone.
func (s *Service) Update(ctx context.Context, ownerID, listID string, name *string, isPublic *bool) (*sqlc.UserList, error) {
	list, err := s.OfOwner(ctx, ownerID, listID)
	if err != nil {
		return nil, err
	}

	if name != nil {
		list.Name = *name
	}
	if isPublic != nil {
		list.IsPublic = *isPublic
	}

	if err := s.queries.UserListUpdate(ctx, sqlc.UserListUpdateParams{
		Name:     list.Name,
		IsPublic: list.IsPublic,
		ID:       list.ID,
	}); err != nil {
		return nil, fmt.Errorf("userlist: write the list: %w", err)
	}
	return list, nil
}

// OfOwner returns a list of the account.
func (s *Service) OfOwner(ctx context.Context, ownerID, listID string) (*sqlc.UserList, error) {
	list, err := s.queries.UserListOfOwner(ctx, sqlc.UserListOfOwnerParams{
		ID:     listID,
		UserID: ownerID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchList
	}
	if err != nil {
		return nil, fmt.Errorf("userlist: look up the list: %w", err)
	}
	return &list, nil
}

// ExistsPublic reports whether a list is there and public.
func (s *Service) ExistsPublic(ctx context.Context, listID string) (bool, error) {
	public, err := s.queries.UserListExistsPublic(ctx, listID)
	if err != nil {
		return false, fmt.Errorf("userlist: look up the list: %w", err)
	}
	return public, nil
}

// PublicByID returns a public list.
func (s *Service) PublicByID(ctx context.Context, listID string) (*sqlc.UserList, error) {
	list, err := s.queries.UserListPublicByID(ctx, listID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchList
	}
	if err != nil {
		return nil, fmt.Errorf("userlist: look up the list: %w", err)
	}
	return &list, nil
}

// AllOfOwner returns every list of the account, newest first.
func (s *Service) AllOfOwner(ctx context.Context, ownerID string) ([]sqlc.UserList, error) {
	lists, err := s.queries.UserListOfOwnerAll(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("userlist: read the lists: %w", err)
	}
	return lists, nil
}

// PublicOfOwner returns the public lists of the account, newest first.
func (s *Service) PublicOfOwner(ctx context.Context, ownerID string) ([]sqlc.UserList, error) {
	lists, err := s.queries.UserListPublicOfOwner(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("userlist: read the lists: %w", err)
	}
	return lists, nil
}

// OfOwnerByName returns the list of the account with the given name, or nil
// when there is none.
//
// The import of the lists reads it: a file names a list by its name, and a
// list that is there already is added to rather than made again.
func (s *Service) OfOwnerByName(ctx context.Context, ownerID, name string) (*sqlc.UserList, error) {
	list, err := s.queries.UserListOfOwnerByName(ctx, sqlc.UserListOfOwnerByNameParams{
		UserID: ownerID,
		Name:   name,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("userlist: look up the list by name: %w", err)
	}
	return &list, nil
}

// Ensure returns the list of the account with the given name, and writes it
// when it is not there.
//
// The import of the lists reads it rather than Create: the upstream worker
// writes the list of a line without reading the limit of the lists of the
// account, and counts only the members of a list against the role.
func (s *Service) Ensure(ctx context.Context, owner *sqlc.User, name string) (*sqlc.UserList, error) {
	list, err := s.OfOwnerByName(ctx, owner.ID, name)
	if err != nil {
		return nil, err
	}
	if list != nil {
		return list, nil
	}
	return s.insert(ctx, owner, name)
}

// MemberIDs returns the identifiers of the members of a list, oldest first.
func (s *Service) MemberIDs(ctx context.Context, listID string) ([]string, error) {
	ids, err := s.queries.UserListMembershipUserIDs(ctx, listID)
	if err != nil {
		return nil, fmt.Errorf("userlist: read the members of the list: %w", err)
	}
	return ids, nil
}

// MembershipRules returns the members of a list and whether the replies of
// each one belong to its timeline.
//
// The upstream backend reads the same rows every five seconds while a
// connection watches the stream of a list, so a member that is added or
// removed reaches the open connections without a reconnect.
func (s *Service) MembershipRules(ctx context.Context, listID string) (map[string]bool, error) {
	rows, err := s.queries.UserListMembershipAll(ctx, listID)
	if err != nil {
		return nil, fmt.Errorf("userlist: read the members of the list: %w", err)
	}

	rules := make(map[string]bool, len(rows))
	for _, row := range rows {
		rules[row.UserID] = row.WithReplies
	}
	return rules, nil
}

// Page describes the page of a list of memberships.
type Page struct {
	// SinceID is the identifier of the newest membership of the page.
	SinceID *string
	// UntilID is the identifier of the oldest membership of the page.
	UntilID *string
	// SinceDate is the moment of the newest membership of the page.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest membership of the page.
	UntilDate *time.Time
	// Limit is the number of memberships the page holds.
	Limit int
}

// Memberships returns the memberships of a list, newest first.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery,
// which every list of the upstream backend uses: an identifier wins over a
// moment, and a page that names the row it starts at and nothing that ends it
// walks the list up rather than down.
func (s *Service) Memberships(ctx context.Context, listID string, page Page) ([]sqlc.UserListMembership, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   page.SinceID,
		UntilID:   page.UntilID,
		SinceDate: page.SinceDate,
		UntilDate: page.UntilDate,
	})

	limit := int32(page.Limit)
	if limit <= 0 {
		limit = 30
	}

	if bounds.Ascending {
		rows, err := s.queries.UserListMembershipListAscending(ctx, sqlc.UserListMembershipListAscendingParams{
			UserListID: listID,
			SinceID:    bounds.SinceID,
			UntilID:    bounds.UntilID,
			Limit:      limit,
		})
		if err != nil {
			return nil, fmt.Errorf("userlist: read the members of the list: %w", err)
		}
		return rows, nil
	}

	rows, err := s.queries.UserListMembershipList(ctx, sqlc.UserListMembershipListParams{
		UserListID: listID,
		SinceID:    bounds.SinceID,
		UntilID:    bounds.UntilID,
		Limit:      limit,
	})
	if err != nil {
		return nil, fmt.Errorf("userlist: read the members of the list: %w", err)
	}
	return rows, nil
}

// Push adds an account to a list of the owner.
//
// The rules are the ones of the upstream users/lists/push endpoint: an
// account that blocks the owner is not added, a membership that is there is
// not written twice, and the list may not hold more accounts than the role of
// its owner allows.
func (s *Service) Push(ctx context.Context, owner *sqlc.User, list *sqlc.UserList, target *sqlc.User, withReplies bool, limit int) error {
	if target.ID != owner.ID {
		blocked, err := s.queries.BlockingExists(ctx, sqlc.BlockingExistsParams{
			BlockerID: target.ID,
			BlockeeID: owner.ID,
		})
		if err != nil {
			return fmt.Errorf("userlist: look up the block: %w", err)
		}
		if blocked {
			return ErrBlockedByTarget
		}
	}

	exists, err := s.queries.UserListMembershipExists(ctx, sqlc.UserListMembershipExistsParams{
		UserListID: list.ID,
		UserID:     target.ID,
	})
	if err != nil {
		return fmt.Errorf("userlist: look up the membership: %w", err)
	}
	if exists {
		return ErrAlreadyMember
	}

	if err := s.checkMemberLimit(ctx, list.ID, limit); err != nil {
		return err
	}

	if err := s.queries.UserListMembershipCreate(ctx, sqlc.UserListMembershipCreateParams{
		ID:             mid.AID(time.Now()),
		UserID:         target.ID,
		UserListID:     list.ID,
		WithReplies:    withReplies,
		UserListUserID: list.UserID,
	}); err != nil {
		return fmt.Errorf("userlist: write the membership: %w", err)
	}
	return nil
}

// Pull removes an account from a list of the owner.
//
// An account that is not a member is not an error: the upstream service
// deletes the row and does not look at what it found.
func (s *Service) Pull(ctx context.Context, list *sqlc.UserList, target *sqlc.User) error {
	if err := s.queries.UserListMembershipDelete(ctx, sqlc.UserListMembershipDeleteParams{
		UserListID: list.ID,
		UserID:     target.ID,
	}); err != nil {
		return fmt.Errorf("userlist: delete the membership: %w", err)
	}
	return nil
}

// UpdateMembership changes whether the replies of a member are in the
// timeline of the list.
//
// The upstream service fails when the account is not a member of the list:
// the endpoint has no error of its own for it, so the failure is the answer.
func (s *Service) UpdateMembership(ctx context.Context, list *sqlc.UserList, target *sqlc.User, withReplies *bool) error {
	membership, err := s.queries.UserListMembershipOf(ctx, sqlc.UserListMembershipOfParams{
		UserListID: list.ID,
		UserID:     target.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotMember
	}
	if err != nil {
		return fmt.Errorf("userlist: look up the membership: %w", err)
	}

	value := membership.WithReplies
	if withReplies != nil {
		value = *withReplies
	}

	if err := s.queries.UserListMembershipUpdate(ctx, sqlc.UserListMembershipUpdateParams{
		WithReplies: value,
		ID:          membership.ID,
	}); err != nil {
		return fmt.Errorf("userlist: write the membership: %w", err)
	}
	return nil
}

// Favorite marks a public list as a favorite of the account.
func (s *Service) Favorite(ctx context.Context, userID, listID string) error {
	if err := s.queries.UserListFavoriteCreate(ctx, sqlc.UserListFavoriteCreateParams{
		ID:         mid.AID(time.Now()),
		UserID:     userID,
		UserListID: listID,
	}); err != nil {
		return fmt.Errorf("userlist: write the favorite: %w", err)
	}
	return nil
}

// Unfavorite takes the mark of the account off a public list.
func (s *Service) Unfavorite(ctx context.Context, userID, listID string) error {
	if err := s.queries.UserListFavoriteDelete(ctx, sqlc.UserListFavoriteDeleteParams{
		UserID:     userID,
		UserListID: listID,
	}); err != nil {
		return fmt.Errorf("userlist: delete the favorite: %w", err)
	}
	return nil
}

// IsFavorite reports whether the account marked the list as a favorite.
func (s *Service) IsFavorite(ctx context.Context, userID, listID string) (bool, error) {
	exists, err := s.queries.UserListFavoriteExists(ctx, sqlc.UserListFavoriteExistsParams{
		UserID:     userID,
		UserListID: listID,
	})
	if err != nil {
		return false, fmt.Errorf("userlist: look up the favorite: %w", err)
	}
	return exists, nil
}

// FavoriteCount returns the number of accounts that marked the list as a
// favorite.
func (s *Service) FavoriteCount(ctx context.Context, listID string) (int64, error) {
	count, err := s.queries.UserListFavoriteCount(ctx, listID)
	if err != nil {
		return 0, fmt.Errorf("userlist: count the favorites: %w", err)
	}
	return count, nil
}

// checkListLimit reports whether the account may own another list.
func (s *Service) checkListLimit(ctx context.Context, ownerID string, limit int) error {
	count, err := s.queries.UserListCountOfOwner(ctx, ownerID)
	if err != nil {
		return fmt.Errorf("userlist: count the lists: %w", err)
	}
	if int(count) >= limit {
		return ErrTooManyLists
	}
	return nil
}

// checkMemberLimit reports whether a list may hold another account.
func (s *Service) checkMemberLimit(ctx context.Context, listID string, limit int) error {
	count, err := s.queries.UserListMembershipCount(ctx, listID)
	if err != nil {
		return fmt.Errorf("userlist: count the members of the list: %w", err)
	}
	if int(count) >= limit {
		return ErrTooManyMembers
	}
	return nil
}

// user returns the account with the given identifier, or nil when it is not
// there.
func (s *Service) user(ctx context.Context, id string) (*sqlc.User, error) {
	found, err := s.queries.UserOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("userlist: look up the account: %w", err)
	}
	return &found, nil
}
