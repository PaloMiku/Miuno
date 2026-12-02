/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package channel implements the channels of the instance.
//
// The upstream implementation lives in the ChannelEntityService, in the
// ChannelFollowingService and in the ChannelMutingService
// (packages/backend/src/core). This port brings the channels of the accounts
// over, together with the relations of the accounts to them.
package channel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The reasons a channel may not change.
//
// The upstream backend raises them as identifiable errors, and every endpoint
// translates them into an error of its own.
var (
	// ErrNoSuchChannel reports that the channel is not there.
	ErrNoSuchChannel = errors.New("channel: no such channel")
	// ErrAlreadyFollowing reports that the account follows the channel
	// already.
	ErrAlreadyFollowing = errors.New("channel: already following")
	// ErrNoSuchFile reports that the banner of the channel is not there.
	ErrNoSuchFile = errors.New("channel: no such file")
	// ErrAlreadyMuting reports that the account mutes the channel already.
	ErrAlreadyMuting = errors.New("channel: already muting")
	// ErrNotMuting reports that the account does not mute the channel.
	ErrNotMuting = errors.New("channel: not muting")
	// ErrExpiresAtIsPast reports that the mute of the channel ends in the
	// past.
	ErrExpiresAtIsPast = errors.New("channel: the mute ends in the past")
	// ErrPostingNotAllowed reports that the account may not write to the
	// channel.
	ErrPostingNotAllowed = errors.New("channel: posting is not allowed")
	// ErrInvalidPinnedNotes reports that the pinned notes are not a short
	// list of notes of the channel.
	ErrInvalidPinnedNotes = errors.New("channel: the pinned notes are not notes of the channel")
	// ErrNotMember reports that the account does not belong to the channel.
	ErrNotMember = errors.New("channel: the account is not a member")
	// ErrCannotChangeOwner reports that the role of the owner may not be
	// changed: the owner is the account the channel names.
	ErrCannotChangeOwner = errors.New("channel: the owner is not a member row")
	// ErrInvalidThread reports that the note is not the root of a channel
	// thread.
	ErrInvalidThread = errors.New("channel: the note is not the root of a channel thread")
	// ErrInvalidAnswer reports that the note is not a reply of the thread.
	ErrInvalidAnswer = errors.New("channel: the answer is not a reply of the thread")
)

// The roles a member of a channel may hold.
//
// The owner is not a role of a row: the channel names the account, so the
// owner may leave the members and still own the channel only by hand of the
// owner transfer. A moderator may moderate the content and the members, and
// a member takes part under the posting rule of the channel.
const (
	RoleOwner     = "owner"
	RoleMember    = "member"
	RoleModerator = "moderator"
)

// MaxPinnedNotes is the number of notes a channel may pin.
//
// The pins are the introduction of the channel on its page, not a second
// timeline: a handful is read, and a long list would cost the page a query
// for every note the visitor scrolls past.
const MaxPinnedNotes = 10

// The rules who may write to a channel.
const (
	PostingPermissionEveryone = "everyone"
	PostingPermissionMembers  = "members"
	PostingPermissionManagers = "managers"
)

// Service holds the channels of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	notes   note.Reader
	storage *drive.StorageRegistry
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, notes note.Reader, registries ...*drive.StorageRegistry) *Service {
	var registry *drive.StorageRegistry
	if len(registries) != 0 {
		registry = registries[0]
	}
	return &Service{pool: pool, queries: queries, cfg: cfg, notes: notes, storage: registry}
}

// CreateOptions describes a channel that is made.
type CreateOptions struct {
	// Name is the name of the channel.
	Name string
	// Description describes the channel.
	Description *string
	// BannerID is the file that is the banner of the channel.
	BannerID *string
	// Color is the colour of the channel.
	Color *string
	// IsSensitive marks the channel whose notes are sensitive.
	IsSensitive *bool
	// AllowRenoteToExternal lets the notes of the channel be renoted to
	// another instance.
	AllowRenoteToExternal *bool
	// PostingPermission says who may write to the channel. A nil value is
	// the old rule of every channel: everybody may write.
	PostingPermission *string
	// Rules holds the conduct of the channel, in the order the owner wants
	// it read.
	Rules []string
}

// UpdateOptions holds the values of a channel that may change.
type UpdateOptions struct {
	// Name is the name of the channel.
	Name *string
	// Description describes the channel.
	Description *string
	// ClearDescription removes the description of the channel.
	ClearDescription bool
	// BannerID is the file that is the banner of the channel.
	BannerID *string
	// ClearBanner removes the banner of the channel.
	ClearBanner bool
	// PinnedNoteIDs holds the notes the channel pins.
	PinnedNoteIDs []string
	// SetPinnedNotes tells that the notes the channel pins change.
	SetPinnedNotes bool
	// Color is the colour of the channel.
	Color *string
	// IsArchived marks a channel that nobody writes to any more.
	IsArchived *bool
	// IsSensitive marks the channel whose notes are sensitive.
	IsSensitive *bool
	// AllowRenoteToExternal lets the notes of the channel be renoted to
	// another instance.
	AllowRenoteToExternal *bool
	// PostingPermission says who may write to the channel.
	PostingPermission *string
	// Rules holds the conduct of the channel. An empty list clears it.
	Rules []string
	// SetRules tells that the conduct of the channel changes.
	SetRules bool
}

// ListOptions describes a list of the channels.
type ListOptions struct {
	// Limit is the number of rows the list holds.
	Limit int
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
	// SinceDate is the moment of the newest row of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest row of the list.
	UntilDate *time.Time
	// Owner keeps only the channels of the account.
	Owner string
	// Followed keeps only the channels the account follows.
	Followed string
	// Favorited keeps only the channels the account marked as favorites.
	Favorited string
	// Muted keeps only the channels the account muted.
	Muted string
	// Query looks the channels up by their name and their description.
	Query string
	// NameOnly looks the channels up by their name alone.
	NameOnly bool
	// OnlyActive keeps only the channels that are not archived.
	OnlyActive bool
	// OnlyNoted keeps only the channels that hold notes.
	OnlyNoted bool
	// ByLastNoted orders the list by the moment of the last note.
	ByLastNoted bool
}

// FindByID returns the channel with the given identifier.
//
// It returns nil when there is no such channel.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.Channel, error) {
	channel, err := s.queries.ChannelOfIDAny(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("channel: look up the channel: %w", err)
	}
	return &channel, nil
}

// Create makes a channel.
//
// The rules are the ones of the upstream channels/create endpoint.
func (s *Service) Create(ctx context.Context, owner *sqlc.User, opts CreateOptions) (*sqlc.Channel, error) {
	c := &sqlc.Channel{
		ID:                    mid.AID(time.Now()),
		UserID:                &owner.ID,
		Name:                  opts.Name,
		Description:           opts.Description,
		BannerID:              opts.BannerID,
		Color:                 "#5BA7FF",
		IsArchived:            false,
		IsSensitive:           false,
		AllowRenoteToExternal: true,
		NotesCount:            0,
		UsersCount:            0,
		PinnedNoteIDs:         []string{},
	}

	if opts.Color != nil {
		c.Color = *opts.Color
	}
	if opts.IsSensitive != nil {
		c.IsSensitive = *opts.IsSensitive
	}
	if opts.AllowRenoteToExternal != nil {
		c.AllowRenoteToExternal = *opts.AllowRenoteToExternal
	}
	if opts.PostingPermission == nil {
		permission := PostingPermissionEveryone
		opts.PostingPermission = &permission
	}
	if opts.Rules == nil {
		opts.Rules = []string{}
	}
	c.PostingPermission = *opts.PostingPermission
	c.Rules = opts.Rules

	if err := s.queries.ChannelCreate(ctx, sqlc.ChannelCreateParams{
		ID:                    c.ID,
		LastNotedAt:           c.LastNotedAt,
		UserID:                c.UserID,
		Name:                  c.Name,
		Description:           c.Description,
		BannerID:              c.BannerID,
		NotesCount:            c.NotesCount,
		UsersCount:            c.UsersCount,
		PinnedNoteIDs:         c.PinnedNoteIDs,
		Color:                 c.Color,
		IsArchived:            c.IsArchived,
		IsSensitive:           c.IsSensitive,
		AllowRenoteToExternal: c.AllowRenoteToExternal,
		PostingPermission:     c.PostingPermission,
		Rules:                 c.Rules,
	}); err != nil {
		return nil, fmt.Errorf("channel: write the channel: %w", err)
	}

	return c, nil
}

// Update changes the properties of a channel.
//
// The rules are the ones of the upstream channels/update endpoint.
func (s *Service) Update(ctx context.Context, c *sqlc.Channel, opts UpdateOptions) error {
	if opts.Name == nil && !opts.ClearDescription && opts.Description == nil &&
		!opts.ClearBanner && opts.BannerID == nil && !opts.SetPinnedNotes &&
		opts.Color == nil && opts.IsArchived == nil && opts.IsSensitive == nil &&
		opts.AllowRenoteToExternal == nil && opts.PostingPermission == nil &&
		!opts.SetRules {
		return nil
	}

	pinned := opts.PinnedNoteIDs
	if pinned == nil {
		pinned = []string{}
	}
	if opts.SetPinnedNotes {
		validated, err := s.validatePinnedNotes(ctx, c, pinned)
		if err != nil {
			return err
		}
		pinned = validated
	}

	if err := s.queries.ChannelUpdate(ctx, sqlc.ChannelUpdateParams{
		Name:                  opts.Name,
		Description:           opts.Description,
		ClearDescription:      opts.ClearDescription,
		BannerID:              opts.BannerID,
		ClearBanner:           opts.ClearBanner,
		PinnedNoteIDs:         pinned,
		SetPinnedNotes:        opts.SetPinnedNotes,
		Color:                 opts.Color,
		IsArchived:            opts.IsArchived,
		IsSensitive:           opts.IsSensitive,
		AllowRenoteToExternal: opts.AllowRenoteToExternal,
		PostingPermission:     opts.PostingPermission,
		Rules:                 opts.Rules,
		ID:                    c.ID,
	}); err != nil {
		return fmt.Errorf("channel: update the channel: %w", err)
	}

	return nil
}

// validatePinnedNotes checks that the pins are notes of the channel that every
// visitor may read.
//
// A pinned note is packed into the public form of the channel, so a note of
// another channel or a note the visitor may not read would be a way to publish
// it. The identifiers keep the order of the owner, and a repeated identifier is
// kept once.
func (s *Service) validatePinnedNotes(ctx context.Context, c *sqlc.Channel, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return []string{}, nil
	}
	if s.notes == nil {
		return nil, fmt.Errorf("channel: no reader for the pinned notes")
	}

	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) > MaxPinnedNotes {
		return nil, ErrInvalidPinnedNotes
	}

	notes, err := s.notes.FindByIDs(ctx, unique)
	if err != nil {
		return nil, fmt.Errorf("channel: read the pinned notes: %w", err)
	}
	if len(notes) != len(unique) {
		return nil, ErrInvalidPinnedNotes
	}
	for _, n := range notes {
		if n.ChannelID == nil || *n.ChannelID != c.ID || n.Visibility != sqlc.NoteVisibilityEnumPublic {
			return nil, ErrInvalidPinnedNotes
		}
	}

	return unique, nil
}

// List returns the channels of the instance.
//
// The rules are the ones of the upstream channels endpoints: every list has
// its own condition, and the pagination is the one of the upstream
// QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]*sqlc.Channel, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	var pattern *string
	if opts.Query != "" {
		value := "%" + likeEscape(opts.Query) + "%"
		pattern = &value
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 5
	}

	var rows []sqlc.Channel
	var err error
	filters := newListFilters(opts, bounds, pattern, limit)
	switch {
	case opts.Followed != "":
		params := sqlc.ChannelFollowedListParams{
			UserID: opts.Followed,
		}
		params.OnlyActive = filters.OnlyActive
		params.OnlyNoted = filters.OnlyNoted
		params.Pattern = filters.Pattern
		params.NameOnly = filters.NameOnly
		params.SinceID = filters.SinceID
		params.UntilID = filters.UntilID
		params.ByLastNoted = filters.ByLastNoted
		params.Limit = filters.Limit
		rows, err = s.queries.ChannelFollowedList(ctx, params)
	case opts.Favorited != "":
		params := sqlc.ChannelFavoritedListParams{
			UserID: opts.Favorited,
		}
		params.OnlyActive = filters.OnlyActive
		params.OnlyNoted = filters.OnlyNoted
		params.Pattern = filters.Pattern
		params.NameOnly = filters.NameOnly
		params.SinceID = filters.SinceID
		params.UntilID = filters.UntilID
		params.ByLastNoted = filters.ByLastNoted
		params.Limit = filters.Limit
		rows, err = s.queries.ChannelFavoritedList(ctx, params)
	case opts.Muted != "":
		params := sqlc.ChannelMutedListParams{
			UserID: opts.Muted,
		}
		params.OnlyActive = filters.OnlyActive
		params.OnlyNoted = filters.OnlyNoted
		params.Pattern = filters.Pattern
		params.NameOnly = filters.NameOnly
		params.SinceID = filters.SinceID
		params.UntilID = filters.UntilID
		params.ByLastNoted = filters.ByLastNoted
		params.Limit = filters.Limit
		rows, err = s.queries.ChannelMutedList(ctx, params)
	default:
		params := filters.common()
		params.OwnerID = optional(opts.Owner)
		params.Ascending = bounds.Ascending
		rows, err = s.queries.ChannelList(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("channel: read the channels: %w", err)
	}

	out := make([]*sqlc.Channel, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// listFilters holds the parts of a list that every query shares.
type listFilters struct {
	OnlyActive  bool
	OnlyNoted   bool
	Pattern     *string
	NameOnly    bool
	SinceID     *string
	UntilID     *string
	ByLastNoted bool
	Limit       int32
}

func newListFilters(opts ListOptions, bounds pagination.Bounds, pattern *string, limit int) listFilters {
	return listFilters{
		OnlyActive:  opts.OnlyActive,
		OnlyNoted:   opts.OnlyNoted,
		Pattern:     pattern,
		NameOnly:    opts.NameOnly,
		SinceID:     bounds.SinceID,
		UntilID:     bounds.UntilID,
		ByLastNoted: opts.ByLastNoted,
		Limit:       int32(limit),
	}
}

func (f listFilters) common() sqlc.ChannelListParams {
	return sqlc.ChannelListParams{
		OnlyActive:  f.OnlyActive,
		OnlyNoted:   f.OnlyNoted,
		Pattern:     f.Pattern,
		NameOnly:    f.NameOnly,
		SinceID:     f.SinceID,
		UntilID:     f.UntilID,
		ByLastNoted: f.ByLastNoted,
		Limit:       f.Limit,
	}
}

// optional returns the value, or nothing when the value is empty.
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// Banner returns the file that is the banner of a channel.
//
// It returns nil when there is no such file.
//
// The rules are the ones of the upstream channels/create endpoint, which looks
// the banner up in the drive.
func (s *Service) Banner(ctx context.Context, id string) (*sqlc.DriveFile, error) {
	return drive.NewServiceWithStorageRegistry(s.pool, s.queries, s.cfg, nil, s.storage).FindFile(ctx, id)
}

// Follow makes an account follow a channel.
//
// The rules are the ones of the upstream ChannelFollowingService.follow.
func (s *Service) Follow(ctx context.Context, userID, channelID string) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.ChannelFollowingCreate(ctx, sqlc.ChannelFollowingCreateParams{
			ID:        mid.AID(time.Now()),
			ChannelID: channelID,
			UserID:    userID,
		}); err != nil {
			if isDuplicate(err) {
				return ErrAlreadyFollowing
			}
			return fmt.Errorf("channel: follow the channel: %w", err)
		}
		if err := q.ChannelFollowingIncrement(ctx, channelID); err != nil {
			return fmt.Errorf("channel: count the member: %w", err)
		}
		return nil
	})
}

// Unfollow makes an account stop following a channel.
//
// The rules are the ones of the upstream ChannelFollowingService.unfollow.
func (s *Service) Unfollow(ctx context.Context, userID, channelID string) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		deleted, err := q.ChannelFollowingDelete(ctx, sqlc.ChannelFollowingDeleteParams{
			UserID:    userID,
			ChannelID: channelID,
		})
		if err != nil {
			return fmt.Errorf("channel: unfollow the channel: %w", err)
		}
		// Unfollowing a channel twice is not a failure of the second call, and
		// it must not count the member twice either.
		if deleted == 0 {
			return nil
		}
		if err := q.ChannelFollowingDecrement(ctx, channelID); err != nil {
			return fmt.Errorf("channel: count the member: %w", err)
		}
		return nil
	})
}

// IsFollowing reports whether the account follows the channel.
func (s *Service) IsFollowing(ctx context.Context, userID, channelID string) (bool, error) {
	following, err := s.queries.ChannelFollowingExists(ctx, sqlc.ChannelFollowingExistsParams{
		UserID:    userID,
		ChannelID: channelID,
	})
	if err != nil {
		return false, fmt.Errorf("channel: read the followings: %w", err)
	}
	return following, nil
}

// Member is a member of a channel, with the role the member holds.
type Member struct {
	// ID is the identifier of the membership.
	ID string
	// UserID is the account that belongs to the channel.
	UserID string
	// Role is RoleMember or RoleModerator.
	Role string
}

// MemberListOptions describes a page of the members of a channel.
type MemberListOptions struct {
	// Limit is the number of members the page holds.
	Limit int
	// SinceID is the identifier of the newest membership of the page.
	SinceID *string
	// UntilID is the identifier of the oldest membership of the page.
	UntilID *string
}

// Members returns a page of the members of a channel.
//
// The members are the accounts that follow the channel, in the order they
// joined it. The owner may not have a membership row, so the owner is read
// from the channel rather than from the page.
func (s *Service) Members(ctx context.Context, channelID string, opts MemberListOptions) ([]*Member, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}

	rows, err := s.queries.ChannelMemberList(ctx, sqlc.ChannelMemberListParams{
		ChannelID: channelID,
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		Limit:     int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("channel: read the members: %w", err)
	}

	out := make([]*Member, 0, len(rows))
	for _, row := range rows {
		out = append(out, &Member{
			ID:     row.MemberID,
			UserID: row.UserID,
			Role:   row.Role,
		})
	}
	return out, nil
}

// MemberRole returns the role of the member, or an empty value when the
// account is not a member.
func (s *Service) MemberRole(ctx context.Context, channelID, userID string) (string, error) {
	role, err := s.queries.ChannelMemberRole(ctx, sqlc.ChannelMemberRoleParams{
		UserID:    userID,
		ChannelID: channelID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("channel: read the role of the member: %w", err)
	}
	return role, nil
}

// SetMemberRole gives a member another role.
//
// Only the owner may appoint a moderator, and the owner is not a membership
// row, so the role of the owner is never changed here.
func (s *Service) SetMemberRole(ctx context.Context, c *sqlc.Channel, userID, role string) error {
	if role != RoleMember && role != RoleModerator {
		return ErrNotMember
	}
	if c.UserID != nil && *c.UserID == userID {
		return ErrCannotChangeOwner
	}

	updated, err := s.queries.ChannelMemberRoleUpdate(ctx, sqlc.ChannelMemberRoleUpdateParams{
		Role:      role,
		UserID:    userID,
		ChannelID: c.ID,
	})
	if err != nil {
		return fmt.Errorf("channel: write the role of the member: %w", err)
	}
	if updated == 0 {
		return ErrNotMember
	}
	return nil
}

// CloseThread opens or closes a channel thread.
//
// The root of the thread is the note that carries the discussion; a reply
// belongs to the thread of its root, so the state is kept on the root rather
// than on every reply.
func (s *Service) CloseThread(ctx context.Context, root *sqlc.Note, closed bool) error {
	if root == nil || root.ChannelID == nil || root.ThreadID != nil {
		return ErrInvalidThread
	}

	updated, err := s.queries.ChannelThreadClose(ctx, sqlc.ChannelThreadCloseParams{
		Closed: closed,
		NoteID: root.ID,
	})
	if err != nil {
		return fmt.Errorf("channel: close the thread: %w", err)
	}
	if updated == 0 {
		return ErrInvalidThread
	}
	return nil
}

// SetAcceptedAnswer names the reply the author of a question chose, or clears
// the answer when the reply is nil.
//
// The answer is a reply of the same thread and of the same channel. The reply
// keeps its place in the thread, so the answer is a name and not a copy.
func (s *Service) SetAcceptedAnswer(ctx context.Context, root, answer *sqlc.Note) error {
	if root == nil || root.ChannelID == nil || root.ThreadID != nil {
		return ErrInvalidThread
	}

	var answerID *string
	if answer != nil {
		if answer.ChannelID == nil || *answer.ChannelID != *root.ChannelID ||
			answer.ThreadID == nil || *answer.ThreadID != root.ID ||
			answer.Visibility != sqlc.NoteVisibilityEnumPublic {
			return ErrInvalidAnswer
		}
		answerID = &answer.ID
	}

	updated, err := s.queries.ChannelThreadAcceptAnswer(ctx, sqlc.ChannelThreadAcceptAnswerParams{
		AnswerID: answerID,
		NoteID:   root.ID,
	})
	if err != nil {
		return fmt.Errorf("channel: accept the answer: %w", err)
	}
	if updated == 0 {
		return ErrInvalidThread
	}
	return nil
}

// IsChannelModerator reports whether the account holds the moderator role of
// the channel. The owner is not a member role, and is reported separately.
func (s *Service) IsChannelModerator(ctx context.Context, channelID, userID string) (bool, error) {
	moderator, err := s.queries.ChannelModeratorExists(ctx, sqlc.ChannelModeratorExistsParams{
		UserID:    userID,
		ChannelID: channelID,
	})
	if err != nil {
		return false, fmt.Errorf("channel: read the moderators: %w", err)
	}
	return moderator, nil
}

// Favorite marks a channel as a favorite of an account.
//
// The rules are the ones of the upstream channels/favorite endpoint.
func (s *Service) Favorite(ctx context.Context, userID, channelID string) error {
	if err := s.queries.ChannelFavoriteCreate(ctx, sqlc.ChannelFavoriteCreateParams{
		ID:        mid.AID(time.Now()),
		ChannelID: channelID,
		UserID:    userID,
	}); err != nil {
		if isDuplicate(err) {
			return nil
		}
		return fmt.Errorf("channel: mark the channel as a favorite: %w", err)
	}
	return nil
}

// Unfavorite takes a channel out of the favorites of an account.
//
// The rules are the ones of the upstream channels/unfavorite endpoint.
func (s *Service) Unfavorite(ctx context.Context, userID, channelID string) error {
	if err := s.queries.ChannelFavoriteDelete(ctx, sqlc.ChannelFavoriteDeleteParams{
		UserID:    userID,
		ChannelID: channelID,
	}); err != nil {
		return fmt.Errorf("channel: take the channel out of the favorites: %w", err)
	}
	return nil
}

// IsFavorited reports whether the channel is a favorite of the account.
func (s *Service) IsFavorited(ctx context.Context, userID, channelID string) (bool, error) {
	favorited, err := s.queries.ChannelFavoriteExists(ctx, sqlc.ChannelFavoriteExistsParams{
		UserID:    userID,
		ChannelID: channelID,
	})
	if err != nil {
		return false, fmt.Errorf("channel: read the favorites: %w", err)
	}
	return favorited, nil
}

// Mute mutes a channel for an account.
//
// The rules are the ones of the upstream ChannelMutingService.mute.
func (s *Service) Mute(ctx context.Context, userID, channelID string, expiresAt *time.Time) error {
	if err := s.queries.ChannelMutingCreate(ctx, sqlc.ChannelMutingCreateParams{
		ID:        mid.AID(time.Now()),
		UserID:    userID,
		ChannelID: channelID,
		ExpiresAt: momentAt(expiresAt),
	}); err != nil {
		if isDuplicate(err) {
			return ErrAlreadyMuting
		}
		return fmt.Errorf("channel: mute the channel: %w", err)
	}
	return nil
}

// Unmute takes a channel out of the muted channels of an account.
//
// The rules are the ones of the upstream ChannelMutingService.unmute.
func (s *Service) Unmute(ctx context.Context, userID, channelID string) error {
	if err := s.queries.ChannelMutingDelete(ctx, sqlc.ChannelMutingDeleteParams{
		UserID:    userID,
		ChannelID: channelID,
	}); err != nil {
		return fmt.Errorf("channel: unmute the channel: %w", err)
	}
	return nil
}

// IsMuted reports whether the account mutes the channel.
func (s *Service) IsMuted(ctx context.Context, userID, channelID string) (bool, error) {
	muted, err := s.queries.ChannelMutingExists(ctx, sqlc.ChannelMutingExistsParams{
		UserID:    userID,
		ChannelID: channelID,
		Now:       sqlc.Now(),
	})
	if err != nil {
		return false, fmt.Errorf("channel: read the muted channels: %w", err)
	}
	return muted, nil
}

// MutedChannelIDs returns the identifiers of the channels the account mutes.
//
// The rules are the ones of the upstream ChannelMutingService.list.
func (s *Service) MutedChannelIDs(ctx context.Context, userID string) ([]string, error) {
	out, err := s.queries.ChannelMutedIDs(ctx, sqlc.ChannelMutedIDsParams{
		UserID: userID,
		Now:    sqlc.Now(),
	})
	if err != nil {
		return nil, fmt.Errorf("channel: read the muted channels: %w", err)
	}
	return out, nil
}

// PackOptions describes the packing of a channel.
type PackOptions struct {
	// Me is the account the channel is packed for.
	//
	// A nil value packs the channel for everybody, so that it holds no
	// relation of the account.
	Me *sqlc.User
	// Detailed adds the notes the channel pins.
	Detailed bool
}

// packState holds the answers a page of channels shares.
type packState struct {
	// bannerURLs holds the address of the banner of every channel that has
	// one, by the identifier of the file.
	bannerURLs map[string]string

	// following, favorited, muted, moderated and unread hold the relation of
	// the caller to the channels of the page, by the identifier of the
	// channel.
	following map[string]bool
	favorited map[string]bool
	muted     map[string]bool
	moderated map[string]bool
	unread    map[string]bool
}

// Pack renders a channel in the packed form that the API returns.
//
// The rules are the ones of the upstream ChannelEntityService.pack.
func (s *Service) Pack(ctx context.Context, c *sqlc.Channel, opts PackOptions) (map[string]any, error) {
	return s.packWith(ctx, c, opts, nil)
}

// PackMany renders a list of channels in one batch.
//
// The banners and the relations of the caller are read for the whole list
// rather than once per channel, so a page costs one round of queries.
func (s *Service) PackMany(ctx context.Context, channels []*sqlc.Channel, opts PackOptions) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(channels))
	if len(channels) == 0 {
		return out, nil
	}

	state := &packState{
		bannerURLs: map[string]string{},
		following:  map[string]bool{},
		favorited:  map[string]bool{},
		muted:      map[string]bool{},
		moderated:  map[string]bool{},
		unread:     map[string]bool{},
	}

	bannerIDs := make([]string, 0, len(channels))
	for _, c := range channels {
		if c == nil {
			return nil, fmt.Errorf("channel: cannot pack a missing channel")
		}
		if c.BannerID != nil {
			bannerIDs = append(bannerIDs, *c.BannerID)
		}
	}
	if len(bannerIDs) > 0 {
		files, err := drive.NewServiceWithStorageRegistry(s.pool, s.queries, s.cfg, nil, s.storage).FindByIDs(ctx, bannerIDs)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			state.bannerURLs[file.ID] = drive.PublicURL(file)
		}
	}

	channelIDs := make([]string, 0, len(channels))
	for _, c := range channels {
		channelIDs = append(channelIDs, c.ID)
	}

	if opts.Me != nil {
		following, err := s.queries.ChannelFollowingIDsOfUser(ctx, opts.Me.ID)
		if err != nil {
			return nil, fmt.Errorf("channel: read the followings: %w", err)
		}
		for _, id := range following {
			state.following[id] = true
		}

		favorited, err := s.queries.ChannelFavoriteIDsOfUser(ctx, opts.Me.ID)
		if err != nil {
			return nil, fmt.Errorf("channel: read the favorites: %w", err)
		}
		for _, id := range favorited {
			state.favorited[id] = true
		}

		muted, err := s.queries.ChannelMutingIDsOfUser(ctx, sqlc.ChannelMutingIDsOfUserParams{
			UserID: opts.Me.ID,
			Now:    sqlc.Now(),
		})
		if err != nil {
			return nil, fmt.Errorf("channel: read the muted channels: %w", err)
		}
		for _, id := range muted {
			state.muted[id] = true
		}

		moderated, err := s.queries.ChannelModeratorIDsOfUser(ctx, opts.Me.ID)
		if err != nil {
			return nil, fmt.Errorf("channel: read the moderated channels: %w", err)
		}
		for _, id := range moderated {
			state.moderated[id] = true
		}

		reads, err := s.queries.ChannelLastReadsOfUser(ctx, sqlc.ChannelLastReadsOfUserParams{
			UserID:     opts.Me.ID,
			ChannelIDs: channelIDs,
		})
		if err != nil {
			return nil, fmt.Errorf("channel: read the read markers: %w", err)
		}
		lastReads := make(map[string]time.Time, len(reads))
		for _, read := range reads {
			lastReads[read.ChannelID] = read.LastReadAt.Time
		}

		for _, c := range channels {
			if !sqlc.HasMoment(c.LastNotedAt) {
				continue
			}
			lastRead, ok := lastReads[c.ID]
			if !ok || lastRead.Before(c.LastNotedAt.Time) {
				state.unread[c.ID] = true
			}
		}
	}

	for _, c := range channels {
		packed, err := s.packWith(ctx, c, opts, state)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// packWith renders a channel, with the answers of its page when they are
// known.
func (s *Service) packWith(ctx context.Context, c *sqlc.Channel, opts PackOptions, state *packState) (map[string]any, error) {
	if c == nil {
		return nil, fmt.Errorf("channel: cannot pack a missing channel")
	}

	createdAt, err := mid.ParseAID(c.ID)
	if err != nil {
		return nil, fmt.Errorf("channel: read the creation time: %w", err)
	}

	var bannerURL *string
	if c.BannerID != nil {
		if state != nil {
			if url, ok := state.bannerURLs[*c.BannerID]; ok {
				bannerURL = &url
			}
		} else {
			file, err := drive.NewServiceWithStorageRegistry(s.pool, s.queries, s.cfg, nil, s.storage).FindFile(ctx, *c.BannerID)
			if err != nil {
				return nil, err
			}
			if file != nil {
				url := drive.PublicURL(file)
				bannerURL = &url
			}
		}
	}

	out := map[string]any{
		"id":                    c.ID,
		"createdAt":             createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"lastNotedAt":           nil,
		"name":                  c.Name,
		"description":           c.Description,
		"userId":                c.UserID,
		"bannerUrl":             bannerURL,
		"bannerId":              c.BannerID,
		"pinnedNoteIds":         c.PinnedNoteIDs,
		"color":                 c.Color,
		"isArchived":            c.IsArchived,
		"usersCount":            c.UsersCount,
		"notesCount":            c.NotesCount,
		"isSensitive":           c.IsSensitive,
		"allowRenoteToExternal": c.AllowRenoteToExternal,
		"postingPermission":     c.PostingPermission,
		"rules":                 c.Rules,
	}

	if sqlc.HasMoment(c.LastNotedAt) {
		out["lastNotedAt"] = sqlc.Moment(c.LastNotedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
	}

	if opts.Me != nil {
		if state != nil {
			out["isFollowing"] = state.following[c.ID]
			out["isFavorited"] = state.favorited[c.ID]
			out["isMuting"] = state.muted[c.ID]
			out["isModerator"] = state.moderated[c.ID]
			out["hasUnreadNote"] = state.unread[c.ID]
		} else {
			following, err := s.IsFollowing(ctx, opts.Me.ID, c.ID)
			if err != nil {
				return nil, err
			}
			favorited, err := s.IsFavorited(ctx, opts.Me.ID, c.ID)
			if err != nil {
				return nil, err
			}
			muting, err := s.IsMuted(ctx, opts.Me.ID, c.ID)
			if err != nil {
				return nil, err
			}

			moderating, err := s.IsChannelModerator(ctx, c.ID, opts.Me.ID)
			if err != nil {
				return nil, err
			}

			out["isFollowing"] = following
			out["isFavorited"] = favorited
			out["isMuting"] = muting
			out["isModerator"] = moderating
			unread, err := s.HasUnread(ctx, opts.Me.ID, c.ID)
			if err != nil {
				return nil, err
			}
			out["hasUnreadNote"] = unread
		}
	}

	if opts.Detailed {
		pinned, err := s.packedPinnedNotes(ctx, c, opts.Me)
		if err != nil {
			return nil, err
		}
		out["pinnedNotes"] = pinned
	}

	return out, nil
}

// HasUnread reports whether the account has a note of the channel it has not
// read yet.
func (s *Service) HasUnread(ctx context.Context, userID, channelID string) (bool, error) {
	marker, err := s.queries.ChannelReadOfUserAndChannel(ctx, sqlc.ChannelReadOfUserAndChannelParams{
		UserID:    userID,
		ChannelID: channelID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		found, err := s.queries.ChannelOfIDAny(ctx, channelID)
		if err != nil {
			return false, fmt.Errorf("channel: read the channel: %w", err)
		}
		return sqlc.HasMoment(found.LastNotedAt), nil
	}
	if err != nil {
		return false, fmt.Errorf("channel: read the marker: %w", err)
	}
	found, err := s.queries.ChannelOfIDAny(ctx, channelID)
	if err != nil {
		return false, fmt.Errorf("channel: read the channel: %w", err)
	}
	if !sqlc.HasMoment(found.LastNotedAt) {
		return false, nil
	}
	return marker.LastReadAt.Time.Before(found.LastNotedAt.Time), nil
}

// MarkRead writes the moment an account read a channel.
//
// A marker that is already there is moved forward, never backward: a client
// that is behind the other devices of the account cannot make an older note
// unread again.
func (s *Service) MarkRead(ctx context.Context, userID, channelID string, moment time.Time) error {
	err := s.queries.ChannelReadUpsert(ctx, sqlc.ChannelReadUpsertParams{
		ID:         mid.AID(time.Now()),
		UserID:     userID,
		ChannelID:  channelID,
		LastReadAt: sqlc.At(moment),
	})
	if err != nil {
		return fmt.Errorf("channel: write the read marker: %w", err)
	}
	return nil
}

// packedPinnedNotes renders the notes the channel pins.
//
// The rules are the ones of the upstream ChannelEntityService.pack: the notes
// keep the order of the channel.
func (s *Service) packedPinnedNotes(ctx context.Context, c *sqlc.Channel, me *sqlc.User) ([]any, error) {
	out := []any{}
	if len(c.PinnedNoteIDs) == 0 {
		return out, nil
	}

	// The notes are packed with one packer, so that the authors and the roles
	// of the pins are read once for the list rather than once per note.
	return s.notes.PackPinnedNotes(ctx, c.PinnedNoteIDs, me)
}

// TimelineOptions describes the notes of a channel.
type TimelineOptions struct {
	// Limit is the number of notes the list holds.
	Limit int
	// SinceID is the identifier of the newest note of the list.
	SinceID *string
	// UntilID is the identifier of the oldest note of the list.
	UntilID *string
	// SinceDate is the moment of the newest note of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest note of the list.
	UntilDate *time.Time
	// Hashtag keeps the notes that carry the hashtag, which is normalized by
	// the caller the way the note stores it.
	Hashtag *string
	// WithFiles keeps the notes that carry a file.
	WithFiles bool
}

// Timeline returns the notes of the channel.
//
// The rules are the ones of the upstream channels/timeline endpoint: the notes
// of the channels the caller muted are left out.
func (s *Service) Timeline(ctx context.Context, c *sqlc.Channel, me *sqlc.User, opts TimelineOptions) ([]*sqlc.Note, error) {
	none, local := false, false
	if me == nil {
		var err error
		none, local, err = notequery.VisitorFlags(ctx, s.pool)
		if err != nil {
			return nil, err
		}
	}

	var muted []string
	if me != nil {
		ids, err := s.MutedChannelIDs(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		// The channel that is looked at is never left out.
		muted = without(ids, c.ID)
	}
	if muted == nil {
		muted = []string{}
	}

	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	rows, err := s.queries.ChannelNotes(ctx, sqlc.ChannelNotesParams{
		ChannelID:     c.ID,
		MeID:          notequery.MeID(me),
		VisitorNone:   none,
		VisitorLocal:  local,
		MutedChannels: muted,
		SinceID:       since,
		UntilID:       until,
		Hashtag:       opts.Hashtag,
		WithFiles:     opts.WithFiles,
		Ascending:     ascending,
		Limit:         notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, err
	}

	out := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// without returns the values of the list that are not in the other list.
func without(list []string, value string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item == value {
			continue
		}
		out = append(out, item)
	}
	return out
}

// likeEscape takes the characters of a pattern that mean something to the
// database out of it.
//
// The rules are the ones of the upstream misc/sql-like-escape.
func likeEscape(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(value)
}

// isDuplicate reports whether the error is the one of a row that is there
// already.
//
// The rules are the ones of the upstream misc/is-duplicate-key-value-error.
func isDuplicate(err error) bool {
	var pgError *pgconn.PgError
	if !errors.As(err, &pgError) {
		return false
	}
	return pgError.Code == "23505"
}

// momentAt returns the moment a caller names, and nothing when the caller
// names none.
//
// The rows of the tree hold their moments in the type of the driver, and a
// column that holds no moment is a column that holds nothing.
func momentAt(moment *time.Time) pgtype.Timestamptz {
	if moment == nil {
		return pgtype.Timestamptz{}
	}
	return sqlc.At(*moment)
}
