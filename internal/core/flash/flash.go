/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package flash holds the Plays of the accounts of the instance, the little
// scripts that an account writes and publishes, and the marks of the accounts
// that liked them.
//
// The upstream implementation lives in
// packages/backend/src/core/FlashService.ts and
// packages/backend/src/core/entities/FlashEntityService.ts. The feature was
// retired and its two tables with it, so the tables come back with
// migrations/0057 and the package starts from them.
//
// The package holds the rules and the tables. A Play has no policy of a role:
// the number of the Plays an account may write is bounded by the rate of the
// endpoints alone, so nothing of the role domain is read here.
package flash

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors a caller reacts to.
var (
	// ErrNoSuchFlash is returned when the Play is not there.
	ErrNoSuchFlash = errors.New("flash: the play is not there")
	// ErrAccessDenied is returned when the Play belongs to another account
	// and the caller does not moderate the instance.
	ErrAccessDenied = errors.New("flash: the play belongs to another account")
	// ErrYourFlash is returned when the account tries to like its own Play.
	ErrYourFlash = errors.New("flash: the play belongs to the caller")
	// ErrAlreadyLiked is returned when the account liked the Play already.
	ErrAlreadyLiked = errors.New("flash: the play is liked already")
	// ErrNotLiked is returned when the account has not liked the Play.
	ErrNotLiked = errors.New("flash: the play is not liked")
)

// VisibilityPublic and VisibilityPrivate are the two visibilities of a Play.
const (
	// VisibilityPublic shows the Play on the profile of its author and in
	// the lists the instance features.
	VisibilityPublic = "public"
	// VisibilityPrivate keeps the Play off the profile: the endpoints that
	// read a Play by its identifier answer it whatever the visibility, and
	// the lists leave it out.
	VisibilityPrivate = "private"
)

// Service keeps the Plays of the accounts of the instance.
type Service struct {
	queries *sqlc.Queries
}

// NewService returns a Service that works on the given queries.
//
// The service needs no pool of its own: nothing of a Play is read by a
// statement the compiler of the queries does not write, and nothing of it is
// told to a channel of the stream.
func NewService(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

// Play is the set of the properties a Play is written with.
type Play struct {
	// Title is the name of the Play.
	Title string
	// Summary is the line the lists show under the title.
	Summary string
	// Script is the program of the Play.
	Script string
	// Permissions names the endpoints the Play asks the reader to grant.
	Permissions []string
	// Visibility is VisibilityPublic or VisibilityPrivate.
	Visibility string
}

// Patch is the set of the changes of a Play.
//
// A property that is left out keeps the value the Play has. The permissions
// are the exception of the shape: a list of words has no value that means
// "left out", so a null slice keeps them and an empty slice clears them.
type Patch struct {
	// Title is the new name, and nil keeps the name the Play has.
	Title *string
	// Summary is the new line, and nil keeps the line the Play has.
	Summary *string
	// Script is the new program, and nil keeps the program the Play has.
	Script *string
	// Permissions are the new permissions, and nil keeps the ones the Play
	// has.
	Permissions []string
	// Visibility is the new visibility, and nil keeps the one the Play has.
	Visibility *string
}

// ListOptions describes a page of a list of Plays.
type ListOptions struct {
	// Limit is the number of the Plays the page holds.
	Limit int
	// SinceID is the identifier the page starts at.
	SinceID *string
	// UntilID is the identifier the page stops at.
	UntilID *string
	// SinceDate is the moment the page starts at.
	SinceDate *time.Time
	// UntilDate is the moment the page stops at.
	UntilDate *time.Time
	// Search keeps the Plays that hold every word of it in their title or
	// their summary.
	Search string
}

// FeaturedOptions describes a page of the Plays the instance features.
type FeaturedOptions struct {
	// Limit is the number of the Plays the page holds.
	Limit int
	// Offset is the number of the Plays the page skips.
	Offset int
}

// Create writes a Play of the account.
//
// The rules are the ones of the upstream flash/create endpoint: the moment the
// Play was written at goes into the row, because a Play has no other moment
// than the one of its identifier and the one it was last written to.
func (s *Service) Create(ctx context.Context, ownerID string, play Play) (*sqlc.Flash, error) {
	created := sqlc.Flash{
		ID:          mid.AID(time.Now()),
		UpdatedAt:   pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Title:       play.Title,
		Summary:     play.Summary,
		UserID:      ownerID,
		Script:      play.Script,
		Permissions: play.Permissions,
		Visibility:  play.Visibility,
	}
	if err := s.queries.FlashCreate(ctx, sqlc.FlashCreateParams{
		ID:          created.ID,
		UserID:      created.UserID,
		Moment:      created.UpdatedAt,
		Title:       created.Title,
		Summary:     created.Summary,
		Script:      created.Script,
		Permissions: created.Permissions,
		Visibility:  created.Visibility,
	}); err != nil {
		return nil, fmt.Errorf("flash: write the play: %w", err)
	}
	return &created, nil
}

// Update changes the properties of a Play of the account.
//
// The rules are the ones of the upstream flash/update endpoint: a Play that is
// not there and a Play of another account are told apart, and the moment it
// was last written to moves to now whatever the change was.
func (s *Service) Update(ctx context.Context, ownerID, flashID string, patch Patch) error {
	found, err := s.Find(ctx, flashID)
	if err != nil {
		return err
	}
	if found == nil {
		return ErrNoSuchFlash
	}
	if found.UserID != ownerID {
		return ErrAccessDenied
	}

	if err := s.queries.FlashUpdate(ctx, sqlc.FlashUpdateParams{
		Moment:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Title:       patch.Title,
		Summary:     patch.Summary,
		Script:      patch.Script,
		Permissions: patch.Permissions,
		Visibility:  patch.Visibility,
		ID:          flashID,
	}); err != nil {
		return fmt.Errorf("flash: update the play: %w", err)
	}
	return nil
}

// Delete takes a Play away.
//
// The marks of the accounts that liked it go with it, because the schema
// cascades on the identifier of the Play. Who may delete a Play is the decision
// of the endpoint: the upstream flash/delete endpoint answers a moderator who
// deletes the Play of another account as well, and writes the deletion down in
// the log of the moderation.
func (s *Service) Delete(ctx context.Context, flashID string) error {
	if err := s.queries.FlashDelete(ctx, flashID); err != nil {
		return fmt.Errorf("flash: delete the play: %w", err)
	}
	return nil
}

// Find returns the Play with the given identifier.
//
// It returns nil when there is no such Play. The visibility is not read here,
// which the upstream flash/show endpoint does the same way: a Play is answered
// by its identifier whatever its visibility.
func (s *Service) Find(ctx context.Context, flashID string) (*sqlc.Flash, error) {
	found, err := s.queries.FlashOfID(ctx, flashID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("flash: look up the play: %w", err)
	}
	return &found, nil
}

// OfOwner returns a page of the Plays of an account.
//
// A public list is the Plays anybody reads; a list of the caller is every Play
// it wrote, the private ones included.
func (s *Service) OfOwner(ctx context.Context, userID string, public bool, opts ListOptions) ([]*sqlc.Flash, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)
	limit := notequery.Limit(opts.Limit)

	var (
		rows []sqlc.Flash
		err  error
	)
	if public {
		rows, err = s.queries.FlashesPublicOfOwner(ctx, sqlc.FlashesPublicOfOwnerParams{
			UserID:    userID,
			SinceID:   since,
			UntilID:   until,
			Ascending: ascending,
			Limit:     limit,
		})
	} else {
		rows, err = s.queries.FlashesOfOwner(ctx, sqlc.FlashesOfOwnerParams{
			UserID:    userID,
			SinceID:   since,
			UntilID:   until,
			Ascending: ascending,
			Limit:     limit,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("flash: read the plays: %w", err)
	}
	return pointerFlashes(rows), nil
}

// Featured returns a page of the Plays the instance features.
//
// The rules are the ones of the upstream FlashService.featured: a Play is
// featured once somebody liked it, the most liked first, and a private Play is
// never featured.
func (s *Service) Featured(ctx context.Context, opts FeaturedOptions) ([]*sqlc.Flash, error) {
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}

	rows, err := s.queries.FlashesFeatured(ctx, sqlc.FlashesFeaturedParams{
		Offset: int32(offset),
		Limit:  notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("flash: read the featured plays: %w", err)
	}
	return pointerFlashes(rows), nil
}

// Search returns a page of the public Plays that hold every word of the search
// in their title or their summary.
//
// The rules are the ones of the upstream FlashService.search: the search is
// split on spaces, and a word is a pattern of the database, so the characters
// that a pattern reads are escaped.
func (s *Service) Search(ctx context.Context, query string, opts ListOptions) ([]*sqlc.Flash, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	rows, err := s.queries.FlashesSearch(ctx, sqlc.FlashesSearchParams{
		SinceID:     since,
		UntilID:     until,
		SearchWords: searchWords(query),
		Ascending:   ascending,
		Limit:       notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("flash: search the plays: %w", err)
	}
	return pointerFlashes(rows), nil
}

// LikesOfUser returns a page of the marks of an account, each with its Play.
//
// The rules are the ones of the upstream FlashService.myLikes: the page walks
// the marks rather than the Plays, so a Play moves to the top of the list when
// it is liked again, and every word of the search has to be in the title or in
// the summary of the Play.
func (s *Service) LikesOfUser(ctx context.Context, userID string, opts ListOptions) ([]sqlc.FlashLikesOfUserRow, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	rows, err := s.queries.FlashLikesOfUser(ctx, sqlc.FlashLikesOfUserParams{
		UserID:      userID,
		SinceID:     since,
		UntilID:     until,
		SearchWords: searchWords(opts.Search),
		Ascending:   ascending,
		Limit:       notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("flash: read the likes: %w", err)
	}
	return rows, nil
}

// Like marks a Play as liked by the account.
//
// The rules are the ones of the upstream flash/like endpoint: a Play of the
// caller is refused, a Play is liked once, and the count of the likes of the
// Play moves with the mark.
func (s *Service) Like(ctx context.Context, userID, flashID string) error {
	found, err := s.Find(ctx, flashID)
	if err != nil {
		return err
	}
	if found == nil {
		return ErrNoSuchFlash
	}
	if found.UserID == userID {
		return ErrYourFlash
	}

	mark, err := s.likeOf(ctx, flashID, userID)
	if err != nil {
		return err
	}
	if mark != nil {
		return ErrAlreadyLiked
	}

	if err := s.queries.FlashLikeCreate(ctx, sqlc.FlashLikeCreateParams{
		ID:      mid.AID(time.Now()),
		UserID:  userID,
		FlashID: flashID,
	}); err != nil {
		return fmt.Errorf("flash: write the like: %w", err)
	}

	if err := s.queries.FlashLikedCountIncrement(ctx, flashID); err != nil {
		return fmt.Errorf("flash: count the likes: %w", err)
	}
	return nil
}

// Unlike takes the mark of the account off a Play.
//
// The rules are the ones of the upstream flash/unlike endpoint: a Play that is
// not liked by the caller is an error of its own, and the count of the likes
// goes down with the mark without ever going below zero.
func (s *Service) Unlike(ctx context.Context, userID, flashID string) error {
	found, err := s.Find(ctx, flashID)
	if err != nil {
		return err
	}
	if found == nil {
		return ErrNoSuchFlash
	}

	mark, err := s.likeOf(ctx, flashID, userID)
	if err != nil {
		return err
	}
	if mark == nil {
		return ErrNotLiked
	}

	if err := s.queries.FlashLikeDelete(ctx, mark.ID); err != nil {
		return fmt.Errorf("flash: take the like away: %w", err)
	}

	if err := s.queries.FlashLikedCountDecrement(ctx, flashID); err != nil {
		return fmt.Errorf("flash: count the likes: %w", err)
	}
	return nil
}

// LikedAmong returns the Plays of the list that the account liked.
//
// The marks are read in one statement rather than one statement per Play,
// because a page holds up to a hundred of them.
func (s *Service) LikedAmong(ctx context.Context, userID string, flashIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(flashIDs) == 0 {
		return out, nil
	}

	ids, err := s.queries.FlashLikeIDsOfUser(ctx, sqlc.FlashLikeIDsOfUserParams{
		UserID:   userID,
		FlashIDs: flashIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("flash: read the likes: %w", err)
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// likeOf returns the mark of the account on the Play, and nil when there is
// none.
func (s *Service) likeOf(ctx context.Context, flashID, userID string) (*sqlc.FlashLike, error) {
	mark, err := s.queries.FlashLikeOf(ctx, sqlc.FlashLikeOfParams{
		FlashID: flashID,
		UserID:  userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("flash: look up the like: %w", err)
	}
	return &mark, nil
}

// pointerFlashes turns the rows of a query into the Plays of a list.
func pointerFlashes(rows []sqlc.Flash) []*sqlc.Flash {
	out := make([]*sqlc.Flash, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}

// searchWords splits a search into the words every Play has to hold.
//
// The rules are the ones of the upstream endpoints that search a Play: the
// search is split on spaces, and a word is a pattern of the database, so the
// characters that a pattern reads are escaped.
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
