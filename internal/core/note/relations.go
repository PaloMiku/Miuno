/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// RelationOptions describes a request for a list of notes.
//
// The lists of the relations of a note share the pagination and the filters of
// the timelines, and a few of them take more settings.
type RelationOptions struct {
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
	// WithFiles keeps only the notes that hold files.
	WithFiles bool
	// WithRenotes keeps the notes that are pure renotes.
	WithRenotes bool
	// WithChannelNotes keeps the notes of the channels.
	WithChannelNotes bool
	// Visibility narrows the list to the notes of that visibility.
	Visibility string
	// Following keeps only the notes of the users the caller follows.
	Following bool
}

// Replies returns the replies of a note.
//
// The rules are the ones of the upstream notes/replies endpoint.
func (s *Service) Replies(ctx context.Context, noteID string, me *sqlc.User, opts RelationOptions) ([]*sqlc.Note, error) {
	flags, err := s.visibility(ctx, me)
	if err != nil {
		return nil, err
	}
	since, until, ascending := opts.bounds()

	rows, err := s.queries.NoteReplies(ctx, sqlc.NoteRepliesParams{
		NoteID:       noteID,
		MeID:         notequery.MeID(me),
		VisitorNone:  flags.none,
		VisitorLocal: flags.local,
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, err
	}
	return pointerNotes(rows), nil
}

// Renotes returns the renotes of a note.
//
// The rules are the ones of the upstream notes/renotes endpoint.
func (s *Service) Renotes(ctx context.Context, noteID string, me *sqlc.User, opts RelationOptions) ([]*sqlc.Note, error) {
	flags, err := s.visibility(ctx, me)
	if err != nil {
		return nil, err
	}
	since, until, ascending := opts.bounds()

	rows, err := s.queries.NoteRenotes(ctx, sqlc.NoteRenotesParams{
		NoteID:       noteID,
		MeID:         notequery.MeID(me),
		VisitorNone:  flags.none,
		VisitorLocal: flags.local,
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, err
	}
	return pointerNotes(rows), nil
}

// Children returns the replies and the quotes of a note.
//
// The rules are the ones of the upstream notes/children endpoint. A renote
// without content of its own is not a quote, so it is not part of the list.
func (s *Service) Children(ctx context.Context, noteID string, me *sqlc.User, opts RelationOptions) ([]*sqlc.Note, error) {
	flags, err := s.visibility(ctx, me)
	if err != nil {
		return nil, err
	}
	since, until, ascending := opts.bounds()

	rows, err := s.queries.NoteChildren(ctx, sqlc.NoteChildrenParams{
		NoteID:       noteID,
		MeID:         notequery.MeID(me),
		VisitorNone:  flags.none,
		VisitorLocal: flags.local,
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, err
	}
	return pointerNotes(rows), nil
}

// Quotes returns the notes that quote a note.
//
// A quote of the port is a renote with a text of its own, and the rules of
// the query are the ones of the upstream notes/children endpoint, narrowed
// to the renotes: a renote without a text of its own is a boost and not a
// quote, and the network counts the quotes and the boosts apart.
func (s *Service) Quotes(ctx context.Context, noteID string, me *sqlc.User, opts RelationOptions) ([]*sqlc.Note, error) {
	flags, err := s.visibility(ctx, me)
	if err != nil {
		return nil, err
	}
	since, until, _ := opts.bounds()

	rows, err := s.queries.NoteQuotes(ctx, sqlc.NoteQuotesParams{
		NoteID:       noteID,
		MeID:         notequery.MeID(me),
		VisitorNone:  flags.none,
		VisitorLocal: flags.local,
		SinceID:      since,
		UntilID:      until,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, err
	}
	return pointerNotes(rows), nil
}

// Mentions returns the notes that mention the caller.
//
// The rules are the ones of the upstream notes/mentions endpoint.
//
// The upstream endpoint asks for the notes from the oldest to the newest as
// soon as the caller names a moment or an identifier, because the list is
// read from the bottom up.
func (s *Service) Mentions(ctx context.Context, me *sqlc.User, opts RelationOptions) ([]*sqlc.Note, error) {
	if me == nil {
		return nil, nil
	}

	var visibility *sqlc.NoteVisibilityEnum
	if opts.Visibility != "" {
		value := sqlc.NoteVisibilityEnum(opts.Visibility)
		visibility = &value
	}

	since, until, _ := opts.bounds()
	ascending := opts.SinceID != nil || (opts.SinceDate != nil && !opts.SinceDate.IsZero())

	rows, err := s.queries.NoteMentions(ctx, sqlc.NoteMentionsParams{
		MeID:         &me.ID,
		Visibility:   visibility,
		Following:    opts.Following,
		VisitorNone:  false,
		VisitorLocal: false,
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, err
	}
	return pointerNotes(rows), nil
}

// DirectNotes returns the notes that were addressed to the caller alone.
//
// The rules are the ones of the upstream notes/mentions endpoint, narrowed to
// the notes of the visibility `specified`: those are the notes that name the
// accounts they are for, and the caller is one of them.
//
// The network of the Mastodon clients reads its conversations from this list:
// a direct note of the network is a note of the port that names the accounts
// it is for, and the conversation of two accounts of the network is the set
// of the notes the two of them addressed to each other.
func (s *Service) DirectNotes(ctx context.Context, me *sqlc.User, opts RelationOptions) ([]*sqlc.Note, error) {
	if me == nil {
		return nil, nil
	}

	rows, err := s.queries.NoteDirect(ctx, sqlc.NoteDirectParams{
		MeID:         &me.ID,
		VisitorNone:  false,
		VisitorLocal: false,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, err
	}
	return pointerNotes(rows), nil
}

// UserNotes returns the notes of a user.
//
// The rules are the ones of the upstream users/notes endpoint.
func (s *Service) UserNotes(ctx context.Context, userID string, me *sqlc.User, opts RelationOptions) ([]*sqlc.Note, error) {
	flags, err := s.visibility(ctx, me)
	if err != nil {
		return nil, err
	}
	mutedChannels, err := s.mutedChannels(ctx, me)
	if err != nil {
		return nil, err
	}
	since, until, ascending := opts.bounds()

	isSelf := me != nil && me.ID == userID

	params := sqlc.NoteUserNotesParams{
		UserID:           userID,
		WithChannelNotes: opts.WithChannelNotes,
		MutedChannels:    nonNil(mutedChannels),
		IsSelf:           isSelf,
		MeID:             notequery.MeID(me),
		VisitorNone:      flags.none,
		VisitorLocal:     flags.local,
		WithFiles:        opts.WithFiles,
		WithRenotes:      opts.WithRenotes,
		SinceID:          since,
		UntilID:          until,
		Ascending:        ascending,
		Limit:            notequery.Limit(opts.Limit),
	}
	rows, err := s.readCachedUserNotes(ctx, userID, params, func() ([]sqlc.Note, error) {
		return s.queries.NoteUserNotes(ctx, params)
	})
	if err != nil {
		return nil, err
	}
	return pointerNotes(rows), nil
}

// ConversationOptions describes a request for the conversation of a note.
type ConversationOptions struct {
	// Limit is the number of notes the list holds.
	Limit int
	// Offset is the number of notes of the chain that are left out.
	Offset int
}

// Conversation returns the notes the given note replies to, and the notes they
// reply to, and so on.
//
// The rules are the ones of the upstream notes/conversation endpoint: the chain
// is walked from the note that is replied to up to the root of the thread, and
// the notes that are left out by the offset are not part of the answer.
//
// The upstream endpoint does not look at the visibility of the notes of the
// chain. The port does not either, because the packing of the notes hides the
// ones the caller may not see.
func (s *Service) Conversation(ctx context.Context, n *sqlc.Note, opts ConversationOptions) ([]*sqlc.Note, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	conversation := []*sqlc.Note{}
	visited := 0

	var walk func(id string) error
	walk = func(id string) error {
		visited++

		parent, err := s.FindByID(ctx, id)
		if err != nil {
			return err
		}
		// A note that is not there ends the chain.
		if parent == nil {
			return nil
		}

		if visited > opts.Offset {
			conversation = append(conversation, parent)
		}

		// The upstream endpoint stops as soon as the list is full, so it
		// does not walk the rest of the chain.
		if len(conversation) == limit {
			return nil
		}

		if parent.ReplyID != nil {
			return walk(*parent.ReplyID)
		}
		return nil
	}

	if n == nil || n.ReplyID == nil {
		return conversation, nil
	}

	if err := walk(*n.ReplyID); err != nil {
		return nil, err
	}

	return conversation, nil
}

// visibilityFlags holds the settings of a visitor.
type visibilityFlags struct {
	none  bool
	local bool
}

// visibility reads the settings that tell which notes a visitor reads.
//
// A caller with an identifier reads the notes by its own rules, so the
// settings of the visitor are only read for a visitor.
func (s *Service) visibility(ctx context.Context, me *sqlc.User) (visibilityFlags, error) {
	if me != nil {
		return visibilityFlags{}, nil
	}

	none, local, err := notequery.VisitorFlags(ctx, s.pool)
	if err != nil {
		return visibilityFlags{}, err
	}
	return visibilityFlags{none: none, local: local}, nil
}

// mutedChannels returns the channels the caller muted.
func (s *Service) mutedChannels(ctx context.Context, me *sqlc.User) ([]string, error) {
	if me == nil {
		return nil, nil
	}

	out, err := s.queries.ChannelMutedIDs(ctx, sqlc.ChannelMutedIDsParams{
		UserID: me.ID,
		Now:    sqlc.Now(),
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// bounds returns the two ends of the list and the direction it walks in.
func (o RelationOptions) bounds() (since, until *string, ascending bool) {
	return notequery.Page(o.SinceID, o.UntilID, o.SinceDate, o.UntilDate)
}

// nonNil returns the list, or an empty list when it is nil.
//
// The array parameters of the queries are typed, and a list that holds
// nothing is an empty array rather than nothing.
func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// pointerNotes returns the notes as a list of pointers.
func pointerNotes(rows []sqlc.Note) []*sqlc.Note {
	out := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}
