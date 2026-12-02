/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package search searches the notes of the instance.
//
// The upstream backend supports three providers: the search with SQL, the
// search through the index of pgroonga and the search through a server of
// Meilisearch. The port supports the three of them, and the configuration
// names the one the instance uses (internal/config/fulltext.go holds the
// rules of the configuration).
//
// The rules of the providers are the ones of the upstream SearchService, so
// that a client of the upstream backend reacts the same way to this backend,
// with one difference that the provider of pgroonga is the whole of: the
// upstream backend hands the text of the query to the query language of
// Groonga, and the port keeps asking for the pattern of LIKE and reads the
// index of pgroonga with it. The index answers the same notes as the pattern
// does, where the query language of Groonga matches notes of its own (it cuts
// the query into words, and it holds the words OR and NOT). A search of
// Chinese notes is fast either way, and the port is the one that answers with
// the notes it answered with before the index was made.
package search

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mfm"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Service searches the notes of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// NotesOptions describes a search of the text of the notes.
type NotesOptions struct {
	// Query is the text that the notes hold.
	Query string
	// UserID limits the search to the notes of an account.
	UserID *string
	// ChannelID limits the search to the notes of a channel.
	//
	// The upstream backend ignores it when the search is limited to the
	// notes of an account.
	ChannelID *string
	// Host limits the search to the notes of an instance.
	//
	// The local instance is written as a dot.
	Host *string
	// RangeStartAt limits the search to the notes that were made after the
	// moment.
	RangeStartAt *time.Time
	// RangeEndAt limits the search to the notes that were made before the
	// moment.
	RangeEndAt *time.Time
	// SinceID is the identifier of the newest note of the search.
	SinceID *string
	// UntilID is the identifier of the oldest note of the search.
	UntilID *string
	// Limit is the number of notes the search returns.
	Limit int
}

// Notes returns the notes that hold the given text.
//
// The rules are the ones of the upstream searchNoteByLike.
//
// The pattern is the same one for both providers of SQL: the provider of
// pgroonga is an index over the note rather than another way of matching it,
// so the query of the two of them is the query of the upstream `sqlLike`
// (internal/core/search/index.go holds the index and the reason of it).
//
// The provider of Meilisearch answers with the notes that its server found,
// and the notes are read back from the database, so that the visibility rules
// of the database are the ones that decide who reads a note.
func (s *Service) Notes(ctx context.Context, me *sqlc.User, opts NotesOptions) ([]*sqlc.Note, error) {
	if s.cfg.SearchesWithMeilisearch() {
		return s.notesWithMeilisearch(ctx, me, opts)
	}

	none, local := false, false
	if me == nil {
		var err error
		none, local, err = notequery.VisitorFlags(ctx, s.pool)
		if err != nil {
			return nil, err
		}
	}

	// The instance the note was written on is the one the search asks for.
	// A dot is the instance of the caller, and the notes of it are the notes
	// whose author lives here.
	hostLocal := opts.Host != nil && *opts.Host == "."

	var rangeStart, rangeEnd *string
	if opts.RangeStartAt != nil {
		value := mid.AID(opts.RangeStartAt.Add(-time.Millisecond))
		rangeStart = &value
	}
	if opts.RangeEndAt != nil {
		value := mid.AID(opts.RangeEndAt.Add(time.Millisecond))
		rangeEnd = &value
	}

	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, nil, nil)

	rows, err := s.queries.SearchNotes(ctx, sqlc.SearchNotesParams{
		Pattern:      likePattern(opts.Query),
		UserID:       opts.UserID,
		ChannelID:    opts.ChannelID,
		Host:         opts.Host,
		HostLocal:    hostLocal,
		RangeStartID: rangeStart,
		RangeEndID:   rangeEnd,
		MeID:         notequery.MeID(me),
		VisitorNone:  none,
		VisitorLocal: local,
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("search: read the notes: %w", err)
	}
	return notePointers(rows), nil
}

// TagOptions describes a search of the tags of the notes.
type TagOptions struct {
	// Tags holds the groups of tags the notes hold.
	//
	// A note holds every tag of a group and at least one tag of the groups,
	// which is the way the upstream backend reads them.
	Tags [][]string
	// Reply limits the search to the notes that reply to another note.
	Reply *bool
	// Renote limits the search to the notes that renote another note.
	Renote *bool
	// WithFiles limits the search to the notes that hold files.
	WithFiles bool
	// Poll limits the search to the notes that hold a poll.
	Poll *bool
	// SinceID is the identifier of the newest note of the search.
	SinceID *string
	// UntilID is the identifier of the oldest note of the search.
	UntilID *string
	// Limit is the number of notes the search returns.
	Limit int
}

// NotesByTag returns the notes that hold the given tags.
//
// The rules are the ones of the upstream notes/search-by-tag endpoint.
func (s *Service) NotesByTag(ctx context.Context, me *sqlc.User, opts TagOptions) ([]*sqlc.Note, error) {
	groupTags := []string{}
	groupIDs := []int32{}
	groupCount := int32(0)

	for _, group := range opts.Tags {
		normalized := make([]string, 0, len(group))
		for _, tag := range group {
			normalized = append(normalized, mfm.NormalizeTag(tag))
		}
		if len(normalized) == 0 {
			continue
		}

		groupCount++
		for _, tag := range normalized {
			groupTags = append(groupTags, tag)
			groupIDs = append(groupIDs, groupCount)
		}
	}

	if len(opts.Tags) > 0 && groupCount == 0 {
		return nil, nil
	}

	none, local := false, false
	if me == nil {
		var err error
		none, local, err = notequery.VisitorFlags(ctx, s.pool)
		if err != nil {
			return nil, err
		}
	}

	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, nil, nil)

	rows, err := s.queries.SearchNotesByTag(ctx, sqlc.SearchNotesByTagParams{
		GroupTags:    groupTags,
		GroupCount:   groupCount,
		GroupIDs:     groupIDs,
		Reply:        opts.Reply,
		Renote:       opts.Renote,
		WithFiles:    opts.WithFiles,
		Poll:         opts.Poll,
		MeID:         notequery.MeID(me),
		VisitorNone:  none,
		VisitorLocal: local,
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("search: read the notes: %w", err)
	}
	return notePointers(rows), nil
}

// likePattern renders the pattern of a search of the text of the notes.
//
// The rules are the ones of the upstream sqlLikeEscape: the wildcards of the
// pattern are escaped, so that the query holds them as they are.
func likePattern(query string) string {
	escaped := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	).Replace(strings.ToLower(query))
	return "%" + escaped + "%"
}

// notePointers returns the notes as a list of pointers.
func notePointers(rows []sqlc.Note) []*sqlc.Note {
	out := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}
