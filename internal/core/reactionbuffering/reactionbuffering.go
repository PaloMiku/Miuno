/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package reactionbuffering keeps the changes of the reactions of a note in
// PostgreSQL until the worker writes them down into the row of the note.
//
// The rules are the ones of the upstream ReactionsBufferingService, with the
// durable outbox of this port: a reaction detail and its counter movement
// commit together, the movement waits in reaction_outbox, and readers merge
// the unapplied movements with the stored counters. The worker applies the
// movements of one note in a bounded transaction and confirms the rows it
// applied in the same commit, so a lost notification or a restarted process
// never loses a committed change.
package reactionbuffering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// PairCacheMax is the number of the pairs of the user and the reaction that
// the cache of a note holds.
//
// The value is the one of the upstream PER_NOTE_REACTION_USER_PAIR_CACHE_MAX.
const PairCacheMax = 16

const (
	// claimBatch bounds the notes that one claim touches.
	claimBatch = 100
	// maxClaimBatches bounds the work of one drain call.
	maxClaimBatches = 20
	// claimLease bounds how long a claimed note waits for its worker to
	// finish or to be reclaimed by another worker.
	claimLease = 2 * time.Minute
	// noteTimeout bounds one note's write-back transaction.
	noteTimeout = 10 * time.Second
	// appliedRetention keeps applied rows for troubleshooting long enough to
	// inspect a recent failure.
	appliedRetention = 24 * time.Hour
)

// Movement is one change of the reaction counter of a note.
type Movement struct {
	// UserID is the account whose reaction changed.
	UserID string
	// Reaction is the resolved reaction name.
	Reaction string
	// Delta is +1 for a new reaction and -1 for a removed one.
	Delta int
}

// Snapshot is the consistent view of the reactions of a note.
type Snapshot struct {
	// Reactions are the stored counts plus the pending deltas.
	Reactions map[string]int
	// Pairs is the cache of reaction user pairs that belongs to the snapshot.
	Pairs []string
	// Pending reports whether the note has unapplied deltas.
	Pending bool
}

// Result reports what one drain call did.
type Result struct {
	// Notes is the number of notes whose row was updated.
	Notes int64
	// Events is the number of outbox rows that were confirmed applied.
	Events int64
	// Rows is the number of note rows that were updated.
	Rows int64
}

// Wake is signaled after a committed reaction movement so that the worker of
// the process drains the outbox without waiting for its next tick.
var wake = make(chan struct{}, 1)

// Notify wakes the drain loop without blocking.
func Notify() {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// WakeChannel is the channel that the worker waits on.
func WakeChannel() <-chan struct{} {
	return wake
}

// Enqueue persists the counter movements inside the caller's transaction.
func Enqueue(ctx context.Context, queries *sqlc.Queries, noteID string, movements []Movement) error {
	now := time.Now()
	for _, movement := range movements {
		if movement.Delta == 0 {
			continue
		}
		if err := queries.ReactionOutboxInsert(ctx, sqlc.ReactionOutboxInsertParams{
			ID:       mid.AID(now),
			NoteID:   noteID,
			UserID:   movement.UserID,
			Reaction: movement.Reaction,
			Delta:    int32(movement.Delta),
		}); err != nil {
			return fmt.Errorf("reactionbuffering: persist a movement of note %s: %w", noteID, err)
		}
	}
	return nil
}

// Load reads the snapshots of the given notes in one statement.
//
// The statement reads the stored row and the pending outbox of each note in
// one database snapshot, so a reader never combines an old counter with a
// committed delta or a new counter with an already consumed one.
func Load(ctx context.Context, queries *sqlc.Queries, noteIDs []string) (map[string]Snapshot, error) {
	out := make(map[string]Snapshot, len(noteIDs))
	if len(noteIDs) == 0 {
		return out, nil
	}

	rows, err := queries.ReactionSnapshots(ctx, sqlc.ReactionSnapshotsParams{
		NoteIDs:      noteIDs,
		PairCacheMax: PairCacheMax,
	})
	if err != nil {
		return nil, fmt.Errorf("reactionbuffering: read the reaction snapshots: %w", err)
	}

	for _, row := range rows {
		reactions := map[string]int{}
		if len(row.Reactions) > 0 {
			if err := json.Unmarshal(row.Reactions, &reactions); err != nil {
				return nil, fmt.Errorf("reactionbuffering: decode the reactions of note %s: %w", row.NoteID, err)
			}
		}
		out[row.NoteID] = Snapshot{
			Reactions: reactions,
			Pairs:     row.Pairs,
			Pending:   row.HasPending,
		}
	}

	return out, nil
}

// Drain applies pending reaction movements into the note rows.
//
// The work is batched by note: the worker locks the note row and the pending
// rows of that note, aggregates the deltas, updates the counters and confirms
// the rows it applied in one transaction. A failure leaves the rows pending
// and schedules a later attempt, while other notes continue to drain.
func Drain(ctx context.Context, pool *db.Pool, queries *sqlc.Queries) (Result, error) {
	var (
		result   Result
		failures []error
	)

	for batch := 0; batch < maxClaimBatches; batch++ {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			return result, errors.Join(failures...)
		}

		now := time.Now().UTC()
		claimed, err := queries.ReactionOutboxClaimNotes(ctx, sqlc.ReactionOutboxClaimNotesParams{
			Now:          timestamp(now),
			Limit:        claimBatch,
			ClaimedUntil: timestamp(now.Add(claimLease)),
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("reactionbuffering: claim notes: %w", err))
			return result, errors.Join(failures...)
		}
		if len(claimed) == 0 {
			break
		}

		for _, note := range claimed {
			if err := ctx.Err(); err != nil {
				failures = append(failures, err)
				return result, errors.Join(failures...)
			}

			noteResult, err := processNote(ctx, pool, queries, note.NoteID)
			if err != nil {
				failures = append(failures, fmt.Errorf("write back note %s: %w", note.NoteID, err))
				slog.Default().Warn("a note of the reaction outbox was not written back",
					"note", note.NoteID, "attempts", note.Attempts, "error", err)
				delay := retryDelay(note.Attempts)
				if deferErr := deferNote(ctx, queries, note.NoteID, time.Now().UTC().Add(delay), err); deferErr != nil {
					failures = append(failures, fmt.Errorf("defer note %s: %w", note.NoteID, deferErr))
				}
				continue
			}
			result.Notes += noteResult.Notes
			result.Events += noteResult.Events
			result.Rows += noteResult.Rows
		}
	}

	if _, err := queries.ReactionOutboxPurgeApplied(ctx, timestamp(time.Now().UTC().Add(-appliedRetention))); err != nil {
		slog.Default().Warn("the applied rows of the reaction outbox were not cleaned", "error", err)
	}

	return result, errors.Join(failures...)
}

func processNote(ctx context.Context, pool *db.Pool, queries *sqlc.Queries, noteID string) (Result, error) {
	noteCtx, cancel := context.WithTimeout(ctx, noteTimeout)
	defer cancel()

	var result Result
	err := db.Transaction(noteCtx, pool, func(tx pgx.Tx) error {
		q := queries.WithTx(tx)

		note, err := q.NoteReactionLock(noteCtx, noteID)
		if errors.Is(err, pgx.ErrNoRows) {
			// The note is gone and its outbox rows left with it.
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock the note: %w", err)
		}

		events, err := q.ReactionOutboxPendingForNote(noteCtx, noteID)
		if err != nil {
			return fmt.Errorf("read the pending movements: %w", err)
		}
		if len(events) == 0 {
			return nil
		}

		deltas := map[string]int{}
		ids := make([]string, 0, len(events))
		for _, event := range events {
			deltas[event.Reaction] += int(event.Delta)
			ids = append(ids, event.ID)
		}
		for reaction, delta := range deltas {
			if delta == 0 {
				delete(deltas, reaction)
			}
		}

		activePairs, err := q.NoteReactionPairs(noteCtx, noteID)
		if err != nil {
			return fmt.Errorf("read the current reaction pairs: %w", err)
		}
		pairs := mergePairs(note.ReactionAndUserPairCache, activePairs)

		if len(deltas) > 0 {
			encoded, err := json.Marshal(deltas)
			if err != nil {
				return fmt.Errorf("encode the counter deltas: %w", err)
			}
			rows, err := q.NoteApplyReactionDeltas(noteCtx, sqlc.NoteApplyReactionDeltasParams{
				Deltas: encoded,
				Pairs:  pairs,
				ID:     noteID,
			})
			if err != nil {
				return fmt.Errorf("write the counters: %w", err)
			}
			result.Rows += rows
		} else if !slices.Equal(note.ReactionAndUserPairCache, pairs) {
			if err := q.NoteReactionPairCacheUpdate(noteCtx, sqlc.NoteReactionPairCacheUpdateParams{
				Pairs: pairs,
				ID:    noteID,
			}); err != nil {
				return fmt.Errorf("write the reaction pairs: %w", err)
			}
			result.Rows++
		}

		applied, err := q.ReactionOutboxMarkApplied(noteCtx, sqlc.ReactionOutboxMarkAppliedParams{
			AppliedAt: timestamp(time.Now().UTC()),
			NoteID:    noteID,
			IDs:       ids,
		})
		if err != nil {
			return fmt.Errorf("confirm the applied movements: %w", err)
		}
		if applied != int64(len(ids)) {
			return fmt.Errorf("confirmed %d of %d movements", applied, len(ids))
		}
		result.Notes++
		result.Events += applied
		return nil
	})
	return result, err
}

func deferNote(ctx context.Context, queries *sqlc.Queries, noteID string, availableAt time.Time, cause error) error {
	message := cause.Error()
	if len(message) > 500 {
		message = message[:500]
	}
	_, err := queries.ReactionOutboxDefer(ctx, sqlc.ReactionOutboxDeferParams{
		NoteID:      noteID,
		AvailableAt: timestamp(availableAt),
		LastError:   message,
	})
	return err
}

func retryDelay(attempts int32) time.Duration {
	if attempts <= 1 {
		return time.Second
	}
	shift := attempts - 1
	if shift > 6 {
		shift = 6
	}
	return time.Duration(1<<shift) * time.Second
}

func mergePairs(existing, active []string) []string {
	activeSet := make(map[string]bool, len(active))
	for _, pair := range active {
		activeSet[pair] = true
	}

	out := make([]string, 0, PairCacheMax)
	seen := make(map[string]bool, PairCacheMax)
	for _, pair := range existing {
		if seen[pair] || !activeSet[pair] {
			continue
		}
		out = append(out, pair)
		seen[pair] = true
		if len(out) == PairCacheMax {
			return out
		}
	}
	for _, pair := range active {
		if seen[pair] {
			continue
		}
		out = append(out, pair)
		seen[pair] = true
		if len(out) == PairCacheMax {
			break
		}
	}
	return out
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// RunWorker drains the reaction outbox periodically and whenever a committed
// reaction wakes it.
func RunWorker(ctx context.Context, pool *db.Pool, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	queries := sqlc.New(pool)

	drain := func() {
		drainCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		result, err := Drain(drainCtx, pool, queries)
		if err != nil && ctx.Err() == nil {
			logger.Warn("the reaction outbox did not drain completely",
				"notes", result.Notes, "events", result.Events, "error", err)
		}
	}

	drain()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-wake:
		}
		drain()
	}
}
