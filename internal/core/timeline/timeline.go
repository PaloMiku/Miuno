/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package timeline reads the timelines of the instance.
//
// The upstream backend reads the timelines from Redis when the fanout
// timeline is on, and from the database otherwise. This port always reads
// them from the database, which keeps the storage footprint small and stays
// correct when several instances share one database.
//
// The filters of the timelines are the ones of the upstream QueryService, so
// that a caller sees the same notes as it would see on the upstream backend.
//
// Every timeline has two statements rather than one with the direction as a
// parameter of it. The identifier of a note is what a page is ordered by, and
// an ORDER BY of a CASE over the direction cannot use an index: PostgreSQL
// keeps the CASE, reads every note the filter matches and sorts the whole of
// them to answer the first page. Measured over two hundred thousand notes of
// the test of the plan, the statement answered in 0.3 ms under a plan made for
// the values of that call, and in 198 ms under the plan a process that has run
// it many times settles on, with the sort spilled to disk. The two statements
// differ in the ORDER BY alone; the filter is the same text in both, and the
// test of the package reads the same page in both directions to catch a
// filter that drifts.
package timeline

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/perfcache"
	"github.com/PaloMiku/miuno/internal/core/perfconfig"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// ErrNoUser is returned when a timeline that needs a user is asked for one
// that is not there.
var ErrNoUser = errors.New("timeline: the timeline needs a user")

// Service reads the timelines of the instance.
type Service struct {
	queries  *sqlc.Queries
	pool     *db.Pool
	cfg      *config.Config
	cache    *perfcache.Manager
	settings func() perfconfig.Settings

	revMu       sync.Mutex
	revAt       time.Time
	revNote     int64
	revRelation int64
	revOK       bool
}

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// Options describes a request for a timeline.
type Options struct {
	// Limit is the number of notes the timeline holds.
	Limit int
	// SinceID is the identifier of the newest note of the timeline.
	SinceID *string
	// UntilID is the identifier of the oldest note of the timeline.
	UntilID *string
	// SinceDate is the moment of the newest note of the timeline.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest note of the timeline.
	UntilDate *time.Time
	// WithFiles keeps only the notes that hold files.
	WithFiles bool
	// WithRenotes keeps the notes that are pure renotes.
	WithRenotes bool
	// WithBots keeps the notes of bot accounts.
	WithBots bool
	// WithReplies keeps the replies to the notes of other users.
	WithReplies bool
	// IncludeMyRenotes keeps the renotes of the caller.
	IncludeMyRenotes bool
	// IncludeRenotedMyNotes keeps the renotes of the notes of the caller.
	IncludeRenotedMyNotes bool
	// IncludeLocalRenotes keeps the renotes of the notes of this instance.
	IncludeLocalRenotes bool
	// OnlyPinned keeps only the notes that the owner of the page pinned.
	//
	// The network asks for them by the parameter `pinned`, and the port pins
	// the notes of an account on its profile, the way the upstream backend
	// does.
	OnlyPinned bool
	// Order is the order of the timeline.
	//
	// An empty value lets the pagination decide it: the newest note first,
	// and the oldest first when only a starting point is given. The network
	// asks for the oldest first when it walks forward through a timeline,
	// and it says so with the parameter `min_id`.
	Order string
}

// Home returns the notes of the timeline of the caller.
//
// The timeline holds the notes of the users the caller follows, the notes of
// the channels it follows and its own notes.
func (s *Service) Home(ctx context.Context, me *sqlc.User, opts Options) ([]*sqlc.Note, error) {
	if me == nil {
		return nil, ErrNoUser
	}

	followees, err := s.followees(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	mutedChannels, err := s.mutedChannels(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	followedChannels, err := s.followedChannels(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	// A channel the caller muted is not followed any more.
	followedChannels = without(followedChannels, mutedChannels)

	meOrFollowees := append([]string{me.ID}, followees...)

	since, until, ascending := s.bounds(opts)

	// The direction picks one of the two statements of the timeline rather
	// than a parameter of one: see the comment of the package.
	//
	// The parameters are built once and converted to the parameters of the
	// other statement, which compiles only while the two carry the same ones:
	// a filter that is added to one of them stops this file from building
	// instead of leaving the two to drift apart.
	params := sqlc.TimelineHomeParams{
		FollowedChannels:      nonNil(followedChannels),
		MeOrFollowees:         meOrFollowees,
		MutedChannels:         nonNil(mutedChannels),
		MeID:                  &me.ID,
		IncludeMyRenotes:      opts.IncludeMyRenotes,
		IncludeRenotedMyNotes: opts.IncludeRenotedMyNotes,
		IncludeLocalRenotes:   opts.IncludeLocalRenotes,
		WithFiles:             opts.WithFiles,
		WithRenotes:           opts.WithRenotes,
		SinceID:               since,
		UntilID:               until,
		Limit:                 notequery.Limit(opts.Limit),
	}

	loader := func() ([]sqlc.Note, error) {
		if ascending {
			return s.queries.TimelineHomeAscending(ctx, sqlc.TimelineHomeAscendingParams(params))
		}
		return s.queries.TimelineHome(ctx, params)
	}
	revalidate := commonRevalidate("home", &me.ID, false, false, opts.WithFiles)
	revalidate.FollowedChannels = nonNil(followedChannels)
	revalidate.MeOrFollowees = meOrFollowees
	revalidate.MutedChannels = nonNil(mutedChannels)
	revalidate.IncludeMyRenotes = opts.IncludeMyRenotes
	revalidate.IncludeRenotedMyNotes = opts.IncludeRenotedMyNotes
	revalidate.IncludeLocalRenotes = opts.IncludeLocalRenotes
	revalidate.CheckWithRenotes = true
	revalidate.WithRenotes = params.WithRenotes
	rows, err := s.readCachedTimeline(ctx, "home", until != nil, true, cacheGateHome,
		since, until, ascending, opts.Limit, revalidate, loader)
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// Local returns the notes of the local timeline.
//
// The local timeline holds the public notes of this instance that belong to
// no channel.
func (s *Service) Local(ctx context.Context, me *sqlc.User, opts Options) ([]*sqlc.Note, error) {
	flags, err := s.visitorFlags(ctx, me)
	if err != nil {
		return nil, err
	}

	var mutedChannels []string
	if me != nil {
		mutedChannels, err = s.mutedChannels(ctx, me.ID)
		if err != nil {
			return nil, err
		}
	}

	since, until, ascending := s.bounds(opts)

	params := sqlc.TimelineLocalParams{
		MeID:          notequery.MeID(me),
		VisitorNone:   flags.none,
		VisitorLocal:  flags.local,
		MutedChannels: nonNil(mutedChannels),
		WithFiles:     opts.WithFiles,
		WithReplies:   opts.WithReplies,
		SinceID:       since,
		UntilID:       until,
		Limit:         notequery.Limit(opts.Limit),
	}

	loader := func() ([]sqlc.Note, error) {
		if ascending {
			return s.queries.TimelineLocalAscending(ctx, sqlc.TimelineLocalAscendingParams(params))
		}
		return s.queries.TimelineLocal(ctx, params)
	}
	revalidate := commonRevalidate("local", notequery.MeID(me), flags.none, flags.local, opts.WithFiles)
	revalidate.MutedChannels = nonNil(mutedChannels)
	revalidate.WithReplies = opts.WithReplies
	revalidate.IncludeMyRenotes = true
	revalidate.IncludeRenotedMyNotes = true
	revalidate.IncludeLocalRenotes = true
	rows, err := s.readCachedTimeline(ctx, "local", until != nil, true, cacheGateHome,
		since, until, ascending, opts.Limit, revalidate, loader)
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// Global returns the notes of the global timeline.
//
// The global timeline holds the public notes of every instance that belong to
// no channel.
func (s *Service) Global(ctx context.Context, me *sqlc.User, opts Options) ([]*sqlc.Note, error) {
	flags, err := s.visitorFlags(ctx, me)
	if err != nil {
		return nil, err
	}

	since, until, ascending := s.bounds(opts)

	params := sqlc.TimelineGlobalParams{
		MeID:        notequery.MeID(me),
		VisitorNone: flags.none,
		WithFiles:   opts.WithFiles,
		WithRenotes: opts.WithRenotes,
		SinceID:     since,
		UntilID:     until,
		Limit:       notequery.Limit(opts.Limit),
	}

	loader := func() ([]sqlc.Note, error) {
		if ascending {
			return s.queries.TimelineGlobalAscending(ctx, sqlc.TimelineGlobalAscendingParams(params))
		}
		return s.queries.TimelineGlobal(ctx, params)
	}
	revalidate := commonRevalidate("global", notequery.MeID(me), flags.none, flags.local, opts.WithFiles)
	revalidate.CheckWithRenotes = true
	revalidate.WithRenotes = opts.WithRenotes
	revalidate.IncludeMyRenotes = true
	revalidate.IncludeRenotedMyNotes = true
	revalidate.IncludeLocalRenotes = true
	rows, err := s.readCachedTimeline(ctx, "global", until != nil, true, cacheGateHome,
		since, until, ascending, opts.Limit, revalidate, loader)
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// Bubble returns the notes of the bubble timeline.
//
// The bubble timeline holds the public notes of the instances that are on the
// bubble timeline and belong to no channel.
func (s *Service) Bubble(ctx context.Context, me *sqlc.User, opts Options) ([]*sqlc.Note, error) {
	flags, err := s.visitorFlags(ctx, me)
	if err != nil {
		return nil, err
	}

	since, until, ascending := s.bounds(opts)

	params := sqlc.TimelineBubbleParams{
		MeID:        notequery.MeID(me),
		VisitorNone: flags.none,
		WithFiles:   opts.WithFiles,
		WithRenotes: opts.WithRenotes,
		WithBots:    opts.WithBots,
		SinceID:     since,
		UntilID:     until,
		Limit:       notequery.Limit(opts.Limit),
	}

	if ascending {
		rows, err := s.queries.TimelineBubbleAscending(ctx, sqlc.TimelineBubbleAscendingParams(params))
		if err != nil {
			return nil, err
		}
		return notePointers(rows), nil
	}
	rows, err := s.queries.TimelineBubble(ctx, params)
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// User returns the notes of the timeline of a user.
func (s *Service) User(ctx context.Context, me *sqlc.User, userID string, opts Options) ([]*sqlc.Note, error) {
	flags, err := s.visitorFlags(ctx, me)
	if err != nil {
		return nil, err
	}

	since, until, ascending := s.bounds(opts)

	params := sqlc.TimelineUserParams{
		UserID:       userID,
		MeID:         notequery.MeID(me),
		VisitorNone:  flags.none,
		VisitorLocal: flags.local,
		WithFiles:    opts.WithFiles,
		WithReplies:  opts.WithReplies,
		OnlyPinned:   opts.OnlyPinned,
		SinceID:      since,
		UntilID:      until,
		Limit:        notequery.Limit(opts.Limit),
	}

	loader := func() ([]sqlc.Note, error) {
		if ascending {
			return s.queries.TimelineUserAscending(ctx, sqlc.TimelineUserAscendingParams(params))
		}
		return s.queries.TimelineUser(ctx, params)
	}
	revalidate := commonRevalidate("user", notequery.MeID(me), flags.none, flags.local, opts.WithFiles)
	revalidate.TargetUserID = userID
	revalidate.WithReplies = opts.WithReplies
	revalidate.OnlyPinned = opts.OnlyPinned
	revalidate.IncludeMyRenotes = true
	revalidate.IncludeRenotedMyNotes = true
	revalidate.IncludeLocalRenotes = true
	rows, err := s.readCachedTimeline(ctx, "user", until != nil, !opts.OnlyPinned, cacheGateUser,
		since, until, ascending, opts.Limit, revalidate, loader)
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// UserList returns the notes of the timeline of a list of accounts.
//
// The list is read by the caller before the timeline is asked for, because
// the membership of the caller is the rule of the endpoint rather than a
// filter of the query. The timeline holds the notes of the members of the
// list, no note of a channel, and a reply only when it answers the member
// itself, the caller, or a member that asked for its replies.
func (s *Service) UserList(ctx context.Context, me *sqlc.User, listID string, opts Options) ([]*sqlc.Note, error) {
	if me == nil {
		return nil, ErrNoUser
	}

	mutedChannels, err := s.mutedChannels(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	since, until, ascending := s.bounds(opts)

	params := sqlc.TimelineUserListParams{
		ListID:                listID,
		MeID:                  me.ID,
		IncludeMyRenotes:      opts.IncludeMyRenotes,
		IncludeRenotedMyNotes: opts.IncludeRenotedMyNotes,
		IncludeLocalRenotes:   opts.IncludeLocalRenotes,
		WithFiles:             opts.WithFiles,
		WithRenotes:           opts.WithRenotes,
		MutedChannels:         nonNil(mutedChannels),
		SinceID:               since,
		UntilID:               until,
		Limit:                 notequery.Limit(opts.Limit),
	}

	loader := func() ([]sqlc.Note, error) {
		if ascending {
			return s.queries.TimelineUserListAscending(ctx, sqlc.TimelineUserListAscendingParams(params))
		}
		return s.queries.TimelineUserList(ctx, params)
	}
	revalidate := commonRevalidate("list", &me.ID, false, false, opts.WithFiles)
	revalidate.TargetListID = listID
	revalidate.MutedChannels = nonNil(mutedChannels)
	revalidate.IncludeMyRenotes = opts.IncludeMyRenotes
	revalidate.IncludeRenotedMyNotes = opts.IncludeRenotedMyNotes
	revalidate.IncludeLocalRenotes = opts.IncludeLocalRenotes
	revalidate.CheckWithRenotes = true
	revalidate.WithRenotes = opts.WithRenotes
	rows, err := s.readCachedTimeline(ctx, "list", until != nil, true, cacheGateList,
		since, until, ascending, opts.Limit, revalidate, loader)
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// Hybrid returns the notes of the social timeline.
//
// The social timeline holds the notes of the users the caller follows, the
// public notes of this instance and the notes of the channels it follows.
func (s *Service) Hybrid(ctx context.Context, me *sqlc.User, opts Options) ([]*sqlc.Note, error) {
	if me == nil {
		return nil, ErrNoUser
	}

	followees, err := s.followees(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	mutedChannels, err := s.mutedChannels(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	followedChannels, err := s.followedChannels(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	followedChannels = without(followedChannels, mutedChannels)

	meOrFollowees := append([]string{me.ID}, followees...)

	since, until, ascending := s.bounds(opts)

	params := sqlc.TimelineHybridParams{
		MeOrFollowees:         meOrFollowees,
		FollowedChannels:      nonNil(followedChannels),
		MutedChannels:         nonNil(mutedChannels),
		WithReplies:           opts.WithReplies,
		MeID:                  &me.ID,
		IncludeMyRenotes:      opts.IncludeMyRenotes,
		IncludeRenotedMyNotes: opts.IncludeRenotedMyNotes,
		IncludeLocalRenotes:   opts.IncludeLocalRenotes,
		WithFiles:             opts.WithFiles,
		SinceID:               since,
		UntilID:               until,
		Limit:                 notequery.Limit(opts.Limit),
	}

	loader := func() ([]sqlc.Note, error) {
		if ascending {
			return s.queries.TimelineHybridAscending(ctx, sqlc.TimelineHybridAscendingParams(params))
		}
		return s.queries.TimelineHybrid(ctx, params)
	}
	revalidate := commonRevalidate("hybrid", &me.ID, false, false, opts.WithFiles)
	revalidate.FollowedChannels = nonNil(followedChannels)
	revalidate.MeOrFollowees = meOrFollowees
	revalidate.MutedChannels = nonNil(mutedChannels)
	revalidate.WithReplies = opts.WithReplies
	revalidate.IncludeMyRenotes = opts.IncludeMyRenotes
	revalidate.IncludeRenotedMyNotes = opts.IncludeRenotedMyNotes
	revalidate.IncludeLocalRenotes = opts.IncludeLocalRenotes
	rows, err := s.readCachedTimeline(ctx, "hybrid", until != nil, true, cacheGateHome,
		since, until, ascending, opts.Limit, revalidate, loader)
	if err != nil {
		return nil, err
	}
	return notePointers(rows), nil
}

// bounds returns the two ends of the timeline and the direction it walks in.
//
// A caller that names the order asks for it rather than for the order of the
// pagination: the network reads a timeline up when it walks forward through
// it, and it says so with the parameter `min_id`.
func (s *Service) bounds(opts Options) (since, until *string, ascending bool) {
	since, until, ascending = notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)
	if opts.Order != "" {
		ascending = opts.Order == "ASC"
	}
	return since, until, ascending
}

// visitorFlags reads the settings that tell which notes a visitor reads.
func (s *Service) visitorFlags(ctx context.Context, me *sqlc.User) (noteFlags, error) {
	if me != nil {
		return noteFlags{}, nil
	}
	none, local, err := notequery.VisitorFlags(ctx, s.pool)
	if err != nil {
		return noteFlags{}, err
	}
	return noteFlags{none: none, local: local}, nil
}

// noteFlags holds the settings of a visitor.
type noteFlags struct {
	none  bool
	local bool
}

// nonNil returns the list, or an empty list when it is nil.
func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// notePointers returns the notes as a list of pointers.
func notePointers(rows []sqlc.Note) []*sqlc.Note {
	out := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}

// followees returns the identifiers of the users the user follows.
func (s *Service) followees(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.queries.TimelineFollowees(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("timeline: read the followings: %w", err)
	}
	return rows, nil
}

// followedChannels returns the identifiers of the channels the user follows.
func (s *Service) followedChannels(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.queries.TimelineFollowedChannels(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("timeline: read the followed channels: %w", err)
	}
	return rows, nil
}

// mutedChannels returns the identifiers of the channels the user muted.
//
// A mute that ends is not a mute any more.
func (s *Service) mutedChannels(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.queries.TimelineMutedChannels(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("timeline: read the muted channels: %w", err)
	}
	return rows, nil
}

// without returns the values of the list that are not in the other list.
func without(list, other []string) []string {
	if len(other) == 0 {
		return list
	}

	removed := make(map[string]bool, len(other))
	for _, value := range other {
		removed[value] = true
	}

	out := make([]string, 0, len(list))
	for _, value := range list {
		if !removed[value] {
			out = append(out, value)
		}
	}
	return out
}
