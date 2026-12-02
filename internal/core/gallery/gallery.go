/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package gallery holds the gallery posts of the accounts of the instance and
// the marks of the accounts that liked them.
//
// The upstream implementation lives in
// packages/backend/src/core/entities/GalleryPostEntityService.ts and
// packages/backend/src/core/entities/GalleryLikeEntityService.ts. The feature
// was retired and its two tables with it, so the tables come back with
// migrations/0058 and the package starts from them.
//
// The package holds the rules and the tables. A gallery post has no policy of
// a role: the rate of the endpoints that write one is the only limit, so
// nothing of the role domain is read here.
package gallery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors a caller reacts to.
var (
	// ErrNoSuchPost is returned when the post is not there.
	ErrNoSuchPost = errors.New("gallery: the post is not there")
	// ErrYourPost is returned when the account tries to like its own post.
	ErrYourPost = errors.New("gallery: the post belongs to the caller")
	// ErrAlreadyLiked is returned when the account liked the post already.
	ErrAlreadyLiked = errors.New("gallery: the post is liked already")
	// ErrNotLiked is returned when the account has not liked the post.
	ErrNotLiked = errors.New("gallery: the post is not liked")
)

// Service keeps the gallery posts of the instance.
type Service struct {
	queries  *sqlc.Queries
	pool     *db.Pool
	featured *featured.Service
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, featuredService *featured.Service) *Service {
	return &Service{queries: queries, pool: pool, featured: featuredService}
}

// Post is the set of properties a gallery post is written with.
type Post struct {
	// Title is the name of the post.
	Title string
	// Description is the line under the title, and nil means none.
	Description *string
	// FileIDs names the files of the post.
	FileIDs []string
	// IsSensitive marks the post as sensitive.
	IsSensitive bool
}

// Patch is the set of changes of a gallery post.
//
// A property that is left out keeps the value the post has. The description
// needs the flag beside it because a null is a value of its own: it clears the
// description, while a description that the caller left out keeps it.
type Patch struct {
	// Title is the new name, and nil keeps the name the post has.
	Title *string
	// DescriptionSet tells whether the caller named the description.
	DescriptionSet bool
	// Description is the new line, and nil clears it when DescriptionSet is
	// true.
	Description *string
	// FileIDs are the new files, and nil keeps the files the post has.
	FileIDs []string
	// IsSensitive is the new sensitivity.
	IsSensitive bool
}

// ListOptions describes a page of posts.
type ListOptions struct {
	// Limit is the number of posts the page holds.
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

// Create writes a post of the account.
func (s *Service) Create(ctx context.Context, ownerID string, post Post) (*sqlc.GalleryPost, error) {
	moment := time.Now()
	fileIDs := post.FileIDs
	if fileIDs == nil {
		fileIDs = []string{}
	}

	created := sqlc.GalleryPost{
		ID:          mid.AID(moment),
		UpdatedAt:   pgtype.Timestamptz{Time: moment, Valid: true},
		Title:       post.Title,
		Description: post.Description,
		UserID:      ownerID,
		FileIDs:     fileIDs,
		IsSensitive: post.IsSensitive,
		Tags:        []string{},
	}

	err := s.queries.GalleryPostCreate(ctx, sqlc.GalleryPostCreateParams{
		ID:          created.ID,
		Moment:      created.UpdatedAt,
		Title:       created.Title,
		Description: created.Description,
		UserID:      created.UserID,
		FileIDs:     created.FileIDs,
		IsSensitive: created.IsSensitive,
	})
	if err != nil {
		return nil, fmt.Errorf("gallery: write the post: %w", err)
	}
	return &created, nil
}

// Update changes the properties of a post.
//
// The rules are the ones of the upstream gallery/posts/update endpoint: only
// the owner changes a row, and the endpoint answers the post by its identifier
// afterwards. A caller that names a post of another account therefore gets the
// post unchanged rather than an error, which is what the upstream update
// answers as well.
func (s *Service) Update(ctx context.Context, ownerID, postID string, patch Patch) (*sqlc.GalleryPost, error) {
	found, err := s.Find(ctx, postID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, ErrNoSuchPost
	}
	if found.UserID != ownerID {
		return found, nil
	}

	err = s.queries.GalleryPostUpdate(ctx, sqlc.GalleryPostUpdateParams{
		Moment:           pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Title:            patch.Title,
		DescriptionGiven: patch.DescriptionSet,
		Description:      patch.Description,
		FileIDs:          patch.FileIDs,
		IsSensitive:      patch.IsSensitive,
		ID:               postID,
		UserID:           ownerID,
	})
	if err != nil {
		return nil, fmt.Errorf("gallery: update the post: %w", err)
	}

	updated, err := s.Find(ctx, postID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrNoSuchPost
	}
	return updated, nil
}

// Delete takes a post away.
//
// The marks of the accounts that liked it go with it, because the schema
// cascades on the identifier of the post. Who may delete a post is the decision
// of the endpoint: the upstream gallery/posts/delete endpoint answers a
// moderator who deletes the post of another account as well.
func (s *Service) Delete(ctx context.Context, postID string) error {
	if err := s.queries.GalleryPostDelete(ctx, postID); err != nil {
		return fmt.Errorf("gallery: delete the post: %w", err)
	}
	return nil
}

// DeleteByModerator takes the post of another account away and writes the
// moderation down in the log.
//
// The rules are the ones of the upstream gallery/posts/delete endpoint: the
// post goes first, and the log names the moderator, the owner and the row.
func (s *Service) DeleteByModerator(ctx context.Context, moderatorID string, post *sqlc.GalleryPost, ownerUsername string) error {
	if err := s.Delete(ctx, post.ID); err != nil {
		return err
	}
	if err := moderationlog.New(s.queries).Log(ctx, moderatorID, "deleteGalleryPost", map[string]any{
		"postId":           post.ID,
		"postUserId":       post.UserID,
		"postUserUsername": ownerUsername,
		"post":             postRow(post),
	}); err != nil {
		return fmt.Errorf("gallery: write the moderation log: %w", err)
	}
	return nil
}

// Find returns the post with the given identifier, or nil when there is none.
func (s *Service) Find(ctx context.Context, postID string) (*sqlc.GalleryPost, error) {
	found, err := s.queries.GalleryPostOfID(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gallery: look up the post: %w", err)
	}
	return &found, nil
}

// All returns a page of every post of the instance.
func (s *Service) All(ctx context.Context, opts ListOptions) ([]*sqlc.GalleryPost, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	rows, err := s.queries.GalleryPosts(ctx, sqlc.GalleryPostsParams{
		SinceID:   since,
		UntilID:   until,
		Ascending: ascending,
		Limit:     notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("gallery: read the posts: %w", err)
	}
	return pointerPosts(rows), nil
}

// OfOwner returns a page of the posts of an account.
func (s *Service) OfOwner(ctx context.Context, userID string, opts ListOptions) ([]*sqlc.GalleryPost, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	rows, err := s.queries.GalleryPostsOfOwner(ctx, sqlc.GalleryPostsOfOwnerParams{
		UserID:    userID,
		SinceID:   since,
		UntilID:   until,
		Ascending: ascending,
		Limit:     notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("gallery: read the posts of the account: %w", err)
	}
	return pointerPosts(rows), nil
}

// ByIDs returns the posts with the given identifiers, newest first.
//
// A post that is not there is left out rather than answered as an error, which
// is what the upstream gallery/featured endpoint reads after a post it ranked
// was deleted.
func (s *Service) ByIDs(ctx context.Context, postIDs []string) ([]*sqlc.GalleryPost, error) {
	if len(postIDs) == 0 {
		return nil, nil
	}

	rows, err := s.queries.GalleryPostsByIDs(ctx, postIDs)
	if err != nil {
		return nil, fmt.Errorf("gallery: read the posts by their identifiers: %w", err)
	}
	return pointerPosts(rows), nil
}

// Popular returns the ten posts that were liked the most.
func (s *Service) Popular(ctx context.Context) ([]*sqlc.GalleryPost, error) {
	rows, err := s.queries.GalleryPostsPopular(ctx)
	if err != nil {
		return nil, fmt.Errorf("gallery: read the popular posts: %w", err)
	}
	return pointerPosts(rows), nil
}

// Like marks a post as liked by the account.
//
// The mark and the count of the likes are written in one transaction, so a
// count that disagrees with the marks is not a state a caller can observe. The
// ranking of the featured posts is updated after the commit, because it is a
// best-effort side effect rather than part of the write.
func (s *Service) Like(ctx context.Context, userID, postID string) error {
	var post sqlc.GalleryPost

	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		found, err := q.GalleryPostOfID(ctx, postID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPost
		}
		if err != nil {
			return fmt.Errorf("gallery: look up the post: %w", err)
		}
		if found.UserID == userID {
			return ErrYourPost
		}

		if _, err := q.GalleryLikeOf(ctx, sqlc.GalleryLikeOfParams{
			PostID: postID,
			UserID: userID,
		}); err == nil {
			return ErrAlreadyLiked
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("gallery: look up the like: %w", err)
		}

		err = q.GalleryLikeCreate(ctx, sqlc.GalleryLikeCreateParams{
			ID:     mid.AID(time.Now()),
			UserID: userID,
			PostID: postID,
		})
		if isUniqueViolation(err) {
			return ErrAlreadyLiked
		}
		if err != nil {
			return fmt.Errorf("gallery: write the like: %w", err)
		}

		if err := q.GalleryLikedCountIncrement(ctx, postID); err != nil {
			return fmt.Errorf("gallery: count the likes: %w", err)
		}

		post = found
		return nil
	})
	if err != nil {
		return err
	}

	s.rank(post, 1)
	return nil
}

// Unlike takes the mark of the account off a post.
func (s *Service) Unlike(ctx context.Context, userID, postID string) error {
	var post sqlc.GalleryPost

	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		found, err := q.GalleryPostOfID(ctx, postID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchPost
		}
		if err != nil {
			return fmt.Errorf("gallery: look up the post: %w", err)
		}

		mark, err := q.GalleryLikeOf(ctx, sqlc.GalleryLikeOfParams{
			PostID: postID,
			UserID: userID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotLiked
		}
		if err != nil {
			return fmt.Errorf("gallery: look up the like: %w", err)
		}

		if err := q.GalleryLikeDelete(ctx, mark.ID); err != nil {
			return fmt.Errorf("gallery: take the like away: %w", err)
		}
		if err := q.GalleryLikedCountDecrement(ctx, postID); err != nil {
			return fmt.Errorf("gallery: count the likes: %w", err)
		}

		post = found
		return nil
	})
	if err != nil {
		return err
	}

	s.rank(post, -1)
	return nil
}

// LikedAmong returns the posts of the list that the account liked.
func (s *Service) LikedAmong(ctx context.Context, userID string, postIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(postIDs) == 0 {
		return out, nil
	}

	ids, err := s.queries.GalleryLikeIDsOfUser(ctx, sqlc.GalleryLikeIDsOfUserParams{
		UserID:  userID,
		PostIDs: postIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("gallery: read the likes: %w", err)
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// LikesOfUser returns a page of the marks of an account, each with its post.
func (s *Service) LikesOfUser(ctx context.Context, userID string, opts ListOptions) ([]sqlc.GalleryLikesOfUserRow, error) {
	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)

	rows, err := s.queries.GalleryLikesOfUser(ctx, sqlc.GalleryLikesOfUserParams{
		UserID:    userID,
		SinceID:   since,
		UntilID:   until,
		Ascending: ascending,
		Limit:     notequery.Limit(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("gallery: read the marks of the account: %w", err)
	}
	return rows, nil
}

// rank lets a post join the ranking of the featured posts.
//
// The rules are the ones of the upstream gallery/posts/like and
// gallery/posts/unlike endpoints: a post joins the ranking only while it is
// younger than the ranking window.
func (s *Service) rank(post sqlc.GalleryPost, score float64) {
	if s.featured == nil {
		return
	}
	created, err := mid.ParseAID(post.ID)
	if err != nil {
		return
	}
	if time.Since(created) >= featured.GalleryPostsRankingWindow {
		return
	}
	s.featured.UpdateGalleryPostsRanking(post.ID, score)
}

// pointerPosts turns the rows of a query into the posts of a list.
func pointerPosts(rows []sqlc.GalleryPost) []*sqlc.GalleryPost {
	out := make([]*sqlc.GalleryPost, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}

// isUniqueViolation reports whether the database refused a row because a
// unique index already held it.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// postRow renders the raw row of a post, the shape the upstream backend
// writes down in the log of the moderation.
func postRow(post *sqlc.GalleryPost) map[string]any {
	var updatedAt any
	if sqlc.HasMoment(post.UpdatedAt) {
		updatedAt = sqlc.Moment(post.UpdatedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
	}
	return map[string]any{
		"id":          post.ID,
		"updatedAt":   updatedAt,
		"title":       post.Title,
		"description": post.Description,
		"userId":      post.UserID,
		"fileIds":     post.FileIDs,
		"isSensitive": post.IsSensitive,
		"likedCount":  post.LikedCount,
		"tags":        post.Tags,
	}
}
