/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package clip holds the clips of an account, the notes they collect and the
// clips an account marked as favorites.
//
// The upstream implementation lives in
// packages/backend/src/core/ClipService.ts and
// packages/backend/src/core/entities/ClipEntityService.ts. The feature was
// retired and its three tables with it, so the tables come back with
// migrations/0055 and the package starts from them.
//
// The package holds the rules and the tables; the limits of a role are read by
// the endpoint and handed in, because a service that reads the policies of an
// account would need the role domain, and the role domain reads the accounts.
package clip

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The errors a caller reacts to.
var (
	// ErrNoSuchClip is returned when the clip is not there, when it belongs
	// to another account, or when it is private and the caller is not its
	// owner.
	ErrNoSuchClip = errors.New("clip: the clip is not there")
	// ErrNoSuchNote is returned when the note is not there, or when the
	// clip does not hold it.
	ErrNoSuchNote = errors.New("clip: the note is not there")
	// ErrTooManyClips is returned when the account owns as many clips as its
	// role allows.
	ErrTooManyClips = errors.New("clip: the account owns as many clips as its role allows")
	// ErrTooManyClipNotes is returned when the clip holds as many notes as
	// the role of its owner allows.
	ErrTooManyClipNotes = errors.New("clip: the clip holds as many notes as the role allows")
	// ErrAlreadyClipped is returned when the clip holds the note already.
	ErrAlreadyClipped = errors.New("clip: the note is in the clip already")
	// ErrAlreadyFavorited is returned when the account marked the clip as a
	// favorite already.
	ErrAlreadyFavorited = errors.New("clip: the clip is a favorite already")
	// ErrNotFavorited is returned when the account has not marked the clip
	// as a favorite.
	ErrNotFavorited = errors.New("clip: the clip is not a favorite")
)

// The names of the constraints of the schema that a write reacts to.
const (
	// clipNoteUnique is the index over the note of a clip, which refuses the
	// same note twice in one clip.
	clipNoteUnique = "IDX_6fc0ec357d55a18646262fdfff"
	// clipNoteNoteForeign is the key of the note of a clip, which refuses a
	// note that is not there.
	clipNoteNoteForeign = "FK_a012eaf5c87c65da1deb5fdbfa3"
)

// Service keeps the clips of the accounts of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config

	// pendingMu guards the changes of the clips that wait for their window.
	pendingMu sync.Mutex
	// pending holds the clips that changed, by the identifier of the clip.
	pending map[string]*clipUpdate
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		queries: queries,
		pool:    pool,
		cfg:     cfg,
		pending: map[string]*clipUpdate{},
	}
}

// ListOptions describes a page of a list of clips.
type ListOptions struct {
	// Limit is the number of clips the page holds.
	Limit int
	// SinceID is the identifier the page starts at.
	SinceID *string
	// UntilID is the identifier the page stops at.
	UntilID *string
	// SinceDate is the moment the page starts at.
	SinceDate *time.Time
	// UntilDate is the moment the page stops at.
	UntilDate *time.Time
}

// NoteOptions describes a page of the notes of a clip.
type NoteOptions struct {
	// Limit is the number of notes the page holds.
	Limit int
	// SinceID is the identifier the page starts at.
	SinceID *string
	// UntilID is the identifier the page stops at.
	UntilID *string
	// SinceDate is the moment the page starts at.
	SinceDate *time.Time
	// UntilDate is the moment the page stops at.
	UntilDate *time.Time
	// Search keeps the notes that hold every word of it in their text or
	// their content warning.
	Search string
}

// Create makes a clip of the account.
//
// The rules are the ones of the upstream clips/create endpoint: a clip is
// private until its owner publishes it, and an account may not own more clips
// than its role allows.
func (s *Service) Create(ctx context.Context, owner *sqlc.User, name string, isPublic bool, description *string, limit int) (*sqlc.Clip, error) {
	count, err := s.queries.ClipCountOfOwner(ctx, owner.ID)
	if err != nil {
		return nil, fmt.Errorf("clip: count the clips: %w", err)
	}
	if count >= int64(limit) {
		return nil, ErrTooManyClips
	}

	clip := sqlc.Clip{
		ID:          mid.AID(time.Now()),
		UserID:      owner.ID,
		Name:        name,
		IsPublic:    isPublic,
		Description: description,
	}
	if err := s.queries.ClipCreate(ctx, sqlc.ClipCreateParams{
		ID:          clip.ID,
		UserID:      clip.UserID,
		Name:        clip.Name,
		IsPublic:    clip.IsPublic,
		Description: clip.Description,
	}); err != nil {
		return nil, fmt.Errorf("clip: write the clip: %w", err)
	}
	return &clip, nil
}

// Update changes the name, the visibility and the description of a clip.
//
// The rules are the ones of the upstream clips/update endpoint: the clip is
// read among the clips of the caller, a name and a visibility that are left
// out keep the value they have, and the description is written whatever the
// caller says — the upstream endpoint turns an absent description into a null
// one, so an update that names no description clears the one the clip had.
func (s *Service) Update(ctx context.Context, ownerID, clipID string, name *string, isPublic *bool, description *string) error {
	if _, err := s.findOfOwner(ctx, clipID, ownerID); err != nil {
		return err
	}

	if err := s.queries.ClipUpdate(ctx, sqlc.ClipUpdateParams{
		Name:        name,
		IsPublic:    isPublic,
		Description: description,
		ID:          clipID,
	}); err != nil {
		return fmt.Errorf("clip: update the clip: %w", err)
	}

	s.publishUpdated(clipID)
	return nil
}

// Delete takes a clip away.
//
// The notes of the clip and the favorites of it go with it, because the schema
// cascades on the identifier of the clip.
func (s *Service) Delete(ctx context.Context, ownerID, clipID string) error {
	if _, err := s.findOfOwner(ctx, clipID, ownerID); err != nil {
		return err
	}

	if err := s.queries.ClipDelete(ctx, clipID); err != nil {
		return fmt.Errorf("clip: delete the clip: %w", err)
	}

	// The change of the clip is told after it is gone rather than before it,
	// which is the other order of the upstream service: a client that hears
	// of the deletion asks the instance for the clip, and a clip that is
	// still there would be answered to it.
	s.cancelUpdated(clipID)
	publishClip(clipID, stream.EventClipDeleted)
	return nil
}

// AddNote puts a note into a clip of the account.
//
// The rules are the ones of the upstream clips/add-note endpoint: the clip is
// read among the clips of the caller, the clip may not hold more notes than the
// role of the caller allows, the note may not be in the clip already, and the
// moment of the last note is written down for the list of the clips.
//
// The count of the clips of a note is kept here, the way the upstream service
// keeps it, so that a note that leaves every clip is not counted any more.
func (s *Service) AddNote(ctx context.Context, owner *sqlc.User, clipID, noteID string, limit int) error {
	clip, err := s.findOfOwner(ctx, clipID, owner.ID)
	if err != nil {
		return err
	}

	count, err := s.queries.ClipNoteCountOfClip(ctx, clip.ID)
	if err != nil {
		return fmt.Errorf("clip: count the notes: %w", err)
	}
	if count >= int64(limit) {
		return ErrTooManyClipNotes
	}

	if err := s.queries.ClipNoteCreate(ctx, sqlc.ClipNoteCreateParams{
		ID:     mid.AID(time.Now()),
		NoteID: noteID,
		ClipID: clip.ID,
	}); err != nil {
		// The schema refuses the note twice in one clip, and it refuses a
		// note that is not there. The upstream service reads the same two
		// refusals out of the error of the database.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch {
			case pgErr.Code == "23505" && pgErr.ConstraintName == clipNoteUnique:
				return ErrAlreadyClipped
			case pgErr.Code == "23503" && pgErr.ConstraintName == clipNoteNoteForeign:
				return ErrNoSuchNote
			}
		}
		return fmt.Errorf("clip: write the note of the clip: %w", err)
	}

	if err := s.queries.ClipLastClippedAtSet(ctx, sqlc.ClipLastClippedAtSetParams{
		Moment: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		ID:     clip.ID,
	}); err != nil {
		return fmt.Errorf("clip: write the moment of the clip: %w", err)
	}

	if err := s.queries.NoteClippedCountIncrement(ctx, noteID); err != nil {
		return fmt.Errorf("clip: count the clip of the note: %w", err)
	}

	s.publishUpdated(clip.ID)
	return nil
}

// RemoveNote takes a note out of a clip of the account.
//
// The rules are the ones of the upstream clips/remove-note endpoint: the clip is
// read among the clips of the caller, and a note that the clip does not hold is
// the same error as a note that is not there.
func (s *Service) RemoveNote(ctx context.Context, ownerID, clipID, noteID string) error {
	clip, err := s.findOfOwner(ctx, clipID, ownerID)
	if err != nil {
		return err
	}

	removed, err := s.queries.ClipNoteDelete(ctx, sqlc.ClipNoteDeleteParams{
		ClipID: clip.ID,
		NoteID: noteID,
	})
	if err != nil {
		return fmt.Errorf("clip: remove the note of the clip: %w", err)
	}
	if removed == 0 {
		return ErrNoSuchNote
	}

	if err := s.queries.NoteClippedCountDecrement(ctx, noteID); err != nil {
		return fmt.Errorf("clip: count the clip of the note: %w", err)
	}

	s.publishUpdated(clip.ID)
	return nil
}

// Find returns the clip with the given identifier.
//
// It returns nil when there is no such clip.
func (s *Service) Find(ctx context.Context, clipID string) (*sqlc.Clip, error) {
	found, err := s.queries.ClipOfID(ctx, clipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clip: look up the clip: %w", err)
	}
	return &found, nil
}

// Read returns the clip as the caller reads it.
//
// The rules are the ones of the upstream clips/show and clips/notes endpoints: a
// private clip is read by its owner alone, and a clip that is not there is told
// apart from a clip the caller may not read no more than the upstream endpoints
// do — both are the same error, so that a caller learns nothing about a clip it
// may not read.
func (s *Service) Read(ctx context.Context, clipID string, me *sqlc.User) (*sqlc.Clip, error) {
	found, err := s.Find(ctx, clipID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, ErrNoSuchClip
	}
	if !found.IsPublic && (me == nil || found.UserID != me.ID) {
		return nil, ErrNoSuchClip
	}
	return found, nil
}

// OfOwner returns a page of the clips of an account.
//
// A public list is the clips anybody reads; a list of the caller is every clip
// it owns.
func (s *Service) OfOwner(ctx context.Context, userID string, public bool, opts ListOptions) ([]*sqlc.Clip, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)
	limit := notequery.Limit(opts.Limit)

	var (
		rows []sqlc.Clip
		err  error
	)
	if public {
		rows, err = s.queries.ClipsPublicOfOwner(ctx, sqlc.ClipsPublicOfOwnerParams{
			UserID:    userID,
			SinceID:   since,
			UntilID:   until,
			Ascending: ascending,
			Limit:     limit,
		})
	} else {
		rows, err = s.queries.ClipsOfOwner(ctx, sqlc.ClipsOfOwnerParams{
			UserID:    userID,
			SinceID:   since,
			UntilID:   until,
			Ascending: ascending,
			Limit:     limit,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("clip: read the clips: %w", err)
	}
	return pointerClips(rows), nil
}

// Favorites returns the clips the account marked as favorites.
//
// The upstream endpoint answers in no order of its own; the port answers in the
// order of the identifiers of the clips, so that a client that reloads the list
// reads the same list twice.
func (s *Service) Favorites(ctx context.Context, userID string) ([]*sqlc.Clip, error) {
	rows, err := s.queries.ClipsFavoritedByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("clip: read the favorites: %w", err)
	}
	return pointerClips(rows), nil
}

// OfNote returns the public clips that hold the note.
//
// The rules are the ones of the upstream notes/clips endpoint: the clips of a
// note are read whatever their owner, and only the public ones are answered.
func (s *Service) OfNote(ctx context.Context, noteID string) ([]*sqlc.Clip, error) {
	ids, err := s.queries.ClipIDsOfNote(ctx, noteID)
	if err != nil {
		return nil, fmt.Errorf("clip: read the clips of the note: %w", err)
	}
	if len(ids) == 0 {
		return []*sqlc.Clip{}, nil
	}

	rows, err := s.queries.ClipsPublicOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("clip: read the clips of the note: %w", err)
	}
	return pointerClips(rows), nil
}

// Notes returns a page of the notes of a clip.
//
// The rules are the ones of the upstream clips/notes endpoint: the notes are the
// ones the caller may read, the ones of an account it mutes or that blocks it
// are left out, and every word of the search has to be in the text or in the
// content warning of a note.
func (s *Service) Notes(ctx context.Context, clipID string, me *sqlc.User, opts NoteOptions) ([]*sqlc.Note, error) {
	visitorNone, visitorLocal, err := notequery.VisitorFlags(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	rows, err := s.queries.ClipNotes(ctx, sqlc.ClipNotesParams{
		ClipID:       clipID,
		MeID:         notequery.MeID(me),
		VisitorNone:  visitorNone,
		VisitorLocal: visitorLocal,
		SearchWords:  searchWords(opts.Search),
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("clip: read the notes: %w", err)
	}

	out := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// Favorite marks a clip as a favorite of the account.
//
// The rules are the ones of the upstream clips/favorite endpoint: a private clip
// is read by its owner alone, so a caller may not favorite a clip it may not
// read, and a clip is a favorite once.
func (s *Service) Favorite(ctx context.Context, userID, clipID string) error {
	found, err := s.Find(ctx, clipID)
	if err != nil {
		return err
	}
	if found == nil || (found.UserID != userID && !found.IsPublic) {
		return ErrNoSuchClip
	}

	favorite, err := s.favoriteOf(ctx, clipID, userID)
	if err != nil {
		return err
	}
	if favorite != nil {
		return ErrAlreadyFavorited
	}

	if err := s.queries.ClipFavoriteCreate(ctx, sqlc.ClipFavoriteCreateParams{
		ID:     mid.AID(time.Now()),
		UserID: userID,
		ClipID: clipID,
	}); err != nil {
		return fmt.Errorf("clip: write the favorite: %w", err)
	}
	return nil
}

// Unfavorite takes the mark of the account off a clip.
//
// The rules are the ones of the upstream clips/unfavorite endpoint: the clip is
// read whatever its owner and its visibility, and a clip that is not a favorite
// is an error of its own.
func (s *Service) Unfavorite(ctx context.Context, userID, clipID string) error {
	found, err := s.Find(ctx, clipID)
	if err != nil {
		return err
	}
	if found == nil {
		return ErrNoSuchClip
	}

	favorite, err := s.favoriteOf(ctx, clipID, userID)
	if err != nil {
		return err
	}
	if favorite == nil {
		return ErrNotFavorited
	}

	if err := s.queries.ClipFavoriteDelete(ctx, favorite.ID); err != nil {
		return fmt.Errorf("clip: take the favorite away: %w", err)
	}
	return nil
}

// Favorited reports whether the account marked the clip as a favorite.
func (s *Service) Favorited(ctx context.Context, userID, clipID string) (bool, error) {
	favorite, err := s.favoriteOf(ctx, clipID, userID)
	if err != nil {
		return false, err
	}
	return favorite != nil, nil
}

// FavoriteCount returns the number of the accounts that marked the clip.
func (s *Service) FavoriteCount(ctx context.Context, clipID string) (int64, error) {
	count, err := s.queries.ClipFavoriteCountOfClip(ctx, clipID)
	if err != nil {
		return 0, fmt.Errorf("clip: count the favorites: %w", err)
	}
	return count, nil
}

// NoteCount returns the number of the notes of the clip.
func (s *Service) NoteCount(ctx context.Context, clipID string) (int64, error) {
	count, err := s.queries.ClipNoteCountOfClip(ctx, clipID)
	if err != nil {
		return 0, fmt.Errorf("clip: count the notes: %w", err)
	}
	return count, nil
}

// FavoriteCounts returns the number of the favorites of each of the clips.
//
// The counts are read in one statement, because a page of clips holds up to a
// hundred of them.
func (s *Service) FavoriteCounts(ctx context.Context, clipIDs []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(clipIDs) == 0 {
		return out, nil
	}

	rows, err := s.queries.ClipFavoriteCountsOfClips(ctx, clipIDs)
	if err != nil {
		return nil, fmt.Errorf("clip: count the favorites: %w", err)
	}
	for _, row := range rows {
		out[row.ClipID] = row.Count
	}
	return out, nil
}

// NoteCounts returns the number of the notes of each of the clips.
func (s *Service) NoteCounts(ctx context.Context, clipIDs []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(clipIDs) == 0 {
		return out, nil
	}

	rows, err := s.queries.ClipNoteCountsOfClips(ctx, clipIDs)
	if err != nil {
		return nil, fmt.Errorf("clip: count the notes: %w", err)
	}
	for _, row := range rows {
		out[row.ClipID] = row.Count
	}
	return out, nil
}

// FavoritedAmong returns the clips of the list that the account marked.
func (s *Service) FavoritedAmong(ctx context.Context, userID string, clipIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(clipIDs) == 0 {
		return out, nil
	}

	ids, err := s.queries.ClipFavoriteIDsOfUser(ctx, sqlc.ClipFavoriteIDsOfUserParams{
		UserID:  userID,
		ClipIDs: clipIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("clip: read the favorites: %w", err)
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// ForExport returns a page of the clips of an account for an export.
//
// The page walks the clips up from the cursor, so that an account that holds
// more clips than a page holds is exported in several statements.
func (s *Service) ForExport(ctx context.Context, ownerID string, cursor *string, limit int32) ([]*sqlc.Clip, error) {
	rows, err := s.queries.ClipsOfOwnerForExport(ctx, sqlc.ClipsOfOwnerForExportParams{
		UserID: ownerID,
		Cursor: cursor,
		Limit:  limit,
	})
	if err != nil {
		return nil, fmt.Errorf("clip: read the clips: %w", err)
	}
	return pointerClips(rows), nil
}

// NotesForExport returns a page of the notes of a clip for an export.
//
// The rows hold the note and the account that wrote it, because the export
// writes both; the poll of a note that holds one is read apart.
func (s *Service) NotesForExport(ctx context.Context, clipID, ownerID string, cursor *string, limit int32) ([]sqlc.ClipNotesForExportRow, error) {
	rows, err := s.queries.ClipNotesForExport(ctx, sqlc.ClipNotesForExportParams{
		ClipID:  clipID,
		OwnerID: ownerID,
		Cursor:  cursor,
		Limit:   limit,
	})
	if err != nil {
		return nil, fmt.Errorf("clip: read the notes of the clip: %w", err)
	}
	return rows, nil
}

// Polls returns the polls of the notes that hold one.
func (s *Service) Polls(ctx context.Context, noteIDs []string) (map[string]sqlc.Poll, error) {
	out := map[string]sqlc.Poll{}
	if len(noteIDs) == 0 {
		return out, nil
	}

	rows, err := s.queries.NotePollsOfNotes(ctx, noteIDs)
	if err != nil {
		return nil, fmt.Errorf("clip: read the polls: %w", err)
	}
	for _, row := range rows {
		out[row.NoteID] = row
	}
	return out, nil
}

// findOfOwner returns the clip with the given identifier among the clips of the
// account.
func (s *Service) findOfOwner(ctx context.Context, clipID, ownerID string) (*sqlc.Clip, error) {
	found, err := s.queries.ClipOfIDAndOwner(ctx, sqlc.ClipOfIDAndOwnerParams{
		ID:     clipID,
		UserID: ownerID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchClip
	}
	if err != nil {
		return nil, fmt.Errorf("clip: look up the clip: %w", err)
	}
	return &found, nil
}

// favoriteOf returns the mark of the account on the clip, and nil when there is
// none.
func (s *Service) favoriteOf(ctx context.Context, clipID, userID string) (*sqlc.ClipFavorite, error) {
	favorite, err := s.queries.ClipFavoriteOf(ctx, sqlc.ClipFavoriteOfParams{
		ClipID: clipID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clip: look up the favorite: %w", err)
	}
	return &favorite, nil
}

// pointerClips turns the rows of a query into the clips of a list.
func pointerClips(rows []sqlc.Clip) []*sqlc.Clip {
	out := make([]*sqlc.Clip, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}

// searchWords splits a search into the words every note has to hold.
//
// The rules are the ones of the upstream clips/notes endpoint: the search is
// split on spaces, and a word is a pattern of the database, so the characters
// that a pattern reads are escaped.
func searchWords(search string) []string {
	search = strings.TrimSpace(search)
	if search == "" {
		return []string{}
	}

	words := strings.Fields(search)
	out := make([]string, 0, len(words))
	for _, word := range words {
		out = append(out, "%"+escapeLike(word)+"%")
	}
	return out
}

// escapeLike escapes the characters that a pattern of the database reads.
//
// The rules are the ones of the upstream sqlLikeEscape.
func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "%", `\%`)
	value = strings.ReplaceAll(value, "_", `\_`)
	return value
}
