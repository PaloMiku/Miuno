/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"context"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/reactionbuffering"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Partial returns the part of the notes that the caller may see.
//
// The part of a note holds the identifier of the note, the reactions of the
// note and the custom emojis of the reactions.
//
// The rules are the ones of the upstream NoteEntityService.fetchDiffs.
func (s *Service) Partial(ctx context.Context, noteIDs []string, me *sqlc.User) ([]map[string]any, error) {
	out := []map[string]any{}
	if len(noteIDs) == 0 {
		return out, nil
	}

	// The settings of the instance decide which notes a visitor reads.
	var visitorVisibility string
	if me == nil {
		instance, err := meta.Load(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		visitorVisibility = instance.UGCVisibilityForVisitor
	}

	notes, err := s.queries.NoteOfIDs(ctx, noteIDs)
	if err != nil {
		return nil, fmt.Errorf("note: read the notes: %w", err)
	}

	found := make(map[string]*sqlc.Note, len(notes))
	for i := range notes {
		found[notes[i].ID] = &notes[i]
	}

	snapshots, err := reactionbuffering.Load(ctx, s.queries, noteIDs)
	if err != nil {
		return nil, fmt.Errorf("note: read the reaction snapshots: %w", err)
	}

	polls, err := s.partialPolls(ctx, noteIDs, me)
	if err != nil {
		return nil, err
	}

	meID := ""
	muted := emoji.MuteSet{}
	if me != nil {
		meID = me.ID
		muted, err = s.users.HardMutedEmojis(ctx, me.ID)
		if err != nil {
			return nil, err
		}
	}

	// The followings of the caller are read once for the batch rather than
	// once for every note that only the followings may show.
	var followees map[string]bool
	follows := func(userID string) (bool, error) {
		if followees == nil {
			ids, err := s.queries.TimelineFollowees(ctx, meID)
			if err != nil {
				return false, fmt.Errorf("note: read the followings: %w", err)
			}
			followees = make(map[string]bool, len(ids))
			for _, id := range ids {
				followees[id] = true
			}
		}
		return followees[userID], nil
	}

	type partialNote struct {
		note      *sqlc.Note
		reactions map[string]int
		// emojiGroup is the group of the reaction emojis of the note in the
		// batch of the emojis, or -1 when the note names none.
		emojiGroup int
	}

	// The upstream backend leaves the order of the notes to the database. The
	// port keeps the order of the identifiers the caller asked for, so that the
	// answer of the endpoint does not change from one call to the next.
	pending := make([]partialNote, 0, len(noteIDs))
	groups := make([]emoji.EmojiNames, 0, len(noteIDs))
	for _, id := range noteIDs {
		n, ok := found[id]
		if !ok {
			continue
		}
		if me == nil && !notequery.VisitorMayRead(visitorVisibility, n) {
			continue
		}

		visible, err := notequery.VisibleForMeWithFollowings(n, meID, follows)
		if err != nil {
			return nil, err
		}
		if !visible {
			continue
		}

		var reactions map[string]int
		if snapshot, ok := snapshots[n.ID]; ok {
			reactions = snapshot.Reactions
		} else {
			reactions, err = decodeReactions(n.Reactions)
			if err != nil {
				return nil, err
			}
		}
		reactions = convertReactions(reactions)
		reactions = filterHardMuted(reactions, muted)

		// The custom emojis of the reactions of the note are the ones of
		// another instance: the emoji of the instance itself is known to the
		// client already.
		group := -1
		if names := reactionEmojiNames(reactions); len(names) > 0 {
			group = len(groups)
			groups = append(groups, emoji.EmojiNames{Names: names})
		}
		pending = append(pending, partialNote{note: n, reactions: reactions, emojiGroup: group})
	}

	// The reaction emojis of the batch are read in one query.
	readEmojis, err := emoji.NewService(s.pool, s.queries).PopulateEmojisMany(ctx, groups)
	if err != nil {
		return nil, err
	}

	for _, p := range pending {
		reactionEmojis := map[string]string{}
		if p.emojiGroup >= 0 {
			reactionEmojis = readEmojis[p.emojiGroup]
		}

		packed := map[string]any{
			"id":             p.note.ID,
			"reactions":      p.reactions,
			"reactionEmojis": reactionEmojis,
		}
		if poll, ok := polls[p.note.ID]; ok {
			packed["poll"] = poll
		}

		out = append(out, packed)
	}

	return out, nil
}

// partialPolls renders the polls of a list of notes.
//
// A note that holds no poll is left out of the answer. The votes of the caller
// are read in one statement, so that a call keeps to a few queries however
// many of the notes hold a poll.
func (s *Service) partialPolls(ctx context.Context, noteIDs []string, me *sqlc.User) (map[string]map[string]any, error) {
	polls, err := s.loadPolls(ctx, noteIDs)
	if err != nil {
		return nil, err
	}
	if len(polls) == 0 {
		return map[string]map[string]any{}, nil
	}

	voted := map[string][]int{}
	if me != nil {
		rows, err := s.queries.NotePollVotesOfUser(ctx, sqlc.NotePollVotesOfUserParams{
			UserID:  me.ID,
			NoteIDs: noteIDs,
		})
		if err != nil {
			return nil, fmt.Errorf("note: read the votes: %w", err)
		}

		for _, row := range rows {
			voted[row.NoteID] = append(voted[row.NoteID], int(row.Choice))
		}
	}

	out := make(map[string]map[string]any, len(polls))
	for id, poll := range polls {
		out[id] = packPollOf(poll, voted[id])
	}
	return out, nil
}

// loadPolls reads the polls of a list of notes.
func (s *Service) loadPolls(ctx context.Context, noteIDs []string) (map[string]*sqlc.Poll, error) {
	polls, err := s.queries.NotePollsOfNotes(ctx, noteIDs)
	if err != nil {
		return nil, fmt.Errorf("note: read the polls: %w", err)
	}

	out := make(map[string]*sqlc.Poll, len(polls))
	for i := range polls {
		out[polls[i].NoteID] = &polls[i]
	}
	return out, nil
}
