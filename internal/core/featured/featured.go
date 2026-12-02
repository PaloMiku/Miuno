/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package featured keeps the rankings of the notes that the instance
// highlights.
//
// The upstream implementation lives in the FeaturedService
// (packages/backend/src/core/FeaturedService.ts), which keeps the rankings in
// the sorted sets of Redis. This port keeps them there as well when the
// instance names a Redis (redis.go), and in the process when it names none,
// which holds as long as the instance runs.
package featured

import (
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The lengths of the windows of the rankings.
//
// The rules are the ones of the upstream FeaturedService.
const (
	// GlobalNotesRankingWindow is the length of the window of the ranking of
	// the notes of the instance. It holds three days.
	GlobalNotesRankingWindow = 3 * 24 * time.Hour
	// PerUserNotesRankingWindow is the length of the window of the ranking of
	// the notes of an account. It holds a week.
	PerUserNotesRankingWindow = 7 * 24 * time.Hour
	// HashtagsRankingWindow is the length of the window of the ranking of the
	// hashtags. It holds an hour.
	HashtagsRankingWindow = time.Hour
	// GalleryPostsRankingWindow is the length of the window of the ranking of
	// the gallery posts. It holds three days.
	GalleryPostsRankingWindow = 3 * 24 * time.Hour
)

// The chance that a note joins the rankings.
//
// The rules are the ones of the upstream ReactionService and NoteCreateService.
const highlightChance = 0.3

// The length of the time a note may be highlighted for.
//
// The rules are the ones of the upstream ReactionService and NoteCreateService.
const highlightAge = 3 * 24 * time.Hour

// featuredEpoch is the moment the windows of the rankings start at.
//
// The rules are the ones of the upstream FeaturedService.
var featuredEpoch = time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)

// The names of the rankings.
//
// The rules are the ones of the upstream FeaturedService.
const (
	globalNotesRanking    = "featuredGlobalNotesRanking"
	perUserNotesRanking   = "featuredPerUserNotesRanking"
	inChannelNotesRanking = "featuredInChannelNotesRanking"
	hashtagsRanking       = "featuredHashtagsRanking"
	galleryPostsRanking   = "featuredGalleryPostsRanking"
)

// GlobalNotesRanking returns the name of the ranking of the notes of the
// instance.
func GlobalNotesRanking() string { return globalNotesRanking }

// PerUserNotesRanking returns the name of the ranking of the notes of an
// account.
func PerUserNotesRanking(userID string) string {
	return perUserNotesRanking + ":" + userID
}

// InChannelNotesRanking returns the name of the ranking of the notes of a
// channel.
func InChannelNotesRanking(channelID string) string {
	return inChannelNotesRanking + ":" + channelID
}

// HashtagsRanking returns the name of the ranking of the hashtags.
func HashtagsRanking() string { return hashtagsRanking }

// GalleryPostsRanking returns the name of the ranking of the gallery posts.
func GalleryPostsRanking() string { return galleryPostsRanking }

// Store keeps the rankings.
//
// It is safe for concurrent use.
type Store struct {
	// backendState holds the state of the rankings. It is nil for the store
	// of the process, whose state lives in the maps below.
	backendState backend
	mu           sync.RWMutex
	// rankings holds the score of every element of every window.
	rankings map[string]map[string]float64
	// expires holds the moment every window falls out of the store.
	expires map[string]time.Time
}

// backend is the state of the rankings of a store.
//
// The upstream backend keeps the rankings in the sorted sets of Redis, so
// that they outlive the process that scores them and are the same for every
// node of the instance. The store of the process is the backend of an
// instance that names no Redis.
type backend interface {
	// Update raises the score of the element in the window of the ranking.
	Update(name string, window int, element string, score float64, expiresAt time.Time)
	// Ranking answers the elements of the two windows with the scores of
	// them averaged, from the best to the worst one, cut at the threshold.
	Ranking(name string, current int, previous int, threshold int) []string
	// Reset throws every ranking away.
	Reset()
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{
		rankings: map[string]map[string]float64{},
		expires:  map[string]time.Time{},
	}
}

// NewRedisStore returns a store that keeps its rankings in the given Redis.
//
// The prefix is the one of the keys of the store, and it is empty by default,
// which gives the prefix of this package. A nil client gives a store of the
// process.
func NewRedisStore(client redis.UniversalClient, prefix string) *Store {
	if client == nil {
		return NewStore()
	}
	if prefix == "" {
		prefix = redisKeyPrefix
	}
	s := NewStore()
	s.backendState = &redisBackend{client: client, prefix: prefix}
	return s
}

// Update raises the score of an element in the current window of a ranking.
//
// The rules are the ones of the upstream FeaturedService.updateRankingOf: the
// score of the element grows, and the window lives for three times its length.
func (s *Store) Update(name, element string, score float64, window time.Duration) {
	now := time.Now()
	key := s.key(name, s.window(window, now))

	if s.backendState != nil {
		s.backendState.Update(name, s.window(window, now), element, score, now.Add(window*3))
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.prune(now)

	elements, ok := s.rankings[key]
	if !ok {
		elements = map[string]float64{}
		s.rankings[key] = elements
	}
	elements[element] += score

	// The upstream backend lets the window live for three times its length.
	if _, ok := s.expires[key]; !ok {
		s.expires[key] = now.Add(window * 3)
	}
}

// Ranking returns the elements of a ranking, from the best to the worst.
//
// The rules are the ones of the upstream FeaturedService.getRankingOf: the
// scores of the current window and of the one before it are averaged, and the
// elements that share a score come in the reverse order of their identifiers,
// the way Redis holds them.
func (s *Store) Ranking(name string, window time.Duration, threshold int) []string {
	now := time.Now()
	current := s.window(window, now)

	if s.backendState != nil {
		return s.backendState.Ranking(name, current, current-1, threshold)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	previous := current - 1

	ranking := map[string]float64{}
	for id, score := range s.rankings[s.key(name, current)] {
		ranking[id] = score
	}
	for id, score := range s.rankings[s.key(name, previous)] {
		if exist, ok := ranking[id]; ok {
			ranking[id] = (exist + score) / 2
		} else {
			ranking[id] = score
		}
	}

	out := make([]string, 0, len(ranking))
	for id := range ranking {
		out = append(out, id)
	}

	sort.Slice(out, func(i, j int) bool {
		if ranking[out[i]] != ranking[out[j]] {
			return ranking[out[i]] > ranking[out[j]]
		}
		return out[i] > out[j]
	})

	// The upstream backend reads the elements from the zero-th to the
	// threshold-th one, both of them included.
	if threshold >= 0 && len(out) > threshold+1 {
		out = out[:threshold+1]
	}

	return out
}

// Reset throws every ranking of the store away.
func (s *Store) Reset() {
	if s.backendState != nil {
		s.backendState.Reset()
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.rankings = map[string]map[string]float64{}
	s.expires = map[string]time.Time{}
}

// key returns the name of a window of a ranking.
func (s *Store) key(name string, window int) string {
	return name + ":" + itoa(window)
}

// window returns the window of a ranking the moment falls into.
//
// The rules are the ones of the upstream FeaturedService.getCurrentWindow.
func (s *Store) window(length time.Duration, now time.Time) int {
	return int(now.Sub(featuredEpoch) / length)
}

// prune throws the windows that fell out of the store away.
//
// It is only the store of the process that prunes: the windows of Redis
// expire by themselves.
func (s *Store) prune(now time.Time) {
	for key, moment := range s.expires {
		if moment.Before(now) {
			delete(s.expires, key)
			delete(s.rankings, key)
		}
	}
}

// itoa renders a number the way the JavaScript toString does.
func itoa(value int) string {
	if value == 0 {
		return "0"
	}

	negative := value < 0
	if negative {
		value = -value
	}

	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}

// DefaultStore is the store of the rankings of the instance.
//
// The upstream backend keeps the rankings in Redis. This port keeps them in
// the process by default, and an instance that names a Redis swaps this value
// for the store of Redis at the start up (SetDefaultStore), so that every
// part of the backend sees the same rankings without carrying a store around.
var DefaultStore = NewStore()

// SetDefaultStore makes the given store the one of the instance.
//
// It is called once at the start up, before the instance serves anything: a
// store that is swapped while the instance scores it would leave the scores
// of the first store in the air.
func SetDefaultStore(store *Store) {
	if store != nil {
		DefaultStore = store
	}
}

// Service keeps the rankings of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	// The store is read through storeOf() rather than held by value: the
	// composition root swaps the package store after the domains are built
	// (app.Wire), and a service that captured the store of its construction
	// would keep scoring the store of the process while the readers of the
	// endpoints read the store of Redis, which splits every ranking in two.
}

// storeOf answers the store of the instance at the moment of the call.
func (s *Service) storeOf() *Store {
	return DefaultStore
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// NewRedisStoreOfConfig returns a Store that keeps its rankings in the Redis
// of the instance.
//
// It answers with nothing when the instance names no Redis, and the caller
// then keeps the store of the process, which is the store an instance of one
// node has always used.
func NewRedisStoreOfConfig(cfg *config.Config) *Store {
	if cfg == nil {
		return nil
	}

	options := cfg.JobQueueRedis()
	if options.Host == "" {
		return nil
	}

	client := redis.NewClient(&redis.Options{
		Addr:     options.Addr(),
		Password: options.Password,
		DB:       options.DB,
	})

	return NewRedisStore(client, cfg.JobQueueRedisPrefix())
}

// Highlight lets a note join the rankings of the instance.
//
// The rules are the ones of the upstream ReactionService and
// NoteCreateService: a note joins the rankings with a chance of thirty
// percent, when it is not a reply, and when it was written less than three
// days ago.
func (s *Service) Highlight(n *sqlc.Note, score float64) {
	if n == nil {
		return
	}

	if rand.Float64() >= highlightChance {
		return
	}

	created, err := mid.ParseAID(n.ID)
	if err != nil {
		return
	}
	if time.Since(created) >= highlightAge {
		return
	}

	// A note of a channel only joins the ranking of the channel.
	if n.ChannelID != nil {
		if n.ReplyID == nil {
			s.storeOf().Update(InChannelNotesRanking(*n.ChannelID), n.ID, score, GlobalNotesRankingWindow)
		}
		return
	}

	if n.Visibility != "public" || n.ReplyID != nil {
		return
	}

	s.storeOf().Update(GlobalNotesRanking(), n.ID, score, GlobalNotesRankingWindow)
	s.storeOf().Update(PerUserNotesRanking(n.UserID), n.ID, score, PerUserNotesRankingWindow)
}

// GlobalNotes returns the notes the instance highlights.
//
// The rules are the ones of the upstream FeaturedService.getGlobalNotesRanking.
func (s *Service) GlobalNotes(threshold int) []string {
	return s.storeOf().Ranking(GlobalNotesRanking(), GlobalNotesRankingWindow, threshold)
}

// PerUserNotes returns the notes an account highlights.
//
// The rules are the ones of the upstream
// FeaturedService.getPerUserNotesRanking.
func (s *Service) PerUserNotes(userID string, threshold int) []string {
	return s.storeOf().Ranking(PerUserNotesRanking(userID), PerUserNotesRankingWindow, threshold)
}

// InChannelNotes returns the notes a channel highlights.
//
// The rules are the ones of the upstream
// FeaturedService.getInChannelNotesRanking.
func (s *Service) InChannelNotes(channelID string, threshold int) []string {
	return s.storeOf().Ranking(InChannelNotesRanking(channelID), GlobalNotesRankingWindow, threshold)
}

// UpdateHashtagsRanking lets a hashtag join the ranking of the instance.
//
// The rules are the ones of the upstream FeaturedService.updateHashtagsRanking.
func (s *Service) UpdateHashtagsRanking(hashtag string, score float64) {
	s.storeOf().Update(HashtagsRanking(), hashtag, score, HashtagsRankingWindow)
}

// Hashtags returns the hashtags the instance talks about.
//
// The rules are the ones of the upstream FeaturedService.getHashtagsRanking.
func (s *Service) Hashtags(threshold int) []string {
	return s.storeOf().Ranking(HashtagsRanking(), HashtagsRankingWindow, threshold)
}

// UpdateGalleryPostsRanking lets a gallery post join the ranking of the
// instance.
//
// The rules are the ones of the upstream
// FeaturedService.updateGalleryPostsRanking.
func (s *Service) UpdateGalleryPostsRanking(postID string, score float64) {
	s.storeOf().Update(GalleryPostsRanking(), postID, score, GalleryPostsRankingWindow)
}

// GalleryPosts returns the gallery posts the instance features.
//
// The rules are the ones of the upstream
// FeaturedService.getGalleryPostsRanking.
func (s *Service) GalleryPosts(threshold int) []string {
	return s.storeOf().Ranking(GalleryPostsRanking(), GalleryPostsRankingWindow, threshold)
}
