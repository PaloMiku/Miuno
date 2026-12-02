/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package hashtag implements the hashtags of the instance.
//
// The upstream implementation lives in the HashtagService and in the
// HashtagEntityService (packages/backend/src/core). This port brings the
// hashtags of the notes and of the accounts over, together with the ranking
// of the instance.
package hashtag

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/keyword"
	"github.com/PaloMiku/miuno/internal/mfm"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The length of the window of the chart of a hashtag.
//
// The upstream backend counts the accounts of a hashtag in windows of ten
// minutes.
const chartWindow = 10 * time.Minute

// The length of the time an account is counted once for a hashtag.
//
// The upstream backend keeps the accounts of a hashtag in a set of Redis that
// lives for an hour.
const seenWindow = time.Hour

// redisTimeout bounds the question of the Redis.
const redisTimeout = 500 * time.Millisecond

// Service holds the hashtags of the instance.
type Service struct {
	queries  *sqlc.Queries
	pool     *db.Pool
	cfg      *config.Config
	featured *featured.Service
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg, featured: featured.NewService(pool, queries, cfg)}
}

// FindByName returns the hashtag with the given name.
//
// It returns nil when there is no such hashtag.
func (s *Service) FindByName(ctx context.Context, name string) (*sqlc.Hashtag, error) {
	row, err := s.queries.HashtagOfName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("hashtag: look up the hashtag: %w", err)
	}
	return &row, nil
}

// ListOptions describes a list of the hashtags.
type ListOptions struct {
	// Limit is the number of hashtags the list holds.
	Limit int
	// Sort names the column the list is ordered by.
	Sort string
	// AttachedToUserOnly keeps only the hashtags that an account holds.
	AttachedToUserOnly bool
	// AttachedToLocalUserOnly keeps only the hashtags that an account of
	// this instance holds.
	AttachedToLocalUserOnly bool
	// AttachedToRemoteUserOnly keeps only the hashtags that an account of
	// another instance holds.
	AttachedToRemoteUserOnly bool
	// MentionedOnly keeps only the hashtags that a note of the instance
	// carries, and drops the ones that only the profile of an account holds.
	MentionedOnly bool
}

// List returns the hashtags of the instance.
//
// The rules are the ones of the upstream hashtags/list endpoint.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]*sqlc.Hashtag, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	// The order of the list is one of six counts, and each of them is
	// ordered in the two ways: the sort of the caller names the count and
	// the way of it, and every way is a query of its own.
	rows, err := s.list(ctx, opts, limit)
	if err != nil {
		return nil, fmt.Errorf("hashtag: read the hashtags: %w", err)
	}

	out := make([]*sqlc.Hashtag, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// Search returns the names of the hashtags that begin with the query.
//
// The rules are the ones of the upstream hashtags/search endpoint.
//
// MentionedOnly keeps the hashtags that a note of the instance carries, and
// drops the ones that only the profile of an account holds.
func (s *Service) Search(ctx context.Context, query string, limit, offset int, mentionedOnly bool) ([]string, error) {
	if limit <= 0 {
		limit = 10
	}
	if offset < 0 {
		offset = 0
	}

	pattern := likeEscape(strings.ToLower(query)) + "%"

	rows, err := s.queries.HashtagSearch(ctx, sqlc.HashtagSearchParams{
		Pattern:      pattern,
		MentionedOnly: mentionedOnly,
		Limit:        int32(limit),
		Offset:       int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("hashtag: look the hashtags up: %w", err)
	}

	out := append([]string{}, rows...)
	return out, nil
}

// list reads the hashtags of the instance in the order the caller names.
//
// The order of the list is one of six counts, and each of them is ordered
// in the two ways: the sort of the caller names the count and the way of
// it, and every way is a query of its own.
func (s *Service) list(ctx context.Context, opts ListOptions, limit int) ([]sqlc.Hashtag, error) {
	attached := opts.AttachedToUserOnly
	attachedLocal := opts.AttachedToLocalUserOnly
	attachedRemote := opts.AttachedToRemoteUserOnly
	// MentionedOnly keeps the hashtags that a note of the instance carries,
	// and drops the ones that only the profile of an account holds.
	mentionedOnly := opts.MentionedOnly
	count := int32(limit)

	switch opts.Sort {
	case "+mentionedUsers":
		return s.queries.HashtagListMentionedUsersPlus(ctx, sqlc.HashtagListMentionedUsersPlusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "-mentionedUsers":
		return s.queries.HashtagListMentionedUsersMinus(ctx, sqlc.HashtagListMentionedUsersMinusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "+mentionedLocalUsers":
		return s.queries.HashtagListMentionedLocalUsersPlus(ctx, sqlc.HashtagListMentionedLocalUsersPlusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "-mentionedLocalUsers":
		return s.queries.HashtagListMentionedLocalUsersMinus(ctx, sqlc.HashtagListMentionedLocalUsersMinusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "+mentionedRemoteUsers":
		return s.queries.HashtagListMentionedRemoteUsersPlus(ctx, sqlc.HashtagListMentionedRemoteUsersPlusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "-mentionedRemoteUsers":
		return s.queries.HashtagListMentionedRemoteUsersMinus(ctx, sqlc.HashtagListMentionedRemoteUsersMinusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "+attachedUsers":
		return s.queries.HashtagListAttachedUsersPlus(ctx, sqlc.HashtagListAttachedUsersPlusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "-attachedUsers":
		return s.queries.HashtagListAttachedUsersMinus(ctx, sqlc.HashtagListAttachedUsersMinusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "+attachedLocalUsers":
		return s.queries.HashtagListAttachedLocalUsersPlus(ctx, sqlc.HashtagListAttachedLocalUsersPlusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "-attachedLocalUsers":
		return s.queries.HashtagListAttachedLocalUsersMinus(ctx, sqlc.HashtagListAttachedLocalUsersMinusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "+attachedRemoteUsers":
		return s.queries.HashtagListAttachedRemoteUsersPlus(ctx, sqlc.HashtagListAttachedRemoteUsersPlusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	case "-attachedRemoteUsers":
		return s.queries.HashtagListAttachedRemoteUsersMinus(ctx, sqlc.HashtagListAttachedRemoteUsersMinusParams{
			AttachedToUser: attached, AttachedToLocalUser: attachedLocal,
			AttachedToRemoteUser: attachedRemote, MentionedOnly: mentionedOnly, Limit: count})
	default:
		return nil, errors.New("hashtag: unknown sort")
	}
}

// users reads the accounts that hold a hashtag in their profile, in the
// order the caller names.
//
// The order of the list is one of three counts, and each of them is ordered
// in the two ways: the sort of the caller names the count and the way of
// it, and every way is a query of its own.
func (s *Service) users(ctx context.Context, tag string, opts UsersOptions, limit int) ([]sqlc.User, error) {
	var recent pgtype.Timestamptz
	if opts.Alive {
		recent = sqlc.At(time.Now().Add(-5 * 24 * time.Hour))
	}

	var origin *string
	if opts.Origin != "" {
		value := opts.Origin
		origin = &value
	}

	count := int32(limit)
	offset := int32(opts.Offset)

	switch opts.Sort {
	case "+follower":
		return s.queries.HashtagUserListFollowerPlus(ctx, sqlc.HashtagUserListFollowerPlusParams{
			Tag: tag, Alive: opts.Alive, Recent: recent, Origin: origin, Limit: count, Offset: offset})
	case "-follower":
		return s.queries.HashtagUserListFollowerMinus(ctx, sqlc.HashtagUserListFollowerMinusParams{
			Tag: tag, Alive: opts.Alive, Recent: recent, Origin: origin, Limit: count, Offset: offset})
	case "+createdAt":
		return s.queries.HashtagUserListCreatedAtPlus(ctx, sqlc.HashtagUserListCreatedAtPlusParams{
			Tag: tag, Alive: opts.Alive, Recent: recent, Origin: origin, Limit: count, Offset: offset})
	case "-createdAt":
		return s.queries.HashtagUserListCreatedAtMinus(ctx, sqlc.HashtagUserListCreatedAtMinusParams{
			Tag: tag, Alive: opts.Alive, Recent: recent, Origin: origin, Limit: count, Offset: offset})
	case "+updatedAt":
		return s.queries.HashtagUserListUpdatedAtPlus(ctx, sqlc.HashtagUserListUpdatedAtPlusParams{
			Tag: tag, Alive: opts.Alive, Recent: recent, Origin: origin, Limit: count, Offset: offset})
	case "-updatedAt":
		return s.queries.HashtagUserListUpdatedAtMinus(ctx, sqlc.HashtagUserListUpdatedAtMinusParams{
			Tag: tag, Alive: opts.Alive, Recent: recent, Origin: origin, Limit: count, Offset: offset})
	default:
		return nil, errors.New("hashtag: unknown sort")
	}
}

// Pack renders a hashtag in the packed form that the API returns.
//
// The rules are the ones of the upstream HashtagEntityService.pack.
func (s *Service) Pack(_ context.Context, h *sqlc.Hashtag) (map[string]any, error) {
	if h == nil {
		return nil, errors.New("hashtag: cannot pack a missing hashtag")
	}

	return map[string]any{
		"tag":                       h.Name,
		"mentionedUsersCount":       h.MentionedUsersCount,
		"mentionedLocalUsersCount":  h.MentionedLocalUsersCount,
		"mentionedRemoteUsersCount": h.MentionedRemoteUsersCount,
		"attachedUsersCount":        h.AttachedUsersCount,
		"attachedLocalUsersCount":   h.AttachedLocalUsersCount,
		"attachedRemoteUsersCount":  h.AttachedRemoteUsersCount,
	}, nil
}

// PackMany renders a list of hashtags in the packed form that the API
// returns.
func (s *Service) PackMany(ctx context.Context, hashtags []*sqlc.Hashtag) ([]any, error) {
	out := make([]any, 0, len(hashtags))
	for _, h := range hashtags {
		packed, err := s.Pack(ctx, h)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// Mention counts the accounts that mention the hashtags of a note.
//
// The rules are the ones of the upstream HashtagService.updateHashtags.
func (s *Service) Mention(ctx context.Context, userID string, tags []string) error {
	if len(tags) == 0 {
		return nil
	}

	rules, err := s.loadRankingRules(ctx)
	if err != nil {
		return err
	}

	remote, err := s.isRemote(ctx, userID)
	if err != nil {
		return err
	}

	for _, tag := range tags {
		if err := s.increment(ctx, userID, tag, remote); err != nil {
			return err
		}
		s.rank(ctx, userID, tag, rules)
	}
	return nil
}

// isRemote reports whether the account with the given identifier lives on
// another instance.
//
// The upstream backend tells the accounts of this instance from the accounts
// of the other instances with the host of the account.
//
// Source: packages/backend/src/core/HashtagService.ts
func (s *Service) isRemote(ctx context.Context, userID string) (bool, error) {
	host, err := s.queries.UserHostOf(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("hashtag: read the account: %w", err)
	}
	return host != nil && *host != "", nil
}

// Rank lets a hashtag join the ranking of the instance.
//
// The rules are the ones of the upstream HashtagService.updateHashtagsRanking,
// which every mention of a hashtag and every hashtag of the profile of an
// account goes through.
func (s *Service) Rank(ctx context.Context, userID, tag string) error {
	rules, err := s.loadRankingRules(ctx)
	if err != nil {
		return err
	}

	s.rank(ctx, userID, tag, rules)
	return nil
}

// increment counts an account at a hashtag.
//
// The rules are the ones of the upstream HashtagService.incrementHashTag: the
// account counts towards the accounts of the instance, and it counts towards
// the accounts of this instance or towards the accounts of the other
// instances, according to the instance of it.
//
// Source: packages/backend/src/core/HashtagService.ts
func (s *Service) increment(ctx context.Context, userID, tag string, remote bool) error {
	// The account counts towards the accounts of this instance or towards
	// the accounts of the other instances, according to the instance of it,
	// and the two are two queries of their own.
	if remote {
		err := s.queries.HashtagIncrementRemote(ctx, sqlc.HashtagIncrementRemoteParams{
			ID:     mid.AID(time.Now()),
			Name:   tag,
			UserID: userID,
		})
		if err != nil {
			return fmt.Errorf("hashtag: count the hashtag: %w", err)
		}
		return nil
	}

	err := s.queries.HashtagIncrementLocal(ctx, sqlc.HashtagIncrementLocalParams{
		ID:     mid.AID(time.Now()),
		Name:   tag,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("hashtag: count the hashtag: %w", err)
	}
	return nil
}

// UsersOptions describes a list of the accounts that hold a hashtag.
type UsersOptions struct {
	// Limit is the number of accounts the list holds.
	Limit int
	// Offset is the number of accounts the list skips.
	Offset int
	// Sort names the column the list is ordered by.
	Sort string
	// Alive keeps only the accounts that were active lately.
	Alive bool
	// Origin names the instance the accounts live in.
	Origin string
}

// Users returns the accounts that hold a hashtag in their profile.
//
// The rules are the ones of the upstream hashtags/users endpoint.
func (s *Service) Users(ctx context.Context, tag string, opts UsersOptions) ([]*sqlc.User, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}

	// The order of the list is one of three counts, and each of them is
	// ordered in the two ways: the sort of the caller names the count and
	// the way of it, and every way is a query of its own.
	rows, err := s.users(ctx, tag, opts, limit)
	if err != nil {
		return nil, fmt.Errorf("hashtag: read the accounts of the hashtag: %w", err)
	}

	out := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// Trend returns the hashtags the instance talks about.
//
// The rules are the ones of the upstream hashtags/trend endpoint.
func (s *Service) Trend(_ context.Context) ([]any, error) {
	ranking := s.featured.Hashtags(10)
	if len(ranking) == 0 {
		return []any{}, nil
	}

	charts := Charts(ranking, 20)

	out := []any{}
	for _, tag := range ranking {
		chart := charts[tag]
		usersCount := 0
		for _, count := range chart {
			if count > usersCount {
				usersCount = count
			}
		}
		out = append(out, map[string]any{
			"tag":        tag,
			"chart":      chart,
			"usersCount": usersCount,
		})
	}
	return out, nil
}

// rank lets a hashtag join the ranking of the instance.
//
// The rules are the ones of the upstream HashtagService.updateHashtagsRanking:
// an account is counted once for a hashtag within the hour, and the chart of
// the hashtag counts it once per window of ten minutes.
func (s *Service) rank(_ context.Context, userID, tag string, rules rankingRules) {
	if rules.blocks(tag) {
		return
	}

	now := time.Now()

	charts.mu.Lock()
	client := charts.client
	charts.mu.Unlock()

	// The account is counted once for the hashtag within the hour: the
	// upstream backend asks the set of Redis (`hashtagUsers:${hashtag}`,
	// an hour of life) and writes nothing when the account is in it.
	if client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
		defer cancel()

		seen, err := client.SIsMember(ctx, "hashtagUsers:"+tag, userID).Result()
		if err == nil {
			if seen {
				return
			}

			s.featured.UpdateHashtagsRanking(tag, 1)

			pipe := client.Pipeline()
			pipe.PFAdd(ctx, "hashtagUsers:"+tag+":"+windowOf(now), userID)
			pipe.ExpireNX(ctx, "hashtagUsers:"+tag+":"+windowOf(now), 3*24*time.Hour)
			pipe.SAdd(ctx, "hashtagUsers:"+tag, userID)
			pipe.ExpireNX(ctx, "hashtagUsers:"+tag, time.Hour)
			_, _ = pipe.Exec(ctx)
			return
		}
		// The Redis of the instance is out of reach: the charts fall back
		// to the process, the way an instance without Redis does.
	}

	charts.mu.Lock()
	defer charts.mu.Unlock()

	seen, ok := charts.local.seen[tag]
	if !ok {
		seen = map[string]time.Time{}
		charts.local.seen[tag] = seen
	}
	if moment, ok := seen[userID]; ok && now.Sub(moment) < seenWindow {
		return
	}
	seen[userID] = now

	s.featured.UpdateHashtagsRanking(tag, 1)

	// The chart of the hashtag counts the account in its window.
	key := tag + ":" + windowOf(now)
	window, ok := charts.local.counts[key]
	if !ok {
		window = map[string]struct{}{}
		charts.local.counts[key] = window
	}
	window[userID] = struct{}{}
}

// rankingRules holds the rules that tell whether a hashtag may join the
// ranking of the instance.
//
// The rules are the ones of the upstream HashtagService.updateHashtagsRanking:
// a hashtag that the instance hides and a hashtag that holds a sensitive word
// of the instance never join the ranking.
type rankingRules struct {
	// hidden holds the tags the instance hides.
	hidden map[string]struct{}
	// sensitiveWords holds the words that turn a note into a note that is
	// only visible to the followers of its author.
	sensitiveWords []string
}

// blocks reports whether the hashtag may not join the ranking.
//
// The rules are the ones of the upstream HashtagService.updateHashtagsRanking,
// which compares a hashtag with the hidden tags of the instance and looks for
// the sensitive words of the instance in it.
func (r rankingRules) blocks(tag string) bool {
	if _, ok := r.hidden[tag]; ok {
		return true
	}
	return keyword.Included(tag, r.sensitiveWords)
}

// loadRankingRules reads the rules of the ranking of the instance.
//
// The upstream backend keeps the settings of the instance in the memory, so
// that it does not read them for every hashtag. This port reads them from the
// database, once for the hashtags of one note.
func (s *Service) loadRankingRules(ctx context.Context) (rankingRules, error) {
	m, err := meta.Load(ctx, s.pool)
	if err != nil {
		return rankingRules{}, fmt.Errorf("hashtag: read the settings: %w", err)
	}

	return rankingRules{
		hidden:         hiddenTags(m.HiddenTags),
		sensitiveWords: m.SensitiveWords,
	}, nil
}

// hiddenTags renders the tags the instance hides the way the ranking compares
// them.
//
// The rules are the ones of the upstream HashtagService.updateHashtagsRanking,
// which normalises every hidden tag before it compares it with a hashtag.
func hiddenTags(tags []string) map[string]struct{} {
	out := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		out[mfm.NormalizeTag(tag)] = struct{}{}
	}
	return out
}

// charts holds the charts of the hashtags in the Redis of the instance.
//
// The upstream backend keeps them there too: the account that a hashtag has
// seen lives in a set for an hour, and the count of a window lives in a
// HyperLogLog for three days (HashtagService.updateHashtagsRanking). The keys
// carry no prefix, because the keys of the upstream backend carry none either,
// and an instance of the port may share the Redis with the upstream backend of
// the same data.
//
// An instance that names no Redis keeps them in the process, which is the
// fallback every part of the port uses.
var charts = struct {
	mu     sync.Mutex
	client redis.UniversalClient
	local  struct {
		seen   map[string]map[string]time.Time
		counts map[string]map[string]struct{}
	}
}{
	local: struct {
		seen   map[string]map[string]time.Time
		counts map[string]map[string]struct{}
	}{
		seen:   map[string]map[string]time.Time{},
		counts: map[string]map[string]struct{}{},
	},
}

// SetChartRedis hands the charts the Redis of the instance.
//
// It is called once at the start up, next to the other stores that move into
// the Redis of the instance.
func SetChartRedis(client redis.UniversalClient) {
	charts.mu.Lock()
	defer charts.mu.Unlock()
	charts.client = client
}

// Chart returns the chart of a hashtag.
//
// The rules are the ones of the upstream HashtagService.getChart: the count of
// every window of ten minutes is a HyperLogLog of Redis (`hashtagUsers:
// ${hashtag}:${window}`, three days of life), and the chart reads it back. An
// instance that names no Redis reads the maps of the process.
func Chart(tag string, length int) []int {
	charts.mu.Lock()
	client := charts.client
	charts.mu.Unlock()

	out := make([]int, 0, length)
	now := time.Now()

	if client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
		defer cancel()

		pipe := client.Pipeline()
		cmds := make([]*redis.IntCmd, 0, length)
		for i := 0; i < length; i++ {
			moment := now.Add(-time.Duration(i) * chartWindow)
			cmds = append(cmds, pipe.PFCount(ctx, "hashtagUsers:"+tag+":"+windowOf(moment)))
		}
		if _, err := pipe.Exec(ctx); err == nil {
			for _, cmd := range cmds {
				out = append(out, int(cmd.Val()))
			}
			return out
		}
		// The Redis of the instance is out of reach: the chart falls back
		// to the process, the way an instance without Redis does.
	}

	charts.mu.Lock()
	defer charts.mu.Unlock()

	for i := 0; i < length; i++ {
		moment := now.Add(-time.Duration(i) * chartWindow)
		key := tag + ":" + windowOf(moment)
		out = append(out, len(charts.local.counts[key]))
	}
	return out
}

// Charts returns the charts of the hashtags.
//
// The rules are the ones of the upstream HashtagService.getCharts.
func Charts(tags []string, length int) map[string][]int {
	out := map[string][]int{}
	for _, tag := range tags {
		out[tag] = Chart(tag, length)
	}
	return out
}

// windowOf returns the name of the window of the chart a moment falls into.
func windowOf(moment time.Time) string {
	moment = moment.UTC().Truncate(chartWindow)
	return moment.Format("200601021504")
}

// likeEscape takes the wildcards of a pattern of a search off a word.
//
// The rules are the ones of the upstream sqlLikeEscape.
func likeEscape(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(value)
}
