/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/stream"
)

// ErrNoteGone is returned when the row of the note is gone before the delete
// reaches it.
//
// The counters that a delete takes down belong to a note that is still there.
// A delete that found the row taken away by another request lowered the counts
// of a note that no longer holds the reply, and it lowered them again when the
// other request had already done so.
var ErrNoteGone = errors.New("note: the note was already deleted")

// Delete deletes a note.
//
// The rules are the ones of the upstream NoteDeleteService.delete: the counter
// of the replies of the note the note replies to goes down, and the watchers
// of the note hear that it is gone.
//
// The note is only deleted when it still belongs to its author, so that the
// row of a note that another request already deleted is not counted as one
// this request deleted.
func (s *Service) Delete(ctx context.Context, n *sqlc.Note, quiet bool) error {
	// The counters and the row of the note are one transaction: a delete that
	// does not reach the row leaves the counters of the notes it counts for
	// untouched, rather than lowering the count of a reply that is still
	// there.
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		return s.deleteInTransaction(ctx, s.queries.WithTx(tx), n, quiet)
	})
	if err != nil {
		return err
	}

	s.afterDelete(ctx, n, quiet)
	return nil
}

func (s *Service) deleteInTransaction(ctx context.Context, q *sqlc.Queries, n *sqlc.Note, quiet bool) error {
	if n.ReplyID != nil {
		if err := q.NoteRepliesCountDecrease(ctx, *n.ReplyID); err != nil {
			return fmt.Errorf("note: lower the reply count: %w", err)
		}
	}

	// The counter of the renotes of the note the note renotes goes down as
	// well: the renote leaves the table with the note, and nothing else
	// counts it, so the note that it renoted kept the count for good.
	if n.RenoteID != nil {
		if err := q.NoteRenoteCountDecrease(ctx, *n.RenoteID); err != nil {
			return fmt.Errorf("note: lower the renote count: %w", err)
		}
	}

	if n.ChannelID != nil {
		if err := q.ChannelNoteCountDecrement(ctx, *n.ChannelID); err != nil {
			return fmt.Errorf("note: lower the channel note count: %w", err)
		}
	}

	// A deleted reply that was the accepted answer leaves the question
	// open again rather than naming a note that is gone.
	if err := q.NoteClearAcceptedAnswer(ctx, n.ID); err != nil {
		return fmt.Errorf("note: clear the accepted answer: %w", err)
	}
	if err := notelottery.CancelForNoteDeletionInTx(ctx, q, n.ID, time.Now().UTC()); err != nil {
		return err
	}

	deleted, err := q.NoteDelete(ctx, sqlc.NoteDeleteParams{
		ID:     n.ID,
		UserID: n.UserID,
	})
	if err != nil {
		return fmt.Errorf("note: delete the note: %w", err)
	}
	if deleted == 0 {
		return ErrNoteGone
	}

	if !quiet {
		return s.recordDelivery(ctx, q, n, FederationDelete)
	}

	return nil
}

func (s *Service) afterDelete(ctx context.Context, n *sqlc.Note, quiet bool) {
	// Everything below runs after the commit and may not fail the call: the
	// note is gone, and a client that received an error would retry a delete
	// that has nothing left to delete.
	if !quiet {
		s.publishChange(n, "deleted", map[string]any{
			"deletedAt": isoString(time.Now()),
			// The stream of a tag cannot read the note back once it is gone,
			// so the tags travel with the event that takes it away.
			"tags": n.Tags,
		})

	}

	// The charts of the instance stop counting the note.
	if err := chart.NotesUpdated(ctx, s.pool, n, false); err != nil {
		logAfterWrite("count the note out of the charts of the instance", err)
	}

	// The instance the note came from holds the note in the count of its
	// notes, and the chart of it stops counting the note, the way the
	// upstream backend lowers the count of the instance beside the chart of
	// it when the note of another instance is taken away.
	//
	// Source: packages/backend/src/core/NoteDeleteService.ts:104
	if n.UserHost != nil {
		if settings, err := meta.Load(ctx, s.pool); err == nil && settings != nil && settings.EnableStatsForFederatedInstances {
			if err := s.queries.InstanceAdjustNotes(ctx, sqlc.InstanceAdjustNotesParams{
				Host:  *n.UserHost,
				Delta: -1,
			}); err != nil {
				logAfterWrite("lower the count of the notes of the instance", err)
			}
		}
		if err := chart.InstanceNote(ctx, s.pool, n, false); err != nil {
			logAfterWrite("count the note out of the chart of the instance", err)
		}
	}

	// The note leaves the index of the search, so that a deleted note is
	// not named by a search of the text it held.
	search.UnindexNote(s.cfg, n)

}

// Unrenote takes the renotes of the caller back from a note.
//
// The rules are the ones of the upstream notes/unrenote endpoint.
func (s *Service) Unrenote(ctx context.Context, n *sqlc.Note, me *sqlc.User) error {
	renotes, err := s.queries.NoteRenotesOfUser(ctx, sqlc.NoteRenotesOfUserParams{
		UserID:   me.ID,
		RenoteID: n.ID,
	})
	if err != nil {
		return fmt.Errorf("note: read the renotes: %w", err)
	}

	for i := range renotes {
		if err := s.Delete(ctx, &renotes[i], false); err != nil {
			return err
		}
	}

	return nil
}

// publishChange announces a change of a note.
//
// The upstream backend publishes the change on the channel of the note, which
// the connections that watch the note listen to.
func (s *Service) publishChange(n *sqlc.Note, kind string, body map[string]any) {
	stream.Default.Publish(stream.Event{
		Type: "noteStream",
		Body: stream.NoteStreamEvent{
			ID:             n.ID,
			UserID:         n.UserID,
			Visibility:     string(n.Visibility),
			VisibleUserIDs: n.VisibleUserIDs,
			Type:           kind,
			Body:           body,
		},
	})
}
