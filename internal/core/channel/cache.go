/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package channel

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
	timelineCacheNamespace = "timeline"
	revisionTTL            = time.Second
)

// WithCache returns the service that keeps its historical channel pages in
// the given cache and reads the performance settings from the given source.
func (s *Service) WithCache(cache *perfcache.Manager, settings func() perfconfig.Settings) *Service {
	s.cache = cache
	s.settings = settings
	return s
}

func channelCacheEnabled(settings perfconfig.Settings) bool {
	return settings.PerUserHomeTimelineCacheMax > 0 ||
		settings.PerLocalUserUserTimelineCacheMax > 0 ||
		settings.PerRemoteUserUserTimelineCacheMax > 0 ||
		settings.PerUserListTimelineCacheMax > 0
}

type channelCacheKey struct {
	Kind             string   `json:"kind"`
	NoteRevision     int64    `json:"noteRevision"`
	RelationRevision int64    `json:"relationRevision"`
	MeID             string   `json:"meId"`
	VisitorNone      bool     `json:"visitorNone"`
	VisitorLocal     bool     `json:"visitorLocal"`
	MutedChannels    []string `json:"mutedChannels,omitempty"`
	TargetChannelID  string   `json:"targetChannelId"`
	HasHashtag       bool     `json:"hasHashtag,omitempty"`
	Hashtag          string   `json:"hashtag,omitempty"`
	WithFiles        bool     `json:"withFiles,omitempty"`
	HasSince         bool     `json:"hasSince,omitempty"`
	SinceID          string   `json:"sinceId,omitempty"`
	HasUntil         bool     `json:"hasUntil,omitempty"`
	UntilID          string   `json:"untilId,omitempty"`
	Ascending        bool     `json:"ascending,omitempty"`
	Limit            int      `json:"limit"`
}

func (s *Service) cachedTimeline(
	ctx context.Context,
	bounded bool,
	since, until *string,
	ascending bool,
	params sqlc.ChannelNotesParams,
	meID *string,
	visitorNone, visitorLocal bool,
	hashtag *string,
	muted []string,
	limit int,
) ([]sqlc.Note, error) {
	loader := func() ([]sqlc.Note, error) {
		return s.queries.ChannelNotes(ctx, params)
	}
	if !bounded || s.cache == nil || s.settings == nil {
		return loader()
	}
	settings := s.settings()
	if !settings.EnableFanoutTimeline || !channelCacheEnabled(settings) {
		return loader()
	}

	noteRevision, relationRevision, ok := s.cacheRevisions(ctx)
	if !ok {
		return loader()
	}

	key := channelCacheKey{
		Kind:             "channel",
		NoteRevision:     noteRevision,
		RelationRevision: relationRevision,
		VisitorNone:      visitorNone,
		VisitorLocal:     visitorLocal,
		MutedChannels:    sortedCopy(muted),
		TargetChannelID:  params.ChannelID,
		WithFiles:        params.WithFiles,
		Ascending:        ascending,
		Limit:            limit,
	}
	if meID != nil {
		key.MeID = *meID
	}
	if hashtag != nil {
		key.HasHashtag = true
		key.Hashtag = *hashtag
	}
	if since != nil {
		key.HasSince = true
		key.SinceID = *since
	}
	if until != nil {
		key.HasUntil = true
		key.UntilID = *until
	}
	encoded, err := json.Marshal(key)
	if err != nil {
		return loader()
	}
	digest := sha256.Sum256(encoded)
	cacheKey := hex.EncodeToString(digest[:])

	raw, hit, err := s.cache.Get(ctx, timelineCacheNamespace, cacheKey, validateChannelCandidateIDs)
	if err != nil {
		return loader()
	}
	if hit {
		var ids []string
		if json.Unmarshal(raw, &ids) == nil {
			if len(ids) == 0 {
				return []sqlc.Note{}, nil
			}
			revalidate := sqlc.TimelineNotesOfIDsParams{
				IDs:                   ids,
				Kind:                  "channel",
				MeID:                  meID,
				VisitorNone:           params.VisitorNone,
				VisitorLocal:          params.VisitorLocal,
				MutedChannels:         nonNilStrings(muted),
				TargetChannelID:       params.ChannelID,
				Hashtag:               hashtag,
				WithFiles:             params.WithFiles,
				IncludeMyRenotes:      true,
				IncludeRenotedMyNotes: true,
				IncludeLocalRenotes:   true,
			}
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
	_ = perfcache.PutJSON(ctx, s.cache, timelineCacheNamespace, cacheKey, ids)
	return rows, nil
}

func validateChannelCandidateIDs(raw []byte) bool {
	var ids []string
	return json.Unmarshal(raw, &ids) == nil
}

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

func sortedCopy(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
