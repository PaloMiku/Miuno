/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package draft reads and writes the drafts of the notes of the accounts.
//
// A draft holds a note that an account writes but has not sent yet. The rules
// are the ones of the upstream NoteDraftService
// (packages/backend/src/core/NoteDraftService.ts) and of the
// NoteDraftEntityService.
package draft

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/channel"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/schedulqueue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors of the domain of the drafts.
//
// The upstream backend names them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
var (
	// ErrNoSuchDraft is returned when there is no such draft.
	ErrNoSuchDraft = errors.New("draft: no such note draft")
	// ErrTooManyDrafts is returned when the account holds too many drafts.
	ErrTooManyDrafts = errors.New("draft: too many drafts")
	// ErrTooManyScheduledNotes is returned when the account holds too many
	// scheduled notes.
	ErrTooManyScheduledNotes = errors.New("draft: too many scheduled notes")
	// ErrScheduledAtRequired is returned when a scheduled note holds no
	// moment to be sent at.
	ErrScheduledAtRequired = errors.New("draft: scheduledAt is required")
	// ErrScheduledAtMustBeInFuture is returned when a scheduled note names a
	// moment that has passed.
	ErrScheduledAtMustBeInFuture = errors.New("draft: scheduledAt must be in the future")
	// ErrExpiredPoll is returned when the poll of the draft has ended.
	ErrExpiredPoll = errors.New("draft: the poll is already expired")
	// ErrNoSuchFile is returned when the draft names a file of another
	// account.
	ErrNoSuchFile = errors.New("draft: no such file")
	// ErrNoSuchRenote is returned when the draft renotes a note that is not
	// there.
	ErrNoSuchRenote = errors.New("draft: no such renote")
	// ErrCannotRenote is returned when the draft renotes a pure renote.
	ErrCannotRenote = errors.New("draft: cannot renote")
	// ErrCannotRenoteToExternal is returned when the draft renotes a note of
	// a channel that does not allow it.
	ErrCannotRenoteToExternal = errors.New("draft: cannot renote to external")
	// ErrYouHaveBeenBlocked is returned when the account of the note blocked
	// the caller.
	ErrYouHaveBeenBlocked = errors.New("draft: you have been blocked")
	// ErrCannotRenoteDueToVisibility is returned when the note the draft
	// renotes is not visible to the caller.
	ErrCannotRenoteDueToVisibility = errors.New("draft: cannot renote due to visibility")
	// ErrNoSuchChannel is returned when the draft names a channel that is not
	// there.
	ErrNoSuchChannel = errors.New("draft: no such channel")
	// ErrNoSuchChannelTag is returned when the draft names a tag that the
	// channel does not hold.
	ErrNoSuchChannelTag = errors.New("draft: no such channel tag")
	// ErrNoSuchReply is returned when the draft replies to a note that is not
	// there.
	ErrNoSuchReply = errors.New("draft: no such reply")
	// ErrCannotReplyToPureRenote is returned when the draft replies to a pure
	// renote.
	ErrCannotReplyToPureRenote = errors.New("draft: cannot reply to a pure renote")
	// ErrCannotReplyToInvisibleNote is returned when the draft replies to a
	// note the caller may not see.
	ErrCannotReplyToInvisibleNote = errors.New("draft: cannot reply to an invisible note")
	// ErrCannotReplyToSpecifiedNote is returned when the draft replies to a
	// note of some accounts with a wider visibility.
	ErrCannotReplyToSpecifiedNote = errors.New("draft: cannot reply to a specified note with extended visibility")
)

// Optional holds a value that the caller may name and that may be nothing.
//
// The upstream backend writes a field of a draft only when the caller names
// it, and a field that is named may be nothing at all. The two cases are told
// apart by the flag of the value.
type Optional[T any] struct {
	// Given tells that the caller named the value.
	Given bool
	// Value is the value itself.
	//
	// A value that is a pointer holds nothing when the pointer is nil.
	Value T
}

// Some returns an Optional that holds the given value.
func Some[T any](value T) Optional[T] {
	return Optional[T]{Given: true, Value: value}
}

// Present reports whether the caller named a value that is not nothing.
func (o Optional[T]) Present() bool {
	return o.Given && !o.IsNil()
}

// IsNil reports whether the value is nothing.
//
// A value that is not a pointer is never nothing.
func (o Optional[T]) IsNil() bool {
	switch value := any(o.Value).(type) {
	case *string:
		return value == nil
	case *time.Time:
		return value == nil
	case *int64:
		return value == nil
	case *bool:
		return value == nil
	default:
		return false
	}
}

// Service reads and writes the drafts of the notes of the accounts.
type Service struct {
	pool     *db.Pool
	queries  *sqlc.Queries
	cfg      *config.Config
	users    *user.Service
	notes    *note.Service
	channels *channel.Service
	drive    *drive.Service

	// notifications writes the notifications of the drafts.
	notifications *notification.Service

	// queue holds the jobs of the scheduled notes.
	queue queue.Backend
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithNotifications makes drafts notify through the given service.
func WithNotifications(service *notification.Service) ServiceOption {
	return func(s *Service) {
		if service != nil {
			s.notifications = service
		}
	}
}

// WithQueue makes the drafts put their jobs into the given queue.
//
// A nil queue is ignored, and a draft that names no moment is published
// never.
func WithQueue(backend queue.Backend) ServiceOption {
	return func(s *Service) {
		if backend != nil {
			s.queue = backend
		}
	}
}

// WithStorageRegistry makes drafts use the instance storage plugins.
func WithStorageRegistry(registry *drive.StorageRegistry) ServiceOption {
	return func(s *Service) {
		if registry != nil {
			s.drive = drive.NewServiceWithStorageRegistry(s.pool, s.queries, s.cfg, s.users, registry)
			s.channels = channel.NewService(s.pool, s.queries, s.cfg, s.notes, registry)
		}
	}
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, notes *note.Service, opts ...ServiceOption) *Service {
	users := user.NewService(pool, queries, cfg)
	s := &Service{
		pool:     pool,
		queries:  queries,
		cfg:      cfg,
		users:    users,
		notes:    notes,
		channels: channel.NewService(pool, queries, cfg, notes),
		drive:    drive.NewService(pool, queries, cfg, users),
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.notifications == nil {
		s.notifications = notification.NewService(pool, queries, cfg)
	}
	return s
}

// Options holds the values of a draft.
//
// A field of the options that the caller did not name is left as it is, which
// is what the upstream implementation does for the change of a draft.
type Options struct {
	// ReplyID is the note the draft replies to.
	ReplyID Optional[*string]
	// RenoteID is the note the draft renotes.
	RenoteID Optional[*string]
	// Text is the body of the draft.
	Text Optional[*string]
	// CW is the content warning of the draft.
	CW Optional[*string]
	// LocalOnly keeps the note of the draft on this instance.
	LocalOnly Optional[bool]
	// ReactionAcceptance limits the reactions the note of the draft accepts.
	ReactionAcceptance Optional[*string]
	// Visibility tells who may see the note of the draft.
	Visibility Optional[string]
	// VisibleUserIDs are the accounts that may see the note of the draft when
	// it is only visible to some of them.
	VisibleUserIDs Optional[[]string]
	// Hashtag is the hashtag of the note of the draft.
	Hashtag Optional[*string]
	// ChannelID is the channel the note of the draft belongs to.
	ChannelID Optional[*string]
	// FileIDs are the files of the drive that the note of the draft shows.
	FileIDs Optional[[]string]
	// HasPoll reports whether the note of the draft holds a poll.
	HasPoll Optional[bool]
	// PollChoices are the answers of the poll of the draft.
	PollChoices Optional[[]string]
	// PollMultiple reports whether the poll of the draft takes more than one
	// answer.
	PollMultiple Optional[bool]
	// PollExpiresAt is the moment the poll of the draft ends at.
	PollExpiresAt Optional[*time.Time]
	// PollExpiredAfter is the number of milliseconds the poll of the draft
	// runs.
	PollExpiredAfter Optional[*int64]
	// ScheduledAt is the moment the note of the draft is sent at.
	ScheduledAt Optional[*time.Time]
	// IsActuallyScheduled reports whether the note of the draft is sent at the
	// moment it names.
	IsActuallyScheduled Optional[bool]
}

// Create records a new draft.
//
// The rules are the ones of the upstream notes/drafts/create endpoint: the
// account may not hold more drafts than its role allows, and the draft has to
// be valid.
func (s *Service) Create(ctx context.Context, me *sqlc.User, opts Options) (*sqlc.NoteDraft, error) {
	policies, err := s.users.Policies(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	count, err := s.Count(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if float64(count) >= policyNumber(policies, "noteDraftLimit") {
		return nil, ErrTooManyDrafts
	}

	if opts.IsActuallyScheduled.Given && opts.IsActuallyScheduled.Value {
		scheduled, err := s.CountScheduled(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if float64(scheduled) >= policyNumber(policies, "scheduledNoteLimit") {
			return nil, ErrTooManyScheduledNotes
		}
	}

	if err := s.Validate(ctx, me, opts); err != nil {
		return nil, err
	}

	now := time.Now()
	draft := &sqlc.NoteDraft{
		ID:                  mid.AID(now),
		UserID:              me.ID,
		Visibility:          "public",
		LocalOnly:           false,
		HasPoll:             false,
		PollMultiple:        false,
		FileIDs:             []string{},
		VisibleUserIDs:      []string{},
		PollChoices:         []string{},
		IsActuallyScheduled: false,
	}

	applyOptions(draft, opts)

	if err := s.queries.NoteDraftCreate(ctx, sqlc.NoteDraftCreateParams{
		ID:                  draft.ID,
		ReplyID:             draft.ReplyID,
		RenoteID:            draft.RenoteID,
		Text:                draft.Text,
		CW:                  draft.CW,
		UserID:              draft.UserID,
		LocalOnly:           draft.LocalOnly,
		ReactionAcceptance:  draft.ReactionAcceptance,
		Visibility:          sqlc.NoteDraftVisibilityEnum(draft.Visibility),
		FileIDs:             draft.FileIDs,
		VisibleUserIDs:      draft.VisibleUserIDs,
		Hashtag:             draft.Hashtag,
		ChannelID:           draft.ChannelID,
		HasPoll:             draft.HasPoll,
		PollChoices:         draft.PollChoices,
		PollMultiple:        draft.PollMultiple,
		PollExpiresAt:       draft.PollExpiresAt,
		PollExpiredAfter:    draft.PollExpiredAfter,
		ScheduledAt:         draft.ScheduledAt,
		IsActuallyScheduled: draft.IsActuallyScheduled,
	}); err != nil {
		return nil, fmt.Errorf("draft: write the draft: %w", err)
	}

	// The upstream backend puts the publication of a scheduled note into the
	// queue of the scheduled notes, and it delays it until the moment that
	// the note was scheduled for.
	if err := s.schedule(ctx, draft); err != nil {
		return nil, err
	}

	return draft, nil
}

// schedule puts the publication of a scheduled note into the queue of the
// scheduled notes.
//
// The rules are the ones of the upstream NoteDraftService.schedule: the note
// is scheduled only when it is actually scheduled and when the moment of it
// is in the future.
func (s *Service) schedule(ctx context.Context, draft *sqlc.NoteDraft) error {
	if !draft.IsActuallyScheduled || !sqlc.HasMoment(draft.ScheduledAt) {
		return nil
	}
	if !sqlc.Moment(draft.ScheduledAt).After(time.Now()) {
		return nil
	}

	if s.currentQueue() == nil {
		// The instance runs no queue of the jobs, so the worker of the
		// scheduled drafts of the standalone mode reads the draft out of the
		// database at the moment it names.
		return nil
	}

	return schedulqueue.Enqueue(ctx, s.currentQueue(), draft.ID, sqlc.Moment(draft.ScheduledAt))
}

// clearSchedule takes the publication of a scheduled note out of the queue of
// the scheduled notes.
//
// The rules are the ones of the upstream NoteDraftService.clearSchedule: the
// publication that waits for the draft is taken away, so that a draft that
// was changed or that was deleted waits for no publication.
func (s *Service) clearSchedule(ctx context.Context, draftID string) error {
	return schedulqueue.Clear(ctx, s.currentQueue(), draftID)
}

// Update changes a draft.
//
// The rules are the ones of the upstream notes/drafts/update endpoint: only
// the drafts of the caller are changed.
func (s *Service) Update(ctx context.Context, me *sqlc.User, draftID string, opts Options) (*sqlc.NoteDraft, error) {
	draft, err := s.Get(ctx, me, draftID)
	if err != nil {
		return nil, err
	}
	if draft == nil {
		return nil, ErrNoSuchDraft
	}

	policies, err := s.users.Policies(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	if !draft.IsActuallyScheduled && opts.IsActuallyScheduled.Given && opts.IsActuallyScheduled.Value {
		scheduled, err := s.CountScheduled(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if float64(scheduled) >= policyNumber(policies, "scheduledNoteLimit") {
			return nil, ErrTooManyScheduledNotes
		}
	}

	if err := s.Validate(ctx, me, opts); err != nil {
		return nil, err
	}

	// The flag of a field tells that the caller named it, and the value
	// holds what the caller named: a field that is named as nothing is
	// written as nothing, so a caller that clears a field of the draft gets
	// a field that is empty. A field the caller does not name at all is
	// left as the row holds it.
	params := sqlc.NoteDraftUpdateParams{ID: draft.ID}

	if opts.ReplyID.Given {
		params.GivenReplyID = true
		params.ReplyID = opts.ReplyID.Value
	}
	if opts.RenoteID.Given {
		params.GivenRenoteID = true
		params.RenoteID = opts.RenoteID.Value
	}
	if opts.Text.Given {
		params.GivenText = true
		params.Text = opts.Text.Value
	}
	if opts.CW.Given {
		params.GivenCW = true
		params.CW = opts.CW.Value
	}
	if opts.LocalOnly.Given {
		params.GivenLocalOnly = true
		params.LocalOnly = &opts.LocalOnly.Value
	}
	if opts.ReactionAcceptance.Given {
		params.GivenReactionAcceptance = true
		params.ReactionAcceptance = opts.ReactionAcceptance.Value
	}
	if opts.Visibility.Given {
		params.GivenVisibility = true
		visibility := sqlc.NoteDraftVisibilityEnum(opts.Visibility.Value)
		params.Visibility = &visibility
	}
	if opts.VisibleUserIDs.Given {
		params.GivenVisibleUserIDs = true
		params.VisibleUserIDs = opts.VisibleUserIDs.Value
	}
	if opts.Hashtag.Given {
		params.GivenHashtag = true
		params.Hashtag = opts.Hashtag.Value
	}
	if opts.ChannelID.Given {
		params.GivenChannelID = true
		params.ChannelID = opts.ChannelID.Value
	}
	if opts.FileIDs.Given {
		params.GivenFileIDs = true
		params.FileIDs = opts.FileIDs.Value
	}
	if opts.HasPoll.Given {
		params.GivenHasPoll = true
		params.HasPoll = &opts.HasPoll.Value
	}
	if opts.PollChoices.Given {
		params.GivenPollChoices = true
		params.PollChoices = opts.PollChoices.Value
	}
	if opts.PollMultiple.Given {
		params.GivenPollMultiple = true
		params.PollMultiple = &opts.PollMultiple.Value
	}
	if opts.PollExpiresAt.Given {
		params.GivenPollExpiresAt = true
		if opts.PollExpiresAt.Value != nil {
			params.PollExpiresAt = pgtype.Timestamptz{
				Time:  *opts.PollExpiresAt.Value,
				Valid: true,
			}
		}
	}
	if opts.PollExpiredAfter.Given {
		params.GivenPollExpiredAfter = true
		params.PollExpiredAfter = opts.PollExpiredAfter.Value
	}
	if opts.ScheduledAt.Given {
		params.GivenScheduledAt = true
		if opts.ScheduledAt.Value != nil {
			params.ScheduledAt = pgtype.Timestamptz{
				Time:  *opts.ScheduledAt.Value,
				Valid: true,
			}
		}
	}
	if opts.IsActuallyScheduled.Given {
		params.GivenIsActuallyScheduled = true
		params.IsActuallyScheduled = &opts.IsActuallyScheduled.Value
	}

	if err := s.queries.NoteDraftUpdate(ctx, params); err != nil {
		return nil, fmt.Errorf("draft: change the draft: %w", err)
	}

	updated, err := s.Get(ctx, me, draftID)
	if err != nil {
		return nil, err
	}

	// The rules are the ones of the upstream NoteDraftService.update: the
	// publication that waits for the draft is taken away and a new one is
	// put into the queue, so that a draft that was changed is published at
	// the moment it names now.
	if err := s.clearSchedule(ctx, draftID); err != nil {
		return nil, err
	}
	if err := s.schedule(ctx, updated); err != nil {
		return nil, err
	}

	return updated, nil
}

// Delete takes a draft away.
//
// The rules are the ones of the upstream notes/drafts/delete endpoint: only
// the drafts of the caller are taken away.
func (s *Service) Delete(ctx context.Context, me *sqlc.User, draftID string) error {
	draft, err := s.Get(ctx, me, draftID)
	if err != nil {
		return err
	}
	if draft == nil {
		return ErrNoSuchDraft
	}

	if err := s.queries.NoteDraftDelete(ctx, draft.ID); err != nil {
		return fmt.Errorf("draft: take the draft away: %w", err)
	}

	// The rules are the ones of the upstream NoteDraftService.delete: the
	// publication that waits for the draft is taken away with it.
	if err := s.clearSchedule(ctx, draft.ID); err != nil {
		return err
	}

	return nil
}

// Get returns the draft of an account with the given identifier.
//
// It returns nil when the account holds no such draft.
func (s *Service) Get(ctx context.Context, me *sqlc.User, draftID string) (*sqlc.NoteDraft, error) {
	row, err := s.queries.NoteDraftOfID(ctx, sqlc.NoteDraftOfIDParams{
		ID:     draftID,
		UserID: me.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("draft: look up the draft: %w", err)
	}
	return draftOf(&row), nil
}

// Count returns the number of the drafts of an account.
func (s *Service) Count(ctx context.Context, userID string) (int, error) {
	count, err := s.queries.NoteDraftCount(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("draft: count the drafts: %w", err)
	}
	return int(count), nil
}

// CountScheduled returns the number of the drafts of an account that are
// really scheduled.
func (s *Service) CountScheduled(ctx context.Context, userID string) (int, error) {
	count, err := s.queries.NoteDraftCountScheduled(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("draft: count the scheduled drafts: %w", err)
	}
	return int(count), nil
}

// ListOptions describes a request for a list of drafts.
type ListOptions struct {
	// Scheduled keeps only the drafts that are really scheduled, or only the
	// ones that are not.
	Scheduled *bool
	// SinceID is the identifier of the newest draft of the list.
	SinceID *string
	// UntilID is the identifier of the oldest draft of the list.
	UntilID *string
	// SinceDate is the moment of the newest draft of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest draft of the list.
	UntilDate *time.Time
	// Limit is the number of drafts the list holds.
	Limit int
}

// List returns the drafts of an account.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, userID string, opts ListOptions) ([]sqlc.NoteDraft, error) {
	// A moment is read as the identifier of that moment, the way the
	// upstream backend reads the moments of the pagination.
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.NoteDraftListParams{
		UserID:    userID,
		Scheduled: opts.Scheduled,
		SinceID:   bounds.SinceID,
		UntilID:   bounds.UntilID,
		Limit:     int32(opts.Limit),
	}

	// The list is ordered by the identifier of the draft, from the newest
	// to the oldest, or the other way round when the caller asks for the
	// drafts since a moment or an identifier.
	if bounds.Ascending {
		return s.queries.NoteDraftListAsc(ctx, sqlc.NoteDraftListAscParams(params))
	}
	return s.queries.NoteDraftList(ctx, params)
}

// Validate checks that a draft is valid.
//
// The rules are the ones of the upstream NoteDraftService.validate: the files
// of the draft must belong to the account, the note it replies to or renotes
// must be visible to the account, and the channel it names must be there.
func (s *Service) Validate(ctx context.Context, me *sqlc.User, opts Options) error {
	if opts.IsActuallyScheduled.Given && opts.IsActuallyScheduled.Value {
		if !opts.ScheduledAt.Present() {
			return ErrScheduledAtRequired
		}
		if opts.ScheduledAt.Value.Before(time.Now()) {
			return ErrScheduledAtMustBeInFuture
		}
	}

	if opts.PollExpiresAt.Present() && opts.PollExpiresAt.Value.Before(time.Now()) {
		return ErrExpiredPoll
	}

	if opts.FileIDs.Present() && len(opts.FileIDs.Value) > 0 {
		files, err := s.filesOf(ctx, me.ID, opts.FileIDs.Value)
		if err != nil {
			return err
		}
		if len(files) != len(opts.FileIDs.Value) {
			return ErrNoSuchFile
		}
	}

	if opts.RenoteID.Present() {
		renote, err := s.notes.FindByID(ctx, *opts.RenoteID.Value)
		if err != nil {
			return err
		}
		if renote == nil {
			return ErrNoSuchRenote
		}
		if isPureRenote(renote) {
			return ErrCannotRenote
		}

		if renote.UserID != me.ID {
			blocked, err := s.notes.Blocked(ctx, renote.UserID, me.ID)
			if err != nil {
				return err
			}
			if blocked {
				return ErrYouHaveBeenBlocked
			}
		}

		if renote.Visibility == "followers" && renote.UserID != me.ID {
			return ErrCannotRenoteDueToVisibility
		}
		if renote.Visibility == "specified" {
			return ErrCannotRenoteDueToVisibility
		}

		// The channel of the draft is the one the caller names, and a caller
		// that names none of them renotes out of the channel.
		var draftChannelID *string
		if opts.ChannelID.Given {
			draftChannelID = opts.ChannelID.Value
		}

		if renote.ChannelID != nil && !sameID(renote.ChannelID, draftChannelID) {
			renoteChannel, err := s.channels.FindByID(ctx, *renote.ChannelID)
			if err != nil {
				return err
			}
			if renoteChannel == nil {
				return ErrNoSuchChannel
			}
			if !renoteChannel.AllowRenoteToExternal {
				return ErrCannotRenoteToExternal
			}
		}
	}

	if opts.ReplyID.Present() {
		reply, err := s.notes.FindByID(ctx, *opts.ReplyID.Value)
		if err != nil {
			return err
		}
		if reply == nil {
			return ErrNoSuchReply
		}
		if isPureRenote(reply) {
			return ErrCannotReplyToPureRenote
		}

		visible, err := s.notes.VisibleForMe(ctx, reply, me.ID)
		if err != nil {
			return err
		}
		if !visible {
			return ErrCannotReplyToInvisibleNote
		}

		if reply.Visibility == "specified" {
			visibility := "public"
			if opts.Visibility.Given {
				visibility = opts.Visibility.Value
			}
			if visibility != "specified" {
				return ErrCannotReplyToSpecifiedNote
			}
		}

		if reply.UserID != me.ID {
			blocked, err := s.notes.Blocked(ctx, reply.UserID, me.ID)
			if err != nil {
				return err
			}
			if blocked {
				return ErrYouHaveBeenBlocked
			}
		}
	}

	if opts.ChannelID.Present() {
		target, err := s.channels.FindByID(ctx, *opts.ChannelID.Value)
		if err != nil {
			return err
		}
		if target == nil || target.IsArchived {
			return ErrNoSuchChannel
		}
	}

	return nil
}

// PackDraft renders the draft with the given identifier.
func (s *Service) PackDraft(ctx context.Context, draftID string, me *sqlc.User) (map[string]any, error) {
	row, err := s.queries.NoteDraftOfIDAny(ctx, draftID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("draft: read the draft: %w", err)
	}
	return s.Pack(ctx, &row, me)
}

// Pack renders a draft in the packed form that the API returns.
//
// The rules are the ones of the upstream NoteDraftEntityService.pack.
func (s *Service) Pack(ctx context.Context, d *sqlc.NoteDraft, me *sqlc.User) (map[string]any, error) {
	createdAt, err := mid.ParseAID(d.ID)
	if err != nil {
		return nil, fmt.Errorf("draft: read the creation time: %w", err)
	}

	owner, err := s.users.FindByID(ctx, d.UserID)
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, fmt.Errorf("draft: the account %s of the draft is missing", d.UserID)
	}

	packedUser, err := s.users.Pack(ctx, owner, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	files, err := s.drive.FindByIDs(ctx, d.FileIDs)
	if err != nil {
		return nil, err
	}
	packedFiles, err := drive.PackMany(files, drive.PackOptions{VideoThumbnailGenerator: s.cfg.VideoThumbnailGenerator})
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		"id":                  d.ID,
		"createdAt":           createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"scheduledAt":         nullableMillis(d.ScheduledAt),
		"isActuallyScheduled": d.IsActuallyScheduled,
		"userId":              d.UserID,
		"user":                packedUser,
		"text":                nullableString(d.Text),
		"cw":                  nullableString(d.CW),
		"visibility":          d.Visibility,
		"localOnly":           d.LocalOnly,
		"reactionAcceptance":  nullableString(d.ReactionAcceptance),
		"visibleUserIds":      d.VisibleUserIDs,
		"hashtag":             nullableString(d.Hashtag),
		"fileIds":             d.FileIDs,
		"files":               packedFiles,
		"replyId":             nullableString(d.ReplyID),
		"renoteId":            nullableString(d.RenoteID),
		"channelId":           nullableString(d.ChannelID),
		"poll":                nil,
	}

	if d.ChannelID != nil {
		target, err := s.channels.FindByID(ctx, *d.ChannelID)
		if err != nil {
			return nil, err
		}
		if target != nil {
			out["channel"] = map[string]any{
				"id":                    target.ID,
				"name":                  target.Name,
				"color":                 target.Color,
				"isSensitive":           target.IsSensitive,
				"allowRenoteToExternal": target.AllowRenoteToExternal,
				"userId":                target.UserID,
			}
		}
	}

	if d.HasPoll {
		out["poll"] = map[string]any{
			"choices":      d.PollChoices,
			"multiple":     d.PollMultiple,
			"expiresAt":    nullableISOString(d.PollExpiresAt),
			"expiredAfter": nullableInt64(d.PollExpiredAfter),
		}
	}

	if d.ReplyID != nil {
		reply, err := s.notes.FindByID(ctx, *d.ReplyID)
		if err != nil {
			return nil, err
		}
		if reply != nil {
			packed, err := s.notes.Pack(ctx, reply, me, note.PackOptions{})
			if err != nil {
				return nil, err
			}
			out["reply"] = packed
		}
	}

	if d.RenoteID != nil {
		renote, err := s.notes.FindByID(ctx, *d.RenoteID)
		if err != nil {
			return nil, err
		}
		if renote != nil {
			packed, err := s.notes.Pack(ctx, renote, me, note.PackOptions{})
			if err != nil {
				return nil, err
			}
			out["renote"] = packed
		}
	}

	return out, nil
}

// filesOf returns the files of an account with the given identifiers.
//
// The result keeps the order of the identifiers.
func (s *Service) filesOf(ctx context.Context, userID string, ids []string) ([]*sqlc.DriveFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.queries.DriveFileOfOwnerOrdered(ctx, sqlc.DriveFileOfOwnerOrderedParams{
		UserID: &userID,
		IDs:    ids,
	})
	if err != nil {
		return nil, fmt.Errorf("draft: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// applyOptions writes the values of the options into a draft.
func applyOptions(draft *sqlc.NoteDraft, opts Options) {
	if opts.ReplyID.Given {
		draft.ReplyID = opts.ReplyID.Value
	}
	if opts.RenoteID.Given {
		draft.RenoteID = opts.RenoteID.Value
	}
	if opts.Text.Given {
		draft.Text = opts.Text.Value
	}
	if opts.CW.Given {
		draft.CW = opts.CW.Value
	}
	if opts.LocalOnly.Given {
		draft.LocalOnly = opts.LocalOnly.Value
	}
	if opts.ReactionAcceptance.Given {
		draft.ReactionAcceptance = opts.ReactionAcceptance.Value
	}
	if opts.Visibility.Given {
		draft.Visibility = sqlc.NoteDraftVisibilityEnum(opts.Visibility.Value)
	}
	if opts.VisibleUserIDs.Given {
		draft.VisibleUserIDs = opts.VisibleUserIDs.Value
	}
	if opts.Hashtag.Given {
		draft.Hashtag = opts.Hashtag.Value
	}
	if opts.ChannelID.Given {
		draft.ChannelID = opts.ChannelID.Value
	}
	if opts.FileIDs.Given {
		draft.FileIDs = opts.FileIDs.Value
	}
	if opts.HasPoll.Given {
		draft.HasPoll = opts.HasPoll.Value
	}
	if opts.PollChoices.Given {
		draft.PollChoices = opts.PollChoices.Value
	}
	if opts.PollMultiple.Given {
		draft.PollMultiple = opts.PollMultiple.Value
	}
	if opts.PollExpiresAt.Given {
		draft.PollExpiresAt = momentAt(opts.PollExpiresAt.Value)
	}
	if opts.PollExpiredAfter.Given {
		draft.PollExpiredAfter = opts.PollExpiredAfter.Value
	}
	if opts.ScheduledAt.Given {
		draft.ScheduledAt = momentAt(opts.ScheduledAt.Value)
	}
	if opts.IsActuallyScheduled.Given {
		draft.IsActuallyScheduled = opts.IsActuallyScheduled.Value
	}
}

// scanDraft reads a row of the note_draft table.
func draftOf(row *sqlc.NoteDraft) *sqlc.NoteDraft {
	return row
}

// isPureRenote reports whether the note holds nothing of its own.
//
// The rules are the ones of the upstream is-renote.
func isPureRenote(n *sqlc.Note) bool {
	return n.RenoteID != nil && !isQuote(n)
}

// isQuote reports whether the note holds content of its own.
func isQuote(n *sqlc.Note) bool {
	return n.Text != nil || n.ReplyID != nil || n.CW != nil || n.HasPoll || len(n.FileIDs) > 0
}

// sameID reports whether two identifiers name the same row.
func sameID(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// policyNumber reads a number out of the policies of an account.
func policyNumber(policies map[string]any, name string) float64 {
	switch value := policies[name].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	default:
		return 0
	}
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// nullableISOString renders a time that may be missing.
func nullableISOString(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return isoString(t.Time)
}

// nullableMillis renders the moment of a draft the way the upstream backend
// does.
func nullableMillis(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UnixMilli()
}

// momentOf returns the moment a column holds, and nothing when the column
// holds none.
//
// The rows of the tree hold their moments in the type of the driver, and the
// options of a draft hold them as the moments of the language, which are
// nothing when they are not there.
func momentOf(column pgtype.Timestamptz) *time.Time {
	if !column.Valid {
		return nil
	}
	moment := column.Time
	return &moment
}

// momentAt returns the moment a caller names, and nothing when the caller
// names none.
func momentAt(moment *time.Time) pgtype.Timestamptz {
	if moment == nil {
		return pgtype.Timestamptz{}
	}
	return sqlc.At(*moment)
}

// nullableString renders a string that may be missing.
func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// nullableInt64 renders a number that may be missing.
func nullableInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

// Publish publishes the note of a scheduled draft.
//
// The rules are the ones of the upstream PostScheduledNoteProcessorService:
// the draft is published when it is there and when it is scheduled for a
// moment, and the draft is taken away when the note is published.
//
// The upstream backend publishes the note with the service of the creation
// of the notes of it, and the port does the same.
func (s *Service) Publish(ctx context.Context, draftID string) error {
	row, err := s.queries.NoteDraftOfIDAny(ctx, draftID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// The draft is gone, so there is nothing to publish.
			return nil
		}
		return fmt.Errorf("draft: read the draft: %w", err)
	}
	draft := draftOf(&row)

	if !draft.IsActuallyScheduled || !sqlc.HasMoment(draft.ScheduledAt) {
		return nil
	}

	author, err := s.users.FindByID(ctx, draft.UserID)
	if err != nil {
		return err
	}
	if author == nil || author.IsDeleted {
		return nil
	}

	if author.IsSuspended || author.MovedToURI != nil {
		affected, err := s.queries.NoteDraftClearSchedule(ctx, sqlc.NoteDraftClearScheduleParams{
			ID:          draft.ID,
			ScheduledAt: draft.ScheduledAt,
		})
		if err != nil {
			return fmt.Errorf("draft: clear the schedule of the failed draft: %w", err)
		}
		if affected > 0 {
			if err := s.notifications.Create(ctx, draft.UserID, sqlc.Notification{
				Type:        "scheduledNotePostFailed",
				NoteDraftID: draft.ID,
			}); err != nil {
				return fmt.Errorf("draft: notify that the scheduled note failed: %w", err)
			}
		}
		return nil
	}

	opts := note.CreateOptions{
		CreatedAt:      time.Now(),
		Text:           draft.Text,
		CW:             draft.CW,
		Visibility:     string(draft.Visibility),
		VisibleUserIDs: draft.VisibleUserIDs,
		LocalOnly:      draft.LocalOnly,
		ReplyID:        draft.ReplyID,
		RenoteID:       draft.RenoteID,
		ChannelID:      draft.ChannelID,
		FileIDs:        draft.FileIDs,
	}
	if draft.ReactionAcceptance != nil {
		opts.ReactionAcceptance = draft.ReactionAcceptance
	}
	if draft.HasPoll {
		opts.Poll = &note.PollOptions{
			Choices:   draft.PollChoices,
			Multiple:  draft.PollMultiple,
			ExpiresAt: momentOf(draft.PollExpiresAt),
		}
	}

	if _, err := s.notes.Create(ctx, author, opts); err != nil {
		return fmt.Errorf("draft: publish the note of the draft: %w", err)
	}

	if err := s.queries.NoteDraftDelete(ctx, draft.ID); err != nil {
		return fmt.Errorf("draft: take the published draft away: %w", err)
	}

	return nil
}
