/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// pairCacheMax is the number of the pairs of an account and a reaction that
// the cache of a note holds.
//
// It is the number of internal/core/reaction, written here rather than read
// from there, because the copy is a tool of its own and does not reach into
// the services of the instance. A cache that holds more pairs than this one is
// not wrong, it is larger than the instance ever makes it.
const pairCacheMax = 16

// rebuildReactions builds the cache of the reactions of every note from the
// rows of note_reaction.
//
// A Misskey source keeps both — the cache in `note.reactions` and the rows in
// `note_reaction` — so the copy takes the cache as it is. A Firefish source
// keeps the rows only, and the note arrives with the empty cache that the
// column defaults to. The rows are the whole truth of it: the port writes a
// row and raises the count of the cache in the same transaction
// (internal/core/reaction), so the cache of a note is a function of its rows
// and nothing else.
//
// The rebuild is idempotent — it writes the same values for the same rows —
// so a copy that is run twice, or a copy that is run after a run that stopped,
// ends in the same database.
func rebuildReactions(ctx context.Context, target *pgx.Conn, schema string, batchSize int) (int64, error) {
	if batchSize <= 0 {
		batchSize = 200
	}

	ids, err := notesWithReactions(ctx, target, schema, batchSize)
	if err != nil {
		return 0, err
	}

	// The counts of a note are written in one statement per batch, because a
	// statement for each note of a large instance would spend the run in the
	// round trips.
	total := int64(0)
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}

		tag, err := target.Exec(ctx, `
			WITH counted AS (
				SELECT "noteId", reaction, count(*) AS count
				FROM `+quote(schema)+`.note_reaction
				WHERE "noteId" = ANY($1)
				GROUP BY 1, 2
			), reactions AS (
				SELECT "noteId", jsonb_object_agg(reaction, count) AS value
				FROM counted
				GROUP BY 1
			), pairs AS (
				SELECT "noteId", array_agg(pair ORDER BY ord) AS value
				FROM (
					SELECT "noteId", "userId" || '/' || reaction AS pair,
					       row_number() OVER (PARTITION BY "noteId" ORDER BY id) AS ord
					FROM `+quote(schema)+`.note_reaction
					WHERE "noteId" = ANY($1)
				) numbered
				WHERE ord <= $2
				GROUP BY 1
			)
			UPDATE `+quote(schema)+`.note AS n
			SET reactions = reactions.value, "reactionAndUserPairCache" = pairs.value
			FROM reactions JOIN pairs ON pairs."noteId" = reactions."noteId"
			WHERE n.id = reactions."noteId"`,
			ids[start:end], pairCacheMax)
		if err != nil {
			return total, fmt.Errorf("portmigrate: write the reactions of the notes: %w", err)
		}
		total += tag.RowsAffected()
	}

	return total, nil
}

// rebuildPairCache fills the cache of the pairs of the account and the
// reaction, and leaves the counts of the note as the source wrote them.
//
// The port answers the reaction of a caller out of this cache while it is as
// long as the number of the reactions of the note, and asks note_reaction when
// it is shorter (internal/core/note/stream.go:populateMyReaction). A source
// that drops the column therefore answers the same and reads a row of
// note_reaction per note of the timeline, which the copy spares it: the rows
// are the pairs the cache is made of, and nothing else uses them.
//
// The counts are not touched, because the rows of a fork may have been pruned
// and the count of the note is what the clients of the source were shown.
func rebuildPairCache(ctx context.Context, target *pgx.Conn, schema string, batchSize int) (int64, error) {
	if batchSize <= 0 {
		batchSize = 200
	}

	ids, err := notesWithReactions(ctx, target, schema, batchSize)
	if err != nil {
		return 0, err
	}

	total := int64(0)
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}

		tag, err := target.Exec(ctx, `
			WITH pairs AS (
				SELECT "noteId", array_agg(pair ORDER BY ord) AS value
				FROM (
					SELECT "noteId", "userId" || '/' || reaction AS pair,
					       row_number() OVER (PARTITION BY "noteId" ORDER BY id) AS ord
					FROM `+quote(schema)+`.note_reaction
					WHERE "noteId" = ANY($1)
				) numbered
				WHERE ord <= $2
				GROUP BY 1
			)
			UPDATE `+quote(schema)+`.note AS n
			SET "reactionAndUserPairCache" = pairs.value
			FROM pairs
			WHERE n.id = pairs."noteId"`,
			ids[start:end], pairCacheMax)
		if err != nil {
			return total, fmt.Errorf("portmigrate: write the pairs of the notes: %w", err)
		}
		total += tag.RowsAffected()
	}

	return total, nil
}

// notesWithReactions answers with the notes of this instance that hold a row
// of note_reaction, in the order of their identifier.
func notesWithReactions(ctx context.Context, target *pgx.Conn, schema string, batchSize int) ([]string, error) {
	notes, err := target.Query(ctx, `
		SELECT DISTINCT "noteId" FROM `+quote(schema)+`.note_reaction ORDER BY "noteId"`)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the notes that hold a reaction: %w", err)
	}
	defer notes.Close()

	ids := make([]string, 0, batchSize)
	for notes.Next() {
		var id string
		if err := notes.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := notes.Err(); err != nil {
		return nil, fmt.Errorf("portmigrate: read the notes that hold a reaction: %w", err)
	}
	return ids, nil
}
