/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package reactionbuffering keeps the changes of the reactions of a note in
// the Redis of the instance until the job of the baking writes them down.
//
// The upstream backend buffers the counter of a reaction in the Redis when the
// instance turns the buffering on, so that a popular note does not take the
// row of the note for every reaction of it. The rules are the ones of the
// upstream ReactionsBufferingService.
package reactionbuffering

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The names of the keys of the buffer.
//
// The names are the ones of the upstream ReactionsBufferingService.
const (
	deltaPrefix = "reactionsBufferDeltas"
	pairPrefix  = "reactionsBufferPairs"
)

// PairCacheMax is the number of the pairs of the user and the reaction that
// the cache of a note holds.
//
// The value is the one of the upstream PER_NOTE_REACTION_USER_PAIR_CACHE_MAX.
const PairCacheMax = 16

// Buffered holds the changes of the reactions of one note.
type Buffered struct {
	// NoteID is the identifier of the note.
	NoteID string
	// Deltas holds the change of the number of every reaction.
	Deltas map[string]int
	// Pairs holds the cache of the pairs of the user and the reaction.
	Pairs []string
	// Found tells whether the note had a key in the buffer.
	Found bool
}

// Store keeps the changes of the reactions in the Redis of the instance.
type Store struct {
	client redis.UniversalClient
	prefix string
}

// NewStore returns a Store that works on the given Redis.
//
// A prefix that is empty names the keys of this package itself.
func NewStore(client redis.UniversalClient, prefix string) *Store {
	return &Store{client: client, prefix: prefix}
}

var (
	// current holds the store of the instance, and it is nil when the
	// instance names no Redis.
	current atomic.Pointer[Store]
	// on tells whether the instance buffers the reactions.
	on atomic.Bool
)

// Configure returns the store of the Redis of the instance and reads the
// setting of the buffering out of the settings of the instance.
//
// It answers with nil when the instance names no Redis, and the instance then
// writes every reaction down as it comes.
func Configure(cfg *config.Config, pool *db.Pool) *Store {
	if cfg == nil {
		return nil
	}

	options := cfg.ReactionsRedis()
	if options.Host == "" {
		return nil
	}

	client := redis.NewClient(&redis.Options{
		Addr:     options.Addr(),
		Password: options.Password,
		DB:       options.DB,
	})

	store := NewStore(client, cfg.ReactionsRedisPrefix())
	current.Store(store)

	if pool != nil {
		if settings, err := meta.Load(context.Background(), pool); err == nil {
			on.Store(settings.EnableReactionsBuffering)
		}
	}

	return store
}

// Configured reports whether the instance holds a store.
func Configured() bool {
	return current.Load() != nil
}

// SetEnabled turns the buffering on or off.
//
// The caller that turns it off bakes the buffer, the way the upstream backend
// bakes it when the setting changes.
func SetEnabled(value bool) {
	on.Store(value)
}

// Enabled reports whether the instance buffers the reactions.
func Enabled() bool {
	return on.Load() && current.Load() != nil
}

// store returns the store of the instance.
func store() *Store {
	return current.Load()
}

// key returns the name of a key of the buffer.
func (s *Store) key(name, noteID string) string {
	if s.prefix == "" {
		return name + ":" + noteID
	}
	return s.prefix + ":" + name + ":" + noteID
}

// Create writes a reaction into the buffer.
//
// The rules are the ones of the upstream ReactionsBufferingService.create: the
// number of the reaction of the note is raised by one, the cache of the pairs
// of the note is filled with the pairs the note held, the pair of the caller
// is added, and the cache is cut to the size the note keeps.
func Create(ctx context.Context, noteID, userID, reaction string, currentPairs []string) error {
	s := store()
	if s == nil {
		return fmt.Errorf("reactionbuffering: the instance names no Redis")
	}

	pair := userID + "/" + reaction
	deltaKey := s.key(deltaPrefix, noteID)
	pairKey := s.key(pairPrefix, noteID)

	pipe := s.client.TxPipeline()
	pipe.HIncrBy(ctx, deltaKey, reaction, 1)
	for i, existing := range currentPairs {
		pipe.ZAdd(ctx, pairKey, redis.Z{Score: float64(i), Member: existing})
	}
	pipe.ZAdd(ctx, pairKey, redis.Z{Score: float64(time.Now().UnixMilli()), Member: pair})
	pipe.ZRemRangeByRank(ctx, pairKey, 0, int64(-(PairCacheMax + 1)))

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("reactionbuffering: write the reaction of the note %s: %w", noteID, err)
	}
	return nil
}

// Delete takes a reaction out of the buffer.
//
// The rules are the ones of the upstream ReactionsBufferingService.delete: the
// number of the reaction of the note is lowered by one, and the pair of the
// caller is taken out of the cache of the pairs.
func Delete(ctx context.Context, noteID, userID, reaction string) error {
	s := store()
	if s == nil {
		return fmt.Errorf("reactionbuffering: the instance names no Redis")
	}

	pipe := s.client.TxPipeline()
	pipe.HIncrBy(ctx, s.key(deltaPrefix, noteID), reaction, -1)
	pipe.ZRem(ctx, s.key(pairPrefix, noteID), userID+"/"+reaction)

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("reactionbuffering: take the reaction of the note %s: %w", noteID, err)
	}
	return nil
}

// Get reads the changes of the reactions of a note.
func Get(ctx context.Context, noteID string) (Buffered, error) {
	s := store()
	if s == nil {
		return Buffered{}, nil
	}
	return s.Get(ctx, noteID)
}

// Get reads the changes of the reactions of a note out of the given store.
func (s *Store) Get(ctx context.Context, noteID string) (Buffered, error) {
	deltaKey := s.key(deltaPrefix, noteID)
	pairKey := s.key(pairPrefix, noteID)

	pipe := s.client.Pipeline()
	delta := pipe.HGetAll(ctx, deltaKey)
	pairs := pipe.ZRange(ctx, pairKey, 0, -1)
	exists := pipe.Exists(ctx, deltaKey, pairKey)

	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return Buffered{}, fmt.Errorf("reactionbuffering: read the reactions of the note %s: %w", noteID, err)
	}

	out := Buffered{NoteID: noteID, Deltas: map[string]int{}, Found: exists.Val() > 0}
	for reaction, value := range delta.Val() {
		count, err := strconv.Atoi(value)
		if err != nil {
			continue
		}
		out.Deltas[reaction] = count
	}
	out.Pairs = pairs.Val()

	return out, nil
}

// GetMany reads the changes of several notes at once.
func GetMany(ctx context.Context, noteIDs []string) (map[string]Buffered, error) {
	s := store()
	if s == nil {
		return map[string]Buffered{}, nil
	}
	return s.GetMany(ctx, noteIDs)
}

// GetMany reads the changes of several notes at once out of the given store.
func (s *Store) GetMany(ctx context.Context, noteIDs []string) (map[string]Buffered, error) {
	deltas := make([]*redis.MapStringStringCmd, len(noteIDs))
	pairs := make([]*redis.StringSliceCmd, len(noteIDs))
	exists := make([]*redis.IntCmd, len(noteIDs))

	pipe := s.client.Pipeline()
	for i, noteID := range noteIDs {
		deltas[i] = pipe.HGetAll(ctx, s.key(deltaPrefix, noteID))
		pairs[i] = pipe.ZRange(ctx, s.key(pairPrefix, noteID), 0, -1)
		exists[i] = pipe.Exists(ctx, s.key(deltaPrefix, noteID), s.key(pairPrefix, noteID))
	}

	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return nil, fmt.Errorf("reactionbuffering: read the reactions of the notes: %w", err)
	}

	out := make(map[string]Buffered, len(noteIDs))
	for i, noteID := range noteIDs {
		if exists[i].Val() == 0 {
			continue
		}

		buffered := Buffered{NoteID: noteID, Deltas: map[string]int{}, Found: true}
		for reaction, value := range deltas[i].Val() {
			count, err := strconv.Atoi(value)
			if err != nil {
				continue
			}
			buffered.Deltas[reaction] = count
		}
		buffered.Pairs = pairs[i].Val()
		out[noteID] = buffered
	}

	return out, nil
}

// Merge adds the buffered changes of a note to its reactions and answers with
// the cache of the pairs of it.
//
// The pairs of the buffer come after the pairs of the row, the way the upstream
// backend concatenates them: the cache only answers whether a pair is in it, so
// a pair that is there twice costs nothing but its room. A change that cannot
// be read is left out, so that the note is still packed when the Redis is out
// of reach.
func Merge(ctx context.Context, noteID string, reactions map[string]int, pairs []string) (map[string]int, []string) {
	if !Enabled() {
		return reactions, pairs
	}

	buffered, err := Get(ctx, noteID)
	if err != nil {
		slog.Default().Warn("the buffered reactions of a note were not read", "note", noteID, "error", err)
		return reactions, pairs
	}
	return buffered.Merge(reactions, pairs)
}

// Merge adds the changes of a buffered note to its reactions and answers with
// the cache of the pairs of it.
func (b Buffered) Merge(reactions map[string]int, pairs []string) (map[string]int, []string) {
	if !b.Found {
		return reactions, pairs
	}

	mergedReactions := make(map[string]int, len(reactions)+len(b.Deltas))
	for reaction, count := range reactions {
		mergedReactions[reaction] = count
	}
	for reaction, delta := range b.Deltas {
		mergedReactions[reaction] += delta
	}

	merged := make([]string, 0, len(pairs)+len(b.Pairs))
	merged = append(merged, pairs...)
	merged = append(merged, b.Pairs...)
	return mergedReactions, merged
}

// Load reads the changes of several notes at once.
//
// The notes that hold no change are left out of the answer. A failure leaves
// the notes without their changes, so that a timeline is still packed when the
// Redis is out of reach.
func Load(ctx context.Context, noteIDs []string) map[string]Buffered {
	if !Enabled() || len(noteIDs) == 0 {
		return nil
	}

	buffered, err := GetMany(ctx, noteIDs)
	if err != nil {
		slog.Default().Warn("the buffered reactions of the notes were not read", "error", err)
		return nil
	}
	return buffered
}

// Take reads every buffered change and takes the keys away.
//
// The caller writes the changes down, and the buffer is empty afterwards even
// when a change was lost on the way to the row.
func Take(ctx context.Context) ([]Buffered, error) {
	s := store()
	if s == nil {
		return nil, fmt.Errorf("reactionbuffering: the instance names no Redis")
	}

	match := deltaPrefix + ":*"
	if s.prefix != "" {
		match = s.prefix + ":" + match
	}

	out := []Buffered{}
	cursor := uint64(0)
	for {
		keys, next, err := s.client.Scan(ctx, cursor, match, 1000).Result()
		if err != nil {
			return nil, fmt.Errorf("reactionbuffering: read the notes of the buffer: %w", err)
		}

		for _, key := range keys {
			noteID := key[len(s.key(deltaPrefix, "")):]
			buffered, err := s.Get(ctx, noteID)
			if err != nil {
				return nil, err
			}
			if !buffered.Found {
				continue
			}
			out = append(out, buffered)
			s.client.Del(ctx, s.key(deltaPrefix, noteID), s.key(pairPrefix, noteID))
		}

		cursor = next
		if cursor == 0 {
			break
		}
	}

	return out, nil
}

// Apply writes the buffered changes down into the rows of the notes.
//
// The rules are the ones of the upstream ReactionsBufferingService: the
// number of a reaction is the number the note holds plus the change the
// buffer holds, and a reaction the note does not hold yet counts from
// nothing.
func Apply(ctx context.Context, queries *sqlc.Queries, entries []Buffered) (int64, error) {
	var rows int64

	for _, entry := range entries {
		deltas := map[string]int{}
		for reaction, delta := range entry.Deltas {
			if delta == 0 {
				continue
			}
			deltas[reaction] = delta
		}
		if len(deltas) == 0 {
			continue
		}

		document, err := json.Marshal(deltas)
		if err != nil {
			return rows, fmt.Errorf("reactionbuffering: write the reactions of the note %s: %w", entry.NoteID, err)
		}

		written, err := queries.NoteApplyReactionDeltas(ctx, sqlc.NoteApplyReactionDeltasParams{
			ID:     entry.NoteID,
			Deltas: document,
			Pairs:  entry.Pairs,
		})
		if err != nil {
			return rows, fmt.Errorf("reactionbuffering: write the reactions of the note %s: %w", entry.NoteID, err)
		}
		rows += written
	}

	return rows, nil
}

// Bake takes the buffer and writes it down into the rows of the notes.
func Bake(ctx context.Context, queries *sqlc.Queries) (int64, error) {
	entries, err := Take(ctx)
	if err != nil {
		return 0, err
	}
	return Apply(ctx, queries, entries)
}
