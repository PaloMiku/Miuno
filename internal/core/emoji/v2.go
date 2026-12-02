/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// FetchQuery holds the filters of a list of the custom emojis.
//
// The rules are the ones of the upstream CustomEmojiService.fetchEmojis.
//
// The upstream backend names the original address of the emoji in its query as
// well, and never uses it. The port leaves it out as well.
type FetchQuery struct {
	// UpdatedAtFrom keeps the emojis that changed at or after that day.
	UpdatedAtFrom *string
	// UpdatedAtTo keeps the emojis that changed at or before that day.
	UpdatedAtTo *string
	// Name keeps the emojis whose name holds one of the words.
	Name *string
	// Host keeps the emojis of the instances whose name holds one of the
	// words.
	Host *string
	// URI keeps the emojis whose address holds one of the words.
	URI *string
	// PublicURL keeps the emojis whose address holds one of the words.
	PublicURL *string
	// Type keeps the emojis whose kind holds one of the words.
	Type *string
	// Aliases keeps the emojis that have one of the words as an alias.
	Aliases *string
	// Category keeps the emojis whose category holds one of the words.
	Category *string
	// License keeps the emojis whose license holds one of the words.
	License *string
	// IsSensitive keeps the emojis that are sensitive, or the ones that are
	// not.
	IsSensitive *bool
	// LocalOnly keeps the emojis that stay on this instance, or the ones that
	// do not.
	LocalOnly *bool
	// HostType tells which instances the emojis come from.
	//
	// It is "local", "remote" or "all".
	HostType string
	// RoleIDs keeps the emojis that one of these roles may use.
	RoleIDs []string
}

// FetchOptions describes a list of the custom emojis.
type FetchOptions struct {
	// Query holds the filters of the list.
	Query *FetchQuery
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
	// Limit is the number of emojis the list holds.
	Limit int
	// Page is the page of the list the caller wants.
	Page int
	// SortKeys tells how the list is ordered.
	//
	// A key that starts with a plus is ordered upwards, and a key that starts
	// with a minus is ordered downwards.
	SortKeys []string
}

// FetchResult holds the answer of a list of the custom emojis.
type FetchResult struct {
	// Emojis holds the emojis of the page.
	Emojis []*Detailed
	// Count is the number of emojis of the page.
	//
	// It is the number of all of them when the list holds no more than the
	// limit.
	Count int
	// AllCount is the number of all of the emojis that match.
	AllCount int
	// AllPages is the number of the pages of the list.
	AllPages int
}

// Fetch returns a page of the custom emojis of the instance.
//
// The rules are the ones of the upstream CustomEmojiService.fetchEmojis: the
// filters of the query are applied by the database, the list is ordered by the
// keys of the caller, and the answer tells how many emojis there are.
func (s *Service) Fetch(ctx context.Context, opts FetchOptions) (*FetchResult, error) {
	filter, err := filterOf(opts)
	if err != nil {
		return nil, err
	}

	// The number of all of the emojis that match.
	allCount, err := s.queries.EmojiFilterCount(ctx, filter.countParams())
	if err != nil {
		return nil, fmt.Errorf("emoji: count the emojis: %w", err)
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	offset := int64(0)
	if opts.Page > 0 {
		offset = int64(limit * (opts.Page - 1))
	}

	// The page of the list.
	params := filter.listParams()
	params.Sort1, params.Sort2, params.Sort3 = sortKeysOf(opts.SortKeys)
	params.PageLimit = int64(limit)
	params.PageOffset = offset

	rows, err := s.queries.EmojiFilterList(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emojis: %w", err)
	}

	emojis := make([]*Detailed, 0, len(rows))
	for _, row := range rows {
		emojis = append(emojis, detailedOf(row))
	}

	// The upstream backend tells the number of the page when the list holds
	// more emojis than the limit, and the number of all of them otherwise.
	countOfPage := int(allCount)
	if allCount > int64(limit) {
		countOfPage = len(emojis)
	}

	return &FetchResult{
		Emojis:   emojis,
		Count:    countOfPage,
		AllCount: int(allCount),
		AllPages: int((allCount + int64(limit) - 1) / int64(limit)),
	}, nil
}

// filterValues holds the filters of a list, in the form the compiled queries
// read.
type filterValues struct {
	updatedAtFrom pgtype.Date
	updatedAtTo   pgtype.Date
	names         []string
	hostLocal     bool
	hostRemote    bool
	hosts         []string
	uris          []string
	publicURLs    []string
	types         []string
	aliases       []string
	categories    []string
	licenses      []string
	isSensitive   *bool
	localOnly     *bool
	roleIDs       []string
	sinceID       *string
	untilID       *string
}

// filterOf reads the filters of the list.
//
// A text filter that holds no word keeps no emoji, which is the rule of the
// upstream multipleWordsToQuery. The aliases are the exception: a caller that
// names an empty text names no alias at all.
func filterOf(opts FetchOptions) (*filterValues, error) {
	f := &filterValues{sinceID: opts.SinceID, untilID: opts.UntilID}

	q := opts.Query
	if q == nil {
		return f, nil
	}

	if q.UpdatedAtFrom != nil {
		day, err := dateOf(*q.UpdatedAtFrom)
		if err != nil {
			return nil, fmt.Errorf("emoji: read the day of the filter: %w", err)
		}
		f.updatedAtFrom = day
	}
	if q.UpdatedAtTo != nil {
		day, err := dateOf(*q.UpdatedAtTo)
		if err != nil {
			return nil, fmt.Errorf("emoji: read the day of the filter: %w", err)
		}
		f.updatedAtTo = day
	}
	if q.Name != nil {
		// The upstream multipleWordsToQuery reads an empty text as no filter
		// rather than as a pattern that matches nothing.
		if values := words(*q.Name); len(values) > 0 {
			f.names = values
		}
	}

	// The upstream backend keeps the emojis of this instance when the caller
	// asks for the local ones, and the emojis of the other instances when it
	// asks for the remote ones.
	switch q.HostType {
	case "local":
		f.hostLocal = true
	case "remote":
		f.hostRemote = true
		if q.Host != nil {
			if values := words(*q.Host); len(values) > 0 {
				f.hosts = values
			}
		}
	}

	if q.URI != nil {
		if values := words(*q.URI); len(values) > 0 {
			f.uris = values
		}
	}
	if q.PublicURL != nil {
		if values := words(*q.PublicURL); len(values) > 0 {
			f.publicURLs = values
		}
	}
	if q.Type != nil {
		if values := words(*q.Type); len(values) > 0 {
			f.types = values
		}
	}
	if q.Aliases != nil {
		// The upstream backend leaves the aliases out of the query when the
		// text holds no word.
		if values := words(*q.Aliases); len(values) > 0 {
			f.aliases = values
		}
	}
	if q.Category != nil {
		if values := words(*q.Category); len(values) > 0 {
			f.categories = values
		}
	}
	if q.License != nil {
		if values := words(*q.License); len(values) > 0 {
			f.licenses = values
		}
	}
	f.isSensitive = q.IsSensitive
	f.localOnly = q.LocalOnly
	if len(q.RoleIDs) > 0 {
		f.roleIDs = q.RoleIDs
	}

	return f, nil
}

// countParams renders the filters in the form of the query that counts the
// emojis.
func (f *filterValues) countParams() sqlc.EmojiFilterCountParams {
	return sqlc.EmojiFilterCountParams{
		UpdatedAtFrom: f.updatedAtFrom,
		UpdatedAtTo:   f.updatedAtTo,
		Names:         f.names,
		HostLocal:     f.hostLocal,
		HostRemote:    f.hostRemote,
		Hosts:         f.hosts,
		URIs:          f.uris,
		PublicURLs:    f.publicURLs,
		Types:         f.types,
		Aliases:       f.aliases,
		Categories:    f.categories,
		Licenses:      f.licenses,
		IsSensitive:   f.isSensitive,
		LocalOnly:     f.localOnly,
		RoleIDs:       f.roleIDs,
		SinceID:       f.sinceID,
		UntilID:       f.untilID,
	}
}

// listParams renders the filters in the form of the query that reads the page.
func (f *filterValues) listParams() sqlc.EmojiFilterListParams {
	return sqlc.EmojiFilterListParams{
		UpdatedAtFrom: f.updatedAtFrom,
		UpdatedAtTo:   f.updatedAtTo,
		Names:         f.names,
		HostLocal:     f.hostLocal,
		HostRemote:    f.hostRemote,
		Hosts:         f.hosts,
		URIs:          f.uris,
		PublicURLs:    f.publicURLs,
		Types:         f.types,
		Aliases:       f.aliases,
		Categories:    f.categories,
		Licenses:      f.licenses,
		IsSensitive:   f.isSensitive,
		LocalOnly:     f.localOnly,
		RoleIDs:       f.roleIDs,
		SinceID:       f.sinceID,
		UntilID:       f.untilID,
	}
}

// dateOf reads the day of a filter.
//
// The clients send the day the way the database writes it.
func dateOf(text string) (pgtype.Date, error) {
	var day pgtype.Date
	if err := day.Scan(text); err != nil {
		return pgtype.Date{}, err
	}
	return day, nil
}

// sortKeysOf renders the keys of the caller in the three positions that the
// query reads.
//
// A key that does not name a column of the list is left out, and a list that
// names no key is ordered by the identifier, the newest emoji first.
func sortKeysOf(keys []string) (string, string, string) {
	positions := make([]string, 0, 3)
	for _, key := range keys {
		normalized, ok := normalizeSortKey(key)
		if !ok {
			continue
		}
		positions = append(positions, normalized)
		if len(positions) == 3 {
			break
		}
	}
	if len(positions) == 0 {
		return "-id", "", ""
	}
	for len(positions) < 3 {
		positions = append(positions, "")
	}
	return positions[0], positions[1], positions[2]
}

// sortKeyColumns holds the columns the list of the custom emojis may be
// ordered by.
//
// The keys are the ones of the upstream CustomEmojiService.fetchEmojis, which
// hands every key with a sign in front of the column to its query.
var sortKeyColumns = map[string]bool{
	"id":          true,
	"updatedAt":   true,
	"name":        true,
	"host":        true,
	"uri":         true,
	"publicUrl":   true,
	"type":        true,
	"aliases":     true,
	"category":    true,
	"license":     true,
	"isSensitive": true,
	"localOnly":   true,
	"roleIdsThatCanBeUsedThisEmojiAsReaction": true,
}

// normalizeSortKey reads the column and the direction of a sort key.
//
// The upstream backend names the direction with a sign in front of the
// column, and a key without a sign is ordered upwards.
func normalizeSortKey(key string) (string, bool) {
	direction := "+"
	var column string
	switch {
	case strings.HasPrefix(key, "-"):
		direction = "-"
		column = key[1:]
	default:
		column = strings.TrimPrefix(key, "+")
	}
	if !sortKeyColumns[column] {
		return "", false
	}
	return direction + column, true
}

// words splits a text into the words the upstream backend looks for.
//
// Every word is escaped and surrounded by the marks that make it match
// anywhere in the column.
func words(text string) []string {
	fields := strings.Fields(text)
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		out = append(out, "%"+likeEscape(field)+"%")
	}
	return out
}

// likeEscape escapes the marks that a pattern of the database holds a meaning
// in.
//
// The rules are the ones of the upstream sqlLikeEscape.
func likeEscape(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch r {
		case '\\', '%', '_':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// PackDetailedAdmin renders a custom emoji in the detailed form that the
// administration of the upstream backend returns.
//
// The rules are the ones of the upstream EmojiEntityService.packDetailedAdmin:
// the emoji holds every column of its row, and the roles that may use it are
// rendered as the roles themselves.
//
// A list of the emojis reads the roles of all of them at once with
// PackDetailedAdminPage: a page of a hundred emojis must not read the roles a
// hundred times.
func (s *Service) PackDetailedAdmin(ctx context.Context, e *Detailed) (map[string]any, error) {
	if e == nil {
		return nil, nil
	}

	roles, err := s.roles(ctx, e.RoleIDs)
	if err != nil {
		return nil, err
	}

	return packDetailedAdminOf(e, roles), nil
}

// PackDetailedAdminPage renders a page of custom emojis in the detailed form
// that the administration of the upstream backend returns.
//
// Every emoji of the page holds the same fields as with PackDetailedAdmin. The
// roles of the whole page are read with one query: the restriction of a page
// of emojis is not a reason to ask the database once per emoji.
func (s *Service) PackDetailedAdminPage(ctx context.Context, emojis []*Detailed) ([]any, error) {
	if len(emojis) == 0 {
		return []any{}, nil
	}

	ids := make([]string, 0, len(emojis))
	seen := make(map[string]struct{}, len(emojis))
	for _, e := range emojis {
		if e == nil {
			continue
		}
		for _, id := range e.RoleIDs {
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}

	// The rows are read once and ordered once. Every emoji then keeps the
	// roles it names in that order, which is the order a pack of that emoji
	// alone would have produced.
	var found []sqlc.EmojiRolesRow
	if len(ids) > 0 {
		rows, err := s.queries.EmojiRoles(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("emoji: read the roles: %w", err)
		}
		found = rows
	}
	sortRoles(found)

	out := make([]any, 0, len(emojis))
	for _, e := range emojis {
		if e == nil {
			out = append(out, nil)
			continue
		}
		roles := make([]any, 0, len(e.RoleIDs))
		for _, r := range found {
			if slices.Contains(e.RoleIDs, r.ID) {
				roles = append(roles, map[string]any{"id": r.ID, "name": r.Name})
			}
		}
		out = append(out, packDetailedAdminOf(e, roles))
	}
	return out, nil
}

// packDetailedAdminOf renders the fields of a custom emoji of the
// administration.
func packDetailedAdminOf(e *Detailed, roles []any) map[string]any {
	return map[string]any{
		"id":          e.ID,
		"updatedAt":   e.UpdatedAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"name":        e.Name,
		"host":        e.Host,
		"uri":         e.URI,
		"type":        e.Type,
		"aliases":     stringSlice(e.Aliases),
		"category":    e.Category,
		"publicUrl":   e.PublicURL,
		"originalUrl": e.OriginalURL,
		"license":     e.License,
		"localOnly":   e.LocalOnly,
		"isSensitive": e.IsSensitive,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": roles,
	}
}

// sortRoles orders the rows of the roles the way the upstream backend shows
// them.
//
// The rules are the ones of the upstream EmojiEntityService.packDetailedAdmin:
// the roles that come first are the ones that are shown first.
func sortRoles(found []sqlc.EmojiRolesRow) {
	sort.Slice(found, func(i, j int) bool {
		if found[i].DisplayOrder != found[j].DisplayOrder {
			return found[i].DisplayOrder > found[j].DisplayOrder
		}
		return found[i].ID < found[j].ID
	})
}

// roles returns the roles that may use a custom emoji as a reaction.
//
// The rules are the ones of the upstream EmojiEntityService.packDetailedAdmin:
// the roles that come first are the ones that are shown first.
func (s *Service) roles(ctx context.Context, ids []string) ([]any, error) {
	out := []any{}
	if len(ids) == 0 {
		return out, nil
	}

	found, err := s.queries.EmojiRoles(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("emoji: read the roles: %w", err)
	}
	sortRoles(found)

	for _, r := range found {
		out = append(out, map[string]any{"id": r.ID, "name": r.Name})
	}
	return out, nil
}
