/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package page holds the self-authored pages of the accounts of the instance
// and the marks of the accounts that liked them.
//
// The upstream implementation lives in packages/backend/src/core/PageService.ts
// and the entity services of the pages. The tables and the profile column come
// back with migrations/0059, so the package starts from empty tables.
//
// A page keeps the content of the page as a list of blocks and the variables
// the blocks read, both in the shape the client writes them: the backend stores
// them and never runs the script. A page has no policy of a role: the roles are
// only read where the endpoint decides whether the caller moderates the
// instance.
package page

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors a caller reacts to.
var (
	// ErrNoSuchPage is returned when the page is not there.
	ErrNoSuchPage = errors.New("page: the page is not there")
	// ErrAccessDenied is returned when the caller may not change the page.
	ErrAccessDenied = errors.New("page: the caller may not change the page")
	// ErrNameTaken is returned when the account has a page of that name.
	ErrNameTaken = errors.New("page: the account has a page of that name")
	// ErrYourPage is returned when the account tries to like its own page.
	ErrYourPage = errors.New("page: the page belongs to the caller")
	// ErrAlreadyLiked is returned when the account liked the page already.
	ErrAlreadyLiked = errors.New("page: the page is liked already")
	// ErrNotLiked is returned when the account has not liked the page.
	ErrNotLiked = errors.New("page: the page is not liked")
)

// Service keeps the pages of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{queries: queries, pool: pool}
}

// Body is the set of properties a page is written with.
type Body struct {
	// Title is the title of the page.
	Title string
	// Name is the name of the page in the address of its account.
	Name string
	// Summary is the line under the title, and nil means none.
	Summary *string
	// Content is the list of blocks of the page.
	Content []any
	// Variables is the list of variables the blocks read.
	Variables []any
	// Script is the script of the page, which the backend never runs.
	Script string
	// EyeCatchingImageID names the image of the page, and nil means none.
	EyeCatchingImageID *string
	// Font is the font of the page.
	Font string
	// AlignCenter tells whether the content is centered.
	AlignCenter bool
	// HideTitleWhenPinned tells whether the title is hidden on the profile.
	HideTitleWhenPinned bool
}

// Patch is the set of changes of a page.
//
// A property that is left out keeps the value the page has. The summary and
// the eye catching image need the flag beside them because a null is a value
// of its own: it clears them, while a value that the caller left out keeps
// them.
type Patch struct {
	// Title is the new title, and nil keeps the title the page has.
	Title *string
	// Name is the new name, and nil keeps the name the page has.
	Name *string
	// SummarySet tells whether the caller named the summary.
	SummarySet bool
	// Summary is the new line, and nil clears it when SummarySet is true.
	Summary *string
	// ContentSet tells whether the caller named the content.
	ContentSet bool
	// Content is the new list of blocks.
	Content []any
	// VariablesSet tells whether the caller named the variables.
	VariablesSet bool
	// Variables is the new list of variables.
	Variables []any
	// Script is the new script, and nil keeps the script the page has.
	Script *string
	// Font is the new font, and nil keeps the font the page has.
	Font *string
	// AlignCenter is the new alignment, and nil keeps the alignment.
	AlignCenter *bool
	// HideTitleWhenPinned is the new title setting, and nil keeps it.
	HideTitleWhenPinned *bool
	// EyeCatchingImageSet tells whether the caller named the image.
	EyeCatchingImageSet bool
	// EyeCatchingImageID is the new image, and nil clears it when
	// EyeCatchingImageSet is true.
	EyeCatchingImageID *string
}

// ListOptions describes a page of pages.
type ListOptions struct {
	// Limit is the number of pages the page holds.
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

// PackOptions configures the packed form of a page.
type PackOptions struct {
	// Me is the caller, and nil is a visitor.
	Me *sqlc.User
	// PackedUser is the account of the page in the light form, which the
	// caller has packed already.
	PackedUser any
	// PackedUsers holds the accounts of a list in the light form, by the
	// identifier of the account.
	PackedUsers map[string]any
	// VideoThumbnailGenerator is the address of the service that makes the
	// thumbnails of the videos of the instance.
	VideoThumbnailGenerator string
}

// Create writes a page of the account.
func (s *Service) Create(ctx context.Context, ownerID string, body Body) (*sqlc.Page, error) {
	moment := time.Now()
	content, err := json.Marshal(body.Content)
	if err != nil {
		return nil, fmt.Errorf("page: read the content: %w", err)
	}
	variables, err := json.Marshal(body.Variables)
	if err != nil {
		return nil, fmt.Errorf("page: read the variables: %w", err)
	}

	created := sqlc.Page{
		ID:                  mid.AID(moment),
		UpdatedAt:           pgtype.Timestamptz{Time: moment, Valid: true},
		Title:               body.Title,
		Name:                body.Name,
		Summary:             body.Summary,
		AlignCenter:         body.AlignCenter,
		Font:                body.Font,
		UserID:              ownerID,
		EyeCatchingImageID:  body.EyeCatchingImageID,
		Content:             content,
		Variables:           variables,
		Visibility:          sqlc.PageVisibilityEnumPublic,
		VisibleUserIDs:      []string{},
		LikedCount:          0,
		HideTitleWhenPinned: body.HideTitleWhenPinned,
		Script:              body.Script,
	}

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		if _, err := q.PageOfOwnerName(ctx, sqlc.PageOfOwnerNameParams{
			UserID: ownerID,
			Name:   body.Name,
		}); err == nil {
			return ErrNameTaken
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("page: look up the name: %w", err)
		}

		err := q.PageCreate(ctx, sqlc.PageCreateParams{
			ID:                  created.ID,
			Moment:              created.UpdatedAt,
			Title:               created.Title,
			Name:                created.Name,
			Summary:             created.Summary,
			AlignCenter:         created.AlignCenter,
			Font:                created.Font,
			UserID:              created.UserID,
			EyeCatchingImageID:  created.EyeCatchingImageID,
			Content:             created.Content,
			Variables:           created.Variables,
			HideTitleWhenPinned: created.HideTitleWhenPinned,
			Script:              created.Script,
		})
		if isUniqueViolation(err) {
			return ErrNameTaken
		}
		if err != nil {
			return fmt.Errorf("page: write the page: %w", err)
		}

		for _, noteID := range referencedNotes(body.Content) {
			if err := q.NotePageCountIncrement(ctx, noteID); err != nil {
				return fmt.Errorf("page: count the note: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// Update changes the properties of a page of the account.
func (s *Service) Update(ctx context.Context, ownerID, pageID string, patch Patch) error {
	var oldContent []any

	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		found, err := q.PageOfIDForUpdate(ctx, pageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPage
		}
		if err != nil {
			return fmt.Errorf("page: look up the page: %w", err)
		}
		if found.UserID != ownerID {
			return ErrAccessDenied
		}

		oldContent, err = decodeContent(found.Content)
		if err != nil {
			return err
		}

		if patch.Name != nil && *patch.Name != found.Name {
			if _, err := q.PageOfOwnerNameExcept(ctx, sqlc.PageOfOwnerNameExceptParams{
				UserID: ownerID,
				Name:   *patch.Name,
				ID:     pageID,
			}); err == nil {
				return ErrNameTaken
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("page: look up the name: %w", err)
			}
		}

		var content []byte
		if patch.ContentSet {
			content, err = json.Marshal(patch.Content)
			if err != nil {
				return fmt.Errorf("page: read the content: %w", err)
			}
		}
		var variables []byte
		if patch.VariablesSet {
			variables, err = json.Marshal(patch.Variables)
			if err != nil {
				return fmt.Errorf("page: read the variables: %w", err)
			}
		}

		err = q.PageUpdate(ctx, sqlc.PageUpdateParams{
			Moment:                pgtype.Timestamptz{Time: time.Now(), Valid: true},
			Title:                 patch.Title,
			Name:                  patch.Name,
			SummaryGiven:          patch.SummarySet,
			Summary:               patch.Summary,
			AlignCenter:           patch.AlignCenter,
			Font:                  patch.Font,
			EyeCatchingImageGiven: patch.EyeCatchingImageSet,
			EyeCatchingImageID:    patch.EyeCatchingImageID,
			Content:               content,
			Variables:             variables,
			HideTitleWhenPinned:   patch.HideTitleWhenPinned,
			Script:                patch.Script,
			ID:                    pageID,
			UserID:                ownerID,
		})
		if isUniqueViolation(err) {
			return ErrNameTaken
		}
		if err != nil {
			return fmt.Errorf("page: update the page: %w", err)
		}

		if patch.ContentSet {
			if err := s.adjustNoteCounts(ctx, q, referencedNotes(oldContent), referencedNotes(patch.Content)); err != nil {
				return err
			}
		}
		return nil
	})
	return err
}

// Delete takes a page away.
//
// The marks of the accounts that liked it go with it, because the schema
// cascades on the identifier of the page.
func (s *Service) Delete(ctx context.Context, pageID string) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		found, err := q.PageOfIDForUpdate(ctx, pageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPage
		}
		if err != nil {
			return fmt.Errorf("page: look up the page: %w", err)
		}

		content, err := decodeContent(found.Content)
		if err != nil {
			return err
		}
		if err := q.PageDelete(ctx, found.ID); err != nil {
			return fmt.Errorf("page: delete the page: %w", err)
		}
		for _, noteID := range referencedNotes(content) {
			if err := q.NotePageCountDecrement(ctx, noteID); err != nil {
				return fmt.Errorf("page: count the note: %w", err)
			}
		}
		return nil
	})
}

// DeleteByModerator takes the page of another account away and writes the
// moderation down in the log.
func (s *Service) DeleteByModerator(ctx context.Context, moderatorID string, pageID, ownerUsername string) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		found, err := q.PageOfIDForUpdate(ctx, pageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPage
		}
		if err != nil {
			return fmt.Errorf("page: look up the page: %w", err)
		}

		content, err := decodeContent(found.Content)
		if err != nil {
			return err
		}
		if err := q.PageDelete(ctx, found.ID); err != nil {
			return fmt.Errorf("page: delete the page: %w", err)
		}
		for _, noteID := range referencedNotes(content) {
			if err := q.NotePageCountDecrement(ctx, noteID); err != nil {
				return fmt.Errorf("page: count the note: %w", err)
			}
		}
		if err := moderationlog.New(q).Log(ctx, moderatorID, "deletePage", map[string]any{
			"pageId":           found.ID,
			"pageUserId":       found.UserID,
			"pageUserUsername": ownerUsername,
			"page":             pageRow(&found),
		}); err != nil {
			return err
		}
		return nil
	})
}

// Find returns the page with the given identifier, or nil when there is none.
func (s *Service) Find(ctx context.Context, pageID string) (*sqlc.Page, error) {
	found, err := s.queries.PageOfID(ctx, pageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("page: look up the page: %w", err)
	}
	return &found, nil
}

// FindOfOwnerName returns the page of an account with the given name, or nil
// when there is none.
func (s *Service) FindOfOwnerName(ctx context.Context, ownerID, name string) (*sqlc.Page, error) {
	found, err := s.queries.PageOfOwnerName(ctx, sqlc.PageOfOwnerNameParams{
		UserID: ownerID,
		Name:   name,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("page: look up the page by its name: %w", err)
	}
	return &found, nil
}

// Featured returns the public pages that were liked the most.
func (s *Service) Featured(ctx context.Context) ([]*sqlc.Page, error) {
	rows, err := s.queries.PageFeatured(ctx)
	if err != nil {
		return nil, fmt.Errorf("page: read the featured pages: %w", err)
	}
	return pointerPages(rows), nil
}

// OfOwner returns a page of the pages of an account.
//
// A public list holds the public pages alone, which is what the profile of an
// account shows; the list of the caller holds every page it wrote.
func (s *Service) OfOwner(ctx context.Context, ownerID string, publicOnly bool, opts ListOptions) ([]*sqlc.Page, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	if publicOnly {
		rows, err := s.queries.PublicPagesOfOwner(ctx, sqlc.PublicPagesOfOwnerParams{
			UserID:    ownerID,
			SinceID:   since,
			UntilID:   until,
			Ascending: ascending,
			Limit:     notequery.Limit(opts.Limit),
		})
		if err != nil {
			return nil, fmt.Errorf("page: read the pages of the account: %w", err)
		}
		return pointerPages(rows), nil
	}

	rows, err := s.queries.PagesOfOwner(ctx, sqlc.PagesOfOwnerParams{
		UserID:    ownerID,
		SinceID:   since,
		UntilID:   until,
		Ascending: ascending,
		Limit:     notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("page: read the pages of the account: %w", err)
	}
	return pointerPages(rows), nil
}

// Like marks a page as liked by the account.
func (s *Service) Like(ctx context.Context, userID, pageID string) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		found, err := q.PageOfID(ctx, pageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPage
		}
		if err != nil {
			return fmt.Errorf("page: look up the page: %w", err)
		}
		if found.UserID == userID {
			return ErrYourPage
		}

		if _, err := q.PageLikeOf(ctx, sqlc.PageLikeOfParams{
			PageID: pageID,
			UserID: userID,
		}); err == nil {
			return ErrAlreadyLiked
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("page: look up the like: %w", err)
		}

		err = q.PageLikeCreate(ctx, sqlc.PageLikeCreateParams{
			ID:     mid.AID(time.Now()),
			UserID: userID,
			PageID: pageID,
		})
		if isUniqueViolation(err) {
			return ErrAlreadyLiked
		}
		if err != nil {
			return fmt.Errorf("page: write the like: %w", err)
		}
		if err := q.PageLikedCountIncrement(ctx, pageID); err != nil {
			return fmt.Errorf("page: count the likes: %w", err)
		}
		return nil
	})
}

// Unlike takes the mark of the account off a page.
func (s *Service) Unlike(ctx context.Context, userID, pageID string) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		if _, err := q.PageOfID(ctx, pageID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPage
		} else if err != nil {
			return fmt.Errorf("page: look up the page: %w", err)
		}

		mark, err := q.PageLikeOf(ctx, sqlc.PageLikeOfParams{
			PageID: pageID,
			UserID: userID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotLiked
		}
		if err != nil {
			return fmt.Errorf("page: look up the like: %w", err)
		}
		if err := q.PageLikeDelete(ctx, mark.ID); err != nil {
			return fmt.Errorf("page: take the like away: %w", err)
		}
		if err := q.PageLikedCountDecrement(ctx, pageID); err != nil {
			return fmt.Errorf("page: count the likes: %w", err)
		}
		return nil
	})
}

// LikedAmong returns the pages of the list that the account liked.
func (s *Service) LikedAmong(ctx context.Context, userID string, pageIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(pageIDs) == 0 {
		return out, nil
	}
	ids, err := s.queries.PageLikeIDsOfUser(ctx, sqlc.PageLikeIDsOfUserParams{
		UserID:  userID,
		PageIDs: pageIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("page: read the likes: %w", err)
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// LikesOfUser returns a page of the marks of an account, each with its page.
func (s *Service) LikesOfUser(ctx context.Context, userID string, opts ListOptions) ([]sqlc.PageLikesOfUserRow, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)
	rows, err := s.queries.PageLikesOfUser(ctx, sqlc.PageLikesOfUserParams{
		UserID:    userID,
		SinceID:   since,
		UntilID:   until,
		Ascending: ascending,
		Limit:     notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("page: read the marks of the account: %w", err)
	}
	return rows, nil
}

// Pack renders one page of the API.
func (s *Service) Pack(ctx context.Context, found *sqlc.Page, opts PackOptions) (map[string]any, error) {
	var liked bool
	if opts.Me != nil {
		marks, err := s.LikedAmong(ctx, opts.Me.ID, []string{found.ID})
		if err != nil {
			return nil, err
		}
		liked = marks[found.ID]
	}
	return s.pack(ctx, found, opts, liked)
}

// PackPinned renders the page a profile pins.
//
// The settings of the caller are the ones of the profile that names the page,
// and the author of the page arrives packed already, because the profile
// packs it in the light form.
func (s *Service) PackPinned(ctx context.Context, pageID string, me *sqlc.User, packedUser any) (any, error) {
	found, err := s.Find(ctx, pageID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, nil
	}
	return s.Pack(ctx, found, PackOptions{Me: me, PackedUser: packedUser})
}

// PackMany renders the pages of the API.
func (s *Service) PackMany(ctx context.Context, pages []*sqlc.Page, opts PackOptions) ([]any, error) {
	ids := make([]string, 0, len(pages))
	for _, found := range pages {
		ids = append(ids, found.ID)
	}

	liked := map[string]bool{}
	if opts.Me != nil {
		var err error
		liked, err = s.LikedAmong(ctx, opts.Me.ID, ids)
		if err != nil {
			return nil, err
		}
	}

	out := make([]any, 0, len(pages))
	for _, found := range pages {
		packed, err := s.pack(ctx, found, opts, liked[found.ID])
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// pack renders one page, with the mark of the caller given.
func (s *Service) pack(ctx context.Context, found *sqlc.Page, opts PackOptions, liked bool) (map[string]any, error) {
	content, err := decodeContent(found.Content)
	if err != nil {
		return nil, err
	}
	variables, err := decodeContent(found.Variables)
	if err != nil {
		return nil, err
	}

	packedUser := opts.PackedUser
	if packedUser == nil && opts.PackedUsers != nil {
		packedUser = opts.PackedUsers[found.UserID]
	}

	entry := map[string]any{
		"id":                  found.ID,
		"createdAt":           aidTime(found.ID),
		"updatedAt":           momentOf(found),
		"userId":              found.UserID,
		"user":                packedUser,
		"content":             content,
		"variables":           variables,
		"title":               found.Title,
		"name":                found.Name,
		"summary":             found.Summary,
		"hideTitleWhenPinned": found.HideTitleWhenPinned,
		"alignCenter":         found.AlignCenter,
		"font":                found.Font,
		"script":              found.Script,
		"eyeCatchingImageId":  found.EyeCatchingImageID,
		"eyeCatchingImage":    nil,
		"attachedFiles":       []any{},
		"likedCount":          found.LikedCount,
	}

	if found.EyeCatchingImageID != nil {
		image, err := s.queries.DriveFileOfID(ctx, *found.EyeCatchingImageID)
		if err == nil {
			packed, err := drive.Pack(&image, drive.PackOptions{VideoThumbnailGenerator: opts.VideoThumbnailGenerator})
			if err != nil {
				return nil, err
			}
			entry["eyeCatchingImage"] = packed
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("page: look up the image: %w", err)
		}
	}

	attached, err := s.attachedFiles(ctx, found, content, opts.VideoThumbnailGenerator)
	if err != nil {
		return nil, err
	}
	entry["attachedFiles"] = attached

	if opts.Me != nil {
		entry["isLiked"] = liked
	}
	return entry, nil
}

// attachedFiles renders the images the content of a page shows.
//
// The rules are the ones of the upstream PageEntityService: the files are the
// ones of the author of the page, they keep the order of the content, and a
// file that is gone is left out.
func (s *Service) attachedFiles(ctx context.Context, found *sqlc.Page, content []any, generator string) ([]any, error) {
	ids := referencedImages(content)
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		file, err := s.queries.DriveFileOfID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("page: look up the file: %w", err)
		}
		if file.UserID == nil || *file.UserID != found.UserID {
			continue
		}
		packed, err := drive.Pack(&file, drive.PackOptions{VideoThumbnailGenerator: generator})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// adjustNoteCounts applies the difference between the notes a page showed and
// the notes it shows now.
func (s *Service) adjustNoteCounts(ctx context.Context, q *sqlc.Queries, before, after []string) error {
	removed := difference(before, after)
	added := difference(after, before)
	for _, noteID := range removed {
		if err := q.NotePageCountDecrement(ctx, noteID); err != nil {
			return fmt.Errorf("page: count the note: %w", err)
		}
	}
	for _, noteID := range added {
		if err := q.NotePageCountIncrement(ctx, noteID); err != nil {
			return fmt.Errorf("page: count the note: %w", err)
		}
	}
	return nil
}

// decodeContent reads a list of blocks or variables out of the row.
func decodeContent(raw []byte) ([]any, error) {
	if len(raw) == 0 {
		return []any{}, nil
	}
	var out []any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("page: read the content: %w", err)
	}
	if out == nil {
		out = []any{}
	}
	return out, nil
}

// referencedNotes answers the notes the content of a page shows, each once.
func referencedNotes(content []any) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	var walk func([]any)
	walk = func(blocks []any) {
		for _, block := range blocks {
			value, ok := block.(map[string]any)
			if !ok {
				continue
			}
			kind, _ := value["type"].(string)
			if kind == "note" {
				if noteID, ok := value["note"].(string); ok && !seen[noteID] {
					seen[noteID] = true
					out = append(out, noteID)
				}
			}
			if kind == "section" {
				if children, ok := value["children"].([]any); ok {
					walk(children)
				}
			}
		}
	}
	walk(content)
	return out
}

// referencedImages answers the files the content of a page shows, in the
// order the page shows them.
func referencedImages(content []any) []string {
	out := make([]string, 0)
	var walk func([]any)
	walk = func(blocks []any) {
		for _, block := range blocks {
			value, ok := block.(map[string]any)
			if !ok {
				continue
			}
			kind, _ := value["type"].(string)
			if kind == "image" {
				if fileID, ok := value["fileId"].(string); ok {
					out = append(out, fileID)
				}
			}
			if children, ok := value["children"].([]any); ok {
				walk(children)
			}
		}
	}
	walk(content)
	return out
}

// difference answers the values of a list that the other list does not hold.
func difference(values, other []string) []string {
	held := make(map[string]bool, len(other))
	for _, value := range other {
		held[value] = true
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !held[value] {
			out = append(out, value)
		}
	}
	return out
}

// pointerPages turns the rows of a query into the pages of a list.
func pointerPages(rows []sqlc.Page) []*sqlc.Page {
	out := make([]*sqlc.Page, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}

// momentOf renders the moment a page was last written to.
func momentOf(found *sqlc.Page) any {
	if !sqlc.HasMoment(found.UpdatedAt) {
		return nil
	}
	return sqlc.Moment(found.UpdatedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// aidTime returns the moment the identifier of a row was made at.
func aidTime(id string) string {
	moment, err := mid.ParseAID(id)
	if err != nil {
		return time.Unix(0, 0).UTC().Format("2006-01-02T15:04:05.000Z")
	}
	return moment.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// pageRow renders the raw row of a page, the shape the upstream backend writes
// down in the log of the moderation.
func pageRow(found *sqlc.Page) map[string]any {
	content, _ := decodeContent(found.Content)
	variables, _ := decodeContent(found.Variables)
	return map[string]any{
		"id":                  found.ID,
		"updatedAt":           momentOf(found),
		"title":               found.Title,
		"name":                found.Name,
		"summary":             found.Summary,
		"alignCenter":         found.AlignCenter,
		"font":                found.Font,
		"userId":              found.UserID,
		"eyeCatchingImageId":  found.EyeCatchingImageID,
		"content":             content,
		"variables":           variables,
		"visibility":          found.Visibility,
		"visibleUserIds":      found.VisibleUserIDs,
		"likedCount":          found.LikedCount,
		"hideTitleWhenPinned": found.HideTitleWhenPinned,
		"script":              found.Script,
	}
}

// isUniqueViolation reports whether the database refused a row because a
// unique index already held it.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
