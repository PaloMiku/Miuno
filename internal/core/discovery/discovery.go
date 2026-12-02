/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package discovery reads the feed of the discovery of the instance.
//
// The upstream backend has no such feed: it answers the notes of the instance
// with the timelines, and the notes the instance highlights with the
// `notes/featured` endpoint. The port adds a feed that is read on its own, so
// that the client of the instance can offer one page of discovery that holds
// the notes of every view of it.
//
// The feed of the hot view is scored, and the score is a plain sum of the
// counts of the note and of the age of it, so that a reader of the code can
// tell why a note is in the feed:
//
//   - a reaction counts three, a renote counts two and a reply counts one,
//     because a reaction is the answer of a reader and a renote is the echo of
//     one;
//   - a note that carries a text of twenty characters or more, a file or a
//     poll counts one more, because a note that says nothing is not a note a
//     reader of the discovery reads;
//   - the age of the note divides the sum, in four windows of two hours,
//     twelve hours, two days and a week, so that a note that was written
//     yesterday stands next to a note that was written an hour ago, and a note
//     of last week does not stand next to either of them.
//
// The list of the feed is then thinned: an account holds at most two notes of
// the list, two notes of one account do not sit next to each other, and a note
// that repeats the text of another note of the same account is left out.
//
// The rules of the thinning do not depend on the place of the page, and this is
// what makes the pages of the feed follow one another without a gap. The rules
// are held to the whole of the notes the view reads, and the page of the
// caller is taken out of them afterwards. A rule that depends on the page
// throws a note away, and the note is then left out of every page that follows
// it, because the pages walk with the identifier of the oldest note of the
// page before them.
//
// An instance that holds few notes still shows a feed: the hot view falls back
// to the newest notes of the instance when the score has nothing to rank, and
// so does the view of the notes the instance highlights.
package discovery

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// View is the order the feed is read in.
type View string

const (
	// ViewFeatured is the view of the notes the instance highlights.
	ViewFeatured View = "featured"
	// ViewHot is the view of the notes the instance scores the hottest.
	ViewHot View = "hot"
	// ViewLatest is the view of the newest notes of the instance.
	ViewLatest View = "latest"
)

// Origin is the slice of the instance the feed is read from.
//
// The slice is named "combined", "local" and "remote", and it says where a
// note comes from and not where the instance stands: a remote note is a note
// that came from another instance, and the instance knows only the notes that
// came to it.
type Origin string

const (
	// OriginCombined holds the notes of this instance and the notes that came
	// from the other instances.
	OriginCombined Origin = "combined"
	// OriginLocal holds the notes of this instance.
	OriginLocal Origin = "local"
	// OriginRemote holds the notes that came from the other instances.
	OriginRemote Origin = "remote"
)

// Options describes a request for the feed of the discovery.
type Options struct {
	// View is the order the feed is read in.
	View View
	// Origin is the slice of the instance the feed is read from.
	Origin Origin
	// Limit is the number of notes the feed holds.
	Limit int
	// Offset is the number of notes the feed skips.
	//
	// The view of the newest notes walks with the identifier of the oldest
	// note of the page before it, and the view of the hot notes walks with an
	// offset, because the order of the hot notes is the order of their score
	// and not the order of their identifiers.
	Offset int
	// SinceID is the identifier of the newest note of the page before the one
	// that is asked for.
	SinceID *string
	// UntilID is the identifier of the oldest note of the page before the one
	// that is asked for.
	UntilID *string
	// Tag is the topic the feed is narrowed to.
	//
	// The topic is the name of a hashtag without the number sign, and the
	// feed holds the notes that carry it. A topic of nothing narrows the feed
	// to nothing, so that the feed of the whole of the instance is the one
	// that is asked for.
	Tag *string
}

// The windows of the age of the notes of the hot view.
//
// The weights are the ones of the score of the package, and the last window is
// the window of the ranking: a note that is older than it is not ranked. The
// view falls back to the newest notes of the instance when the ranking holds
// nothing, so that an instance that is quiet still shows a feed.
var hotWindows = []struct {
	age    time.Duration
	weight float64
}{
	{2 * time.Hour, 1},
	{12 * time.Hour, 0.45},
	{48 * time.Hour, 0.18},
	{7 * 24 * time.Hour, 0.06},
}

// The number of notes of one account that the feed holds.
const maxNotesPerAuthor = 2

// visitorFlags are the two settings of the instance that tell which notes a
// visitor reads.
//
// A visitor is a caller without an identifier, and the instance decides
// whether the visitors read the notes it holds and whether they read the
// notes that came from another instance as well.
type visitorFlags struct {
	// none says that the visitors read nothing.
	none bool
	// local says that the visitors read the notes of this instance only.
	local bool
}

// The number of candidates the hot view reads for every note it answers with.
//
// The thinned list throws notes away, so the view reads more notes than it
// answers with, and the number of the candidates is bounded so that a busy
// instance does not read the whole of its history for one page.
const hotCandidatesPerNote = 3

// The greatest number of candidates the hot view reads for one page.
const maxHotCandidates = 240

// The number of candidates the view of the newest notes reads for every note
// it answers with.
//
// The view reads the candidates of the whole of the feed and not the notes of
// the page, because the rules of the feed are held to the whole of them: the
// rules do not depend on the place of the page, so that the pages of the feed
// follow one another without a gap.
const latestCandidatesPerNote = 20

// The least number of candidates the view of the newest notes reads.
const minLatestCandidates = 100

// The greatest number of candidates the view of the newest notes reads.
const maxLatestCandidates = 1000

// Service reads the feed of the discovery of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	// featured holds the ranking of the notes the instance highlights.
	//
	// The service is handed in rather than built here, so that the feed and
	// the endpoint of the notes the instance highlights read one ranking and
	// not two.
	featured *featured.Service
}

// ServiceOption is a setting of the service of the discovery.
type ServiceOption func(*Service)

// WithFeatured makes the feed read the ranking of the instance through the
// given service.
func WithFeatured(service *featured.Service) ServiceOption {
	return func(s *Service) {
		if service != nil {
			s.featured = service
		}
	}
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{pool: pool, queries: queries, cfg: cfg}
	for _, opt := range opts {
		opt(s)
	}
	if s.featured == nil {
		s.featured = featured.NewService(pool, queries, cfg)
	}
	return s
}

// Notes returns the notes of the feed of the discovery.
//
// The notes are the ones the caller may see: the rules of the visibility, of
// the muted accounts and of the blocked accounts are the ones of the lists of
// notes of the upstream backend, and they are written in the SQL of the
// queries of the feed. The notes of an instance the instance does not federate
// with are left out as well.
func (s *Service) Notes(ctx context.Context, me *sqlc.User, opts Options) ([]*sqlc.Note, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	none, local, err := notequery.VisitorFlags(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	flags := visitorFlags{none: none, local: local}

	origin := originParam(opts.Origin)

	switch opts.View {
	case ViewFeatured:
		return s.featuredNotes(ctx, me, origin, flags, limit, opts.Offset, opts.Tag)
	case ViewHot:
		return s.hot(ctx, me, origin, flags, limit, opts.Offset, opts.Tag)
	case ViewLatest:
		return s.latest(ctx, me, origin, flags, limit, opts.SinceID, opts.UntilID, opts.Tag)
	default:
		return nil, fmt.Errorf("discovery: unknown view %q", opts.View)
	}
}

// featuredNotes returns the notes the instance highlights.
//
// The ranking of the instance holds the notes it chose, and the feed of it
// falls back to the hottest notes of the instance when the ranking holds
// nothing, so that an instance that has not highlighted a note yet still shows
// a feed of the notes it has.
func (s *Service) featuredNotes(
	ctx context.Context,
	me *sqlc.User,
	origin *string,
	flags visitorFlags,
	limit int,
	offset int,
	tag *string,
) ([]*sqlc.Note, error) {
	ranking := s.featured.GlobalNotes(100)
	if len(ranking) > 0 {
		rows, err := s.queries.DiscoveryNotesOfIDs(ctx, sqlc.DiscoveryNotesOfIDsParams{
			IDs:  ranking,
			MeID: notequery.MeID(me),
		})
		if err != nil {
			return nil, fmt.Errorf("discovery: read the notes the instance highlights: %w", err)
		}

		// The ranking of the instance is the order of the score of the notes,
		// and the query answers with the rows in the order of the database, so
		// the order of the ranking is restored here.
		byID := make(map[string]*sqlc.Note, len(rows))
		for i := range rows {
			byID[rows[i].ID] = &rows[i]
		}

		kept := make([]*sqlc.Note, 0, len(ranking))
		for _, id := range ranking {
			n, ok := byID[id]
			if !ok {
				continue
			}
			if !originAllows(origin, n) {
				continue
			}
			if !visibleForCaller(flags, me, n) {
				continue
			}
			if !carriesTag(n, tag) {
				continue
			}
			kept = append(kept, n)
		}

		allowed, err := s.allowedByHost(ctx, kept)
		if err != nil {
			return nil, err
		}

		items := diversify(itemsOfNotes(allowed), 0)
		return notesOf(separate(pageOf(items, offset, limit))), nil
	}
	return s.hot(ctx, me, origin, flags, limit, offset, tag)
}

// carriesTag reports whether the note carries the topic.
//
// The topic of nothing is carried by every note, so that the feed of the
// whole of the instance is the one that is asked for.
func carriesTag(n *sqlc.Note, tag *string) bool {
	if tag == nil || *tag == "" {
		return true
	}
	for _, t := range n.Tags {
		if t == *tag {
			return true
		}
	}
	return false
}

// originAllows reports whether the note is of the slice of the instance the
// caller asked for.
func originAllows(origin *string, n *sqlc.Note) bool {
	if origin == nil {
		return true
	}
	switch *origin {
	case "local":
		return n.UserHost == nil || *n.UserHost == ""
	case "remote":
		return n.UserHost != nil && *n.UserHost != ""
	default:
		return true
	}
}

// visibleForCaller reports whether the caller may read the note.
//
// A visitor reads the notes of the instance when the instance lets its
// visitors read them, and an account reads the notes that are visible to it.
func visibleForCaller(flags visitorFlags, me *sqlc.User, n *sqlc.Note) bool {
	if me != nil {
		return n.Visibility == "public" || n.Visibility == "home" || n.UserID == me.ID
	}
	if flags.none {
		return false
	}
	if flags.local && n.UserHost != nil && *n.UserHost != "" {
		return false
	}
	return n.Visibility == "public" || n.Visibility == "home"
}

// hot returns the notes the instance scores the hottest.
//
// The view reads more notes than it answers with, because the list of the
// answer is thinned, and the page the caller asked for is a part of the
// thinned list and not a part of the ranked one, so that the pages of the
// feed do not skip the notes the thinning left out.
func (s *Service) hot(
	ctx context.Context,
	me *sqlc.User,
	origin *string,
	flags visitorFlags,
	limit int,
	offset int,
	tag *string,
) ([]*sqlc.Note, error) {
	now := time.Now()

	candidates := (offset + limit) * hotCandidatesPerNote
	if candidates > maxHotCandidates {
		candidates = maxHotCandidates
	}

	params := sqlc.DiscoveryHotNotesParams{
		SinceID:      mid.AIDTimePrefix(now.Add(-hotWindows[len(hotWindows)-1].age)),
		Origin:       origin,
		MeID:         notequery.MeID(me),
		VisitorNone:  flags.none,
		VisitorLocal: flags.local,
		Tag:          tag,
		Limit:        int32(candidates),
	}

	for i, window := range hotWindows {
		bucket := mid.AIDTimePrefix(now.Add(-window.age))
		switch i {
		case 0:
			params.Bucket0, params.Weight0 = bucket, window.weight
		case 1:
			params.Bucket1, params.Weight1 = bucket, window.weight
		case 2:
			params.Bucket2, params.Weight2 = bucket, window.weight
		case 3:
			params.Bucket3, params.Weight3 = bucket, window.weight
		}
	}

	rows, err := s.queries.DiscoveryHotNotes(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("discovery: read the hottest notes: %w", err)
	}

	notes := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		notes = append(notes, &rows[i])
	}

	allowed, err := s.allowedByHost(ctx, notes)
	if err != nil {
		return nil, err
	}

	items := diversify(itemsOfNotes(allowed), 0)
	if len(items) == 0 {
		// The instance holds no note to rank: the window of the hot view
		// holds the notes of the last seven days, and an instance that has
		// not been written to for a while has none of them. The view falls
		// back to the newest notes of the instance, so that it is not empty.
		return s.latestByOffset(ctx, me, origin, flags, limit, offset, tag)
	}

	return notesOf(separate(pageOf(items, offset, limit))), nil
}

// latest returns the newest notes of the instance.
//
// The view reads the candidates of the whole of the feed, holds them to the
// rules of the feed, and takes the page of the caller out of them. The rules
// do not depend on the place of the page, so the pages of the feed follow one
// another without a gap: a note that the rules left out is left out of the
// whole of the feed and not of the page that was read.
func (s *Service) latest(
	ctx context.Context,
	me *sqlc.User,
	origin *string,
	flags visitorFlags,
	limit int,
	sinceID *string,
	untilID *string,
	tag *string,
) ([]*sqlc.Note, error) {
	kept, err := s.candidates(ctx, me, origin, flags, limit*latestCandidatesPerNote, tag)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(kept))
	for _, it := range kept {
		ids = append(ids, it.id)
	}
	if len(ids) == 0 {
		return nil, nil
	}

	page, err := s.queries.DiscoveryPageOfIDs(ctx, sqlc.DiscoveryPageOfIDsParams{
		IDs:     ids,
		SinceID: sinceID,
		UntilID: untilID,
		Limit:   int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("discovery: read the page of the newest notes: %w", err)
	}

	notes := make([]*sqlc.Note, 0, len(page))
	for i := range page {
		notes = append(notes, &page[i])
	}

	return notesOf(separate(itemsOfNotes(notes))), nil
}

// latestByOffset returns a page of the newest notes of the instance, taken by
// the place of the page.
//
// The views that the instance ranks walk their pages with an offset, and their
// fallback to the newest notes of the instance walks with it as well, so that
// the pages of the view follow one another.
func (s *Service) latestByOffset(
	ctx context.Context,
	me *sqlc.User,
	origin *string,
	flags visitorFlags,
	limit int,
	offset int,
	tag *string,
) ([]*sqlc.Note, error) {
	kept, err := s.candidates(ctx, me, origin, flags, (offset+limit)*latestCandidatesPerNote, tag)
	if err != nil {
		return nil, err
	}

	paged := pageOf(kept, offset, limit)
	if len(paged) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(paged))
	for _, it := range paged {
		ids = append(ids, it.id)
	}

	rows, err := s.queries.DiscoveryNotesOfIDs(ctx, sqlc.DiscoveryNotesOfIDsParams{
		IDs:  ids,
		MeID: notequery.MeID(me),
	})
	if err != nil {
		return nil, fmt.Errorf("discovery: read the page of the newest notes: %w", err)
	}

	byID := make(map[string]*sqlc.Note, len(rows))
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}

	notes := make([]*sqlc.Note, 0, len(paged))
	for _, it := range paged {
		if n, ok := byID[it.id]; ok {
			notes = append(notes, n)
		}
	}

	return notesOf(separate(itemsOfNotes(notes))), nil
}

// candidates returns the notes of the feed that the caller may see, held to
// the rules of the feed.
//
// The candidates are the notes of the whole of the feed and not the notes of
// a page, because the rules of the feed are held to the whole of them: the
// rules do not depend on the place of the page, so that the pages of the feed
// follow one another without a gap.
func (s *Service) candidates(
	ctx context.Context,
	me *sqlc.User,
	origin *string,
	flags visitorFlags,
	count int,
	tag *string,
) ([]item, error) {
	if count < minLatestCandidates {
		count = minLatestCandidates
	}
	if count > maxLatestCandidates {
		count = maxLatestCandidates
	}

	rows, err := s.queries.DiscoveryLatestCandidates(ctx, sqlc.DiscoveryLatestCandidatesParams{
		Origin:       origin,
		MeID:         notequery.MeID(me),
		VisitorNone:  flags.none,
		VisitorLocal: flags.local,
		Tag:          tag,
		Candidates:   int32(count),
	})
	if err != nil {
		return nil, fmt.Errorf("discovery: read the candidates of the newest notes: %w", err)
	}

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, fmt.Errorf("discovery: read the settings of the instance: %w", err)
	}

	items := make([]item, 0, len(rows))
	for i := range rows {
		host := rows[i].UserHost
		if host != nil && *host != "" && !instance.AllowsHost(*host) {
			continue
		}
		items = append(items, item{
			id:     rows[i].ID,
			userID: rows[i].UserID,
			text:   rows[i].TextKey,
		})
	}

	return diversify(items, 0), nil
}

// allowedByHost leaves out the notes of an instance the instance does not
// federate with.
//
// The rule does not depend on the place of the page, so that the pages of the
// feed hold the same notes wherever the page is taken.
func (s *Service) allowedByHost(ctx context.Context, notes []*sqlc.Note) ([]*sqlc.Note, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, fmt.Errorf("discovery: read the settings of the instance: %w", err)
	}

	allowed := make([]*sqlc.Note, 0, len(notes))
	for _, n := range notes {
		if n.UserHost != nil && *n.UserHost != "" && !instance.AllowsHost(*n.UserHost) {
			continue
		}
		allowed = append(allowed, n)
	}

	return allowed, nil
}

// item is what the rules of the feed need to know of a note.
type item struct {
	// id is the identifier of the note.
	id string
	// userID is the identifier of the account that wrote the note.
	userID string
	// text is the key of the text of the note.
	//
	// The key is the text itself for the notes the service holds, and a
	// digest of it for the candidates it reads, because the rule needs to
	// know whether two notes of one account carry the same text and not the
	// text itself.
	text string
	// note is the note itself, and it is empty for a candidate that was read
	// without the body of the note.
	note *sqlc.Note
}

// diversify holds the notes of a list to the rules of the feed.
//
// An account holds at most two notes of the list, and a note that repeats the
// text of another note of the same account is left out.
//
// The rules do not depend on the place of the list in the feed: they are held
// to the whole of the list, so that the pages of the feed follow one another
// without a gap.
//
// A limit of zero or less holds every note that survives the rules, and a
// limit of ten or more holds the first notes of the list that survive them.
func diversify(items []item, limit int) []item {
	seen := map[string]struct{}{}
	counts := map[string]int{}
	kept := make([]item, 0, len(items))

	for _, it := range items {
		if limit > 0 && len(kept) >= limit {
			break
		}
		key := it.userID + "\x00" + it.text
		if _, ok := seen[key]; ok {
			continue
		}
		if counts[it.userID] >= maxNotesPerAuthor {
			continue
		}
		seen[key] = struct{}{}
		counts[it.userID]++
		kept = append(kept, it)
	}

	return kept
}

// separate moves a note that follows a note of the same author behind a note
// of another author, so that the list of the discovery does not read as the
// feed of one account.
//
// The order of the list is changed and not its members, so that the page of
// the feed that is read does not change with it.
func separate(items []item) []item {
	if len(items) < 2 {
		return items
	}

	remaining := make([]item, len(items))
	copy(remaining, items)

	out := make([]item, 0, len(items))
	for len(remaining) > 0 {
		pick := 0
		if len(out) > 0 {
			last := out[len(out)-1].userID
			for i, n := range remaining {
				if n.userID != last {
					pick = i
					break
				}
			}
		}
		out = append(out, remaining[pick])
		remaining = append(remaining[:pick], remaining[pick+1:]...)
	}
	return out
}

// itemsOfNotes reads the notes the rules of the feed need.
func itemsOfNotes(notes []*sqlc.Note) []item {
	items := make([]item, 0, len(notes))
	for _, n := range notes {
		if n == nil {
			continue
		}
		items = append(items, item{
			id:     n.ID,
			userID: n.UserID,
			text:   textOf(n),
			note:   n,
		})
	}
	return items
}

// notesOf returns the notes of a list of items.
func notesOf(items []item) []*sqlc.Note {
	notes := make([]*sqlc.Note, 0, len(items))
	for _, it := range items {
		if it.note == nil {
			continue
		}
		notes = append(notes, it.note)
	}
	return notes
}

// pageOf returns the part of a list that the caller asked for.
//
// A page that begins after the end of the list is an empty list, and not an
// error: the caller walks through the pages of a feed that ends.
func pageOf(items []item, offset, limit int) []item {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return nil
	}
	end := offset + limit
	if limit <= 0 || end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

// textOf renders the text of a note, so that two notes of one account that
// carry the same text are held to be the same note.
func textOf(n *sqlc.Note) string {
	if n == nil || n.Text == nil {
		return ""
	}
	return *n.Text
}

// originParam renders the slice of the instance as the parameter of the
// queries of the feed.
//
// The slice that holds both the notes of this instance and the notes that
// came to it is written as nothing, so that the queries do not filter at all.
func originParam(origin Origin) *string {
	switch origin {
	case OriginLocal:
		value := "local"
		return &value
	case OriginRemote:
		value := "remote"
		return &value
	default:
		return nil
	}
}
