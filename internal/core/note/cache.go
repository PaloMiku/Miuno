/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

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
	// timelineCacheNamespace is the namespace of the timeline page
	// candidates, shared with the timeline service.
	timelineCacheNamespace = "timeline"
	// cacheRevisionTTL is how long one node reuses a revision read before
	// asking the database again.
	cacheRevisionTTL = time.Second
)

// WithCache returns the service that keeps its historical user timeline
// pages in the given cache and reads the performance settings from the given
// source.
func (s *Service) WithCache(cache *perfcache.Manager, settings func() perfconfig.Settings) *Service {
	s.cache = cache
	s.settings = settings
	return s
}

// userNotesCacheKey is the canonical form of everything a cached user notes
// page depends on.
type userNotesCacheKey struct {
	Kind             string   `json:"kind"`
	NoteRevision     int64    `json:"noteRevision"`
	RelationRevision int64    `json:"relationRevision"`
	UserID           string   `json:"userId"`
	MeID             string   `json:"meId"`
	VisitorNone      bool     `json:"visitorNone"`
	VisitorLocal     bool     `json:"visitorLocal"`
	MutedChannels    []string `json:"mutedChannels,omitempty"`
	WithChannelNotes bool     `json:"withChannelNotes,omitempty"`
	IsSelf           bool     `json:"isSelf,omitempty"`
	WithFiles        bool     `json:"withFiles,omitempty"`
	WithRenotes      bool     `json:"withRenotes,omitempty"`
	HasSince         bool     `json:"hasSince,omitempty"`
	SinceID          string   `json:"sinceId,omitempty"`
	HasUntil         bool     `json:"hasUntil,omitempty"`
	UntilID          string   `json:"untilId,omitempty"`
	Ascending        bool     `json:"ascending,omitempty"`
	Limit            int32    `json:"limit"`
}

func userNotesKey(userID string, params sqlc.NoteUserNotesParams) userNotesCacheKey {
	key := userNotesCacheKey{
		Kind:             "user_notes",
		UserID:           userID,
		VisitorNone:      params.VisitorNone,
		VisitorLocal:     params.VisitorLocal,
		MutedChannels:    sortedStrings(params.MutedChannels),
		WithChannelNotes: params.WithChannelNotes,
		IsSelf:           params.IsSelf,
		WithFiles:        params.WithFiles,
		WithRenotes:      params.WithRenotes,
		Ascending:        params.Ascending,
		Limit:            params.Limit,
	}
	if params.MeID != nil {
		key.MeID = *params.MeID
	}
	if params.SinceID != nil {
		key.HasSince = true
		key.SinceID = *params.SinceID
	}
	if params.UntilID != nil {
		key.HasUntil = true
		key.UntilID = *params.UntilID
	}
	return key
}

func sortedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

// readCachedUserNotes serves a historical page of a user from cached
// candidate identifiers, revalidating every identifier against the current
// visibility and relationship rules before it answers.
//
// A missing entry, an incomplete revalidation or any cache failure runs the
// original statement. A page without an upper cursor is not cached because a
// new note would not change the revision of the cache.
func (s *Service) readCachedUserNotes(
	ctx context.Context,
	userID string,
	params sqlc.NoteUserNotesParams,
	loader func() ([]sqlc.Note, error),
) ([]sqlc.Note, error) {
	if params.UntilID == nil || s.cache == nil || s.settings == nil {
		return loader()
	}
	settings := s.settings()
	if !settings.EnableFanoutTimeline ||
		(settings.PerLocalUserUserTimelineCacheMax <= 0 && settings.PerRemoteUserUserTimelineCacheMax <= 0) {
		return loader()
	}

	noteRevision, relationRevision, ok := s.cacheRevisions(ctx)
	if !ok {
		return loader()
	}

	key := userNotesKey(userID, params)
	key.NoteRevision = noteRevision
	key.RelationRevision = relationRevision
	encoded, err := json.Marshal(key)
	if err != nil {
		return loader()
	}
	digest := sha256.Sum256(encoded)
	cacheKey := hex.EncodeToString(digest[:])

	raw, hit, err := s.cache.Get(ctx, timelineCacheNamespace, cacheKey, validateNoteIDs)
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
				Kind:                  "user_notes",
				MeID:                  params.MeID,
				VisitorNone:           params.VisitorNone,
				VisitorLocal:          params.VisitorLocal,
				MutedChannels:         params.MutedChannels,
				TargetUserID:          userID,
				WithChannelNotes:      params.WithChannelNotes,
				IsSelf:                params.IsSelf,
				WithFiles:             params.WithFiles,
				WithRenotes:           params.WithRenotes,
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

func validateNoteIDs(raw []byte) bool {
	var ids []string
	return json.Unmarshal(raw, &ids) == nil
}

// cacheRevisions answers the two revision counters of the timeline cache.
// The answer is reused for a short moment so that a busy timeline reads the
// counters once rather than once per page. A failure leaves the caller to
// read the database.
func (s *Service) cacheRevisions(ctx context.Context) (noteRevision, relationRevision int64, ok bool) {
	s.revMu.Lock()
	if s.revOK && time.Since(s.revAt) < cacheRevisionTTL {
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
