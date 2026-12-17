/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package timeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	"github.com/PaloMiku/miuno/internal/core/perfcache"
	"github.com/PaloMiku/miuno/internal/core/perfconfig"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

const (
	// cacheNamespace is the namespace of the timeline page candidates.
	cacheNamespace = "timeline"
	// revisionTTL is how long one node reuses a revision read before asking
	// the database again.
	revisionTTL = time.Second
)

// WithCache returns the service that keeps its historical timeline pages in
// the given cache and reads the performance settings from the given source.
func (s *Service) WithCache(cache *perfcache.Manager, settings func() perfconfig.Settings) *Service {
	s.cache = cache
	s.settings = settings
	return s
}

// timelineCacheKey is the canonical form of everything a cached page depends
// on. Slices are sorted so that the same set of relations has one key.
type timelineCacheKey struct {
	Kind                  string   `json:"kind"`
	NoteRevision          int64    `json:"noteRevision"`
	RelationRevision      int64    `json:"relationRevision"`
	MeID                  string   `json:"meId"`
	VisitorNone           bool     `json:"visitorNone"`
	VisitorLocal          bool     `json:"visitorLocal"`
	FollowedChannels      []string `json:"followedChannels,omitempty"`
	MeOrFollowees         []string `json:"meOrFollowees,omitempty"`
	MutedChannels         []string `json:"mutedChannels,omitempty"`
	TargetUserID          string   `json:"targetUserId,omitempty"`
	TargetListID          string   `json:"targetListId,omitempty"`
	TargetChannelID       string   `json:"targetChannelId,omitempty"`
	HasHashtag            bool     `json:"hasHashtag,omitempty"`
	Hashtag               string   `json:"hashtag,omitempty"`
	WithReplies           bool     `json:"withReplies,omitempty"`
	OnlyPinned            bool     `json:"onlyPinned,omitempty"`
	WithFiles             bool     `json:"withFiles,omitempty"`
	IncludeMyRenotes      bool     `json:"includeMyRenotes,omitempty"`
	IncludeRenotedMyNotes bool     `json:"includeRenotedMyNotes,omitempty"`
	IncludeLocalRenotes   bool     `json:"includeLocalRenotes,omitempty"`
	CheckWithRenotes      bool     `json:"checkWithRenotes,omitempty"`
	WithRenotes           bool     `json:"withRenotes,omitempty"`
	HasSince              bool     `json:"hasSince,omitempty"`
	SinceID               string   `json:"sinceId,omitempty"`
	HasUntil              bool     `json:"hasUntil,omitempty"`
	UntilID               string   `json:"untilId,omitempty"`
	Ascending             bool     `json:"ascending,omitempty"`
	Limit                 int      `json:"limit"`
}

func timelineKey(kind string, params sqlc.TimelineNotesOfIDsParams, since, until *string, ascending bool, limit int) timelineCacheKey {
	key := timelineCacheKey{
		Kind:                  kind,
		VisitorNone:           params.VisitorNone,
		VisitorLocal:          params.VisitorLocal,
		FollowedChannels:      sortedCopy(params.FollowedChannels),
		MeOrFollowees:         sortedCopy(params.MeOrFollowees),
		MutedChannels:         sortedCopy(params.MutedChannels),
		TargetUserID:          params.TargetUserID,
		TargetListID:          params.TargetListID,
		TargetChannelID:       params.TargetChannelID,
		WithReplies:           params.WithReplies,
		OnlyPinned:            params.OnlyPinned,
		WithFiles:             params.WithFiles,
		IncludeMyRenotes:      params.IncludeMyRenotes,
		IncludeRenotedMyNotes: params.IncludeRenotedMyNotes,
		IncludeLocalRenotes:   params.IncludeLocalRenotes,
		CheckWithRenotes:      params.CheckWithRenotes,
		WithRenotes:           params.WithRenotes,
		Ascending:             ascending,
		Limit:                 limit,
	}
	if params.MeID != nil {
		key.MeID = *params.MeID
	}
	if params.Hashtag != nil {
		key.HasHashtag = true
		key.Hashtag = *params.Hashtag
	}
	if since != nil {
		key.HasSince = true
		key.SinceID = *since
	}
	if until != nil {
		key.HasUntil = true
		key.UntilID = *until
	}
	return key
}

func sortedCopy(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

// readCachedTimeline serves a historical page from cached candidate
// identifiers, revalidating every identifier against the current visibility
// and relationship rules before it answers.
//
// A missing entry, an incomplete revalidation or any cache failure runs the
// original statement. A page without an upper cursor is not cached because
// a new note would not change the revision of the cache.
func (s *Service) readCachedTimeline(
	ctx context.Context,
	kind string,
	bounded bool,
	cacheable bool,
	gate func(perfconfig.Settings) bool,
	since, until *string,
	ascending bool,
	limit int,
	params sqlc.TimelineNotesOfIDsParams,
	loader func() ([]sqlc.Note, error),
) ([]sqlc.Note, error) {
	if !cacheable || !bounded || s.cache == nil || s.settings == nil {
		return loader()
	}
	settings := s.settings()
	if !settings.EnableFanoutTimeline || gate == nil || !gate(settings) {
		return loader()
	}

	noteRevision, relationRevision, ok := s.cacheRevisions(ctx)
	if !ok {
		return loader()
	}

	key := timelineKey(kind, params, since, until, ascending, limit)
	key.NoteRevision = noteRevision
	key.RelationRevision = relationRevision
	encoded, err := json.Marshal(key)
	if err != nil {
		return loader()
	}
	digest := sha256.Sum256(encoded)
	cacheKey := hex.EncodeToString(digest[:])

	raw, hit, err := s.cache.Get(ctx, cacheNamespace, cacheKey, validateCandidateIDs)
	if err != nil {
		return loader()
	}
	if hit {
		var ids []string
		if json.Unmarshal(raw, &ids) == nil {
			if len(ids) == 0 {
				return []sqlc.Note{}, nil
			}
			revalidate := params
			revalidate.IDs = ids
			rows, err := s.queries.TimelineNotesOfIDs(ctx, revalidate)
			if err != nil {
				return nil, err
			}
			if len(rows) == len(ids) {
				byID := make(map[string]sqlc.Note, len(rows))
				for _, row := range rows {
					byID[row.ID] = row
				}
				out := make([]sqlc.Note, 0, len(ids))
				seen := 0
				for _, id := range ids {
					row, found := byID[id]
					if !found {
						break
					}
					out = append(out, row)
					seen++
				}
				if seen == len(ids) {
					return out, nil
				}
			}
		}
	}

	rows, err := loader()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	_ = perfcache.PutJSON(ctx, s.cache, cacheNamespace, cacheKey, ids)
	return rows, nil
}

func validateCandidateIDs(raw []byte) bool {
	var ids []string
	return json.Unmarshal(raw, &ids) == nil
}

// cacheRevisions answers the two revision counters of the timeline cache.
// The answer is reused for a short moment so that a busy timeline reads the
// counters once rather than once per page. A failure leaves the caller to
// read the database.
func (s *Service) cacheRevisions(ctx context.Context) (noteRevision, relationRevision int64, ok bool) {
	s.revMu.Lock()
	if s.revOK && time.Since(s.revAt) < revisionTTL {
		noteRevision, relationRevision, ok = s.revNote, s.revRelation, true
		s.revMu.Unlock()
		return noteRevision, relationRevision, ok
	}
	s.revMu.Unlock()

	row, err := s.queries.PerfCacheRevision(ctx)
	if err != nil {
		s.revMu.Lock()
		s.revOK = false
		s.revMu.Unlock()
		return 0, 0, false
	}

	s.revMu.Lock()
	s.revNote = row.NoteRevision
	s.revRelation = row.RelationRevision
	s.revAt = time.Now()
	s.revOK = true
	s.revMu.Unlock()
	return row.NoteRevision, row.RelationRevision, true
}

func commonRevalidate(
	kind string,
	meID *string,
	visitorNone, visitorLocal bool,
	withFiles bool,
) sqlc.TimelineNotesOfIDsParams {
	return sqlc.TimelineNotesOfIDsParams{
		Kind:         kind,
		MeID:         meID,
		VisitorNone:  visitorNone,
		VisitorLocal: visitorLocal,
		WithFiles:    withFiles,
	}
}

func cacheGateHome(settings perfconfig.Settings) bool {
	return settings.PerUserHomeTimelineCacheMax > 0
}

func cacheGateUser(settings perfconfig.Settings) bool {
	return settings.PerLocalUserUserTimelineCacheMax > 0 || settings.PerRemoteUserUserTimelineCacheMax > 0
}

func cacheGateList(settings perfconfig.Settings) bool {
	return settings.PerUserListTimelineCacheMax > 0
}
