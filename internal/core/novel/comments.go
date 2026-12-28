/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package novel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

var (
	ErrCommentMissing = errors.New("novel comment not found")
	paragraphBreak    = regexp.MustCompile(`\r?\n\s*\r?\n`)
)

type Comment struct {
	ID             string
	UserID         string
	Username       string
	BookID         string
	ChapterID      *string
	Kind           string
	ParagraphIndex *int32
	Rating         *int16
	Body           string
	CreatedAt      time.Time
	CanDelete      bool
}

type ParagraphCommentCount struct {
	ParagraphIndex int32
	CommentCount   int32
}

type ReviewPage struct {
	Items         []Comment
	ReviewCount   int32
	RatingAverage float64
}

func commentView(id, userID, username, bookID string, chapterID *string, kind string, paragraphIndex *int32, rating *int16, body string, createdAt time.Time, canDelete *bool) Comment {
	can := canDelete != nil && *canDelete
	return Comment{
		ID:             id,
		UserID:         userID,
		Username:       username,
		BookID:         bookID,
		ChapterID:      chapterID,
		Kind:           kind,
		ParagraphIndex: paragraphIndex,
		Rating:         rating,
		Body:           body,
		CreatedAt:      createdAt,
		CanDelete:      can,
	}
}

func validCommentBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 2000 || strings.ContainsRune(body, 0) {
		return "", ErrInvalid
	}
	return body, nil
}

func validReviewBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if utf8.RuneCountInString(body) > 2000 || strings.ContainsRune(body, 0) {
		return "", ErrInvalid
	}
	return body, nil
}

func (s *Service) ListBookComments(ctx context.Context, bookID, viewer, before string) ([]Comment, error) {
	rows, err := s.queries.NovelCommentBookList(ctx, sqlc.NovelCommentBookListParams{
		Viewer:   viewer,
		BookID:   bookID,
		BeforeID: before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list book comments: %w", err)
	}
	out := make([]Comment, 0, len(rows))
	for _, row := range rows {
		out = append(out, commentView(row.ID, row.UserID, row.Username, row.BookID, row.ChapterID, row.Kind, row.ParagraphIndex, row.Rating, row.Body, row.CreatedAt.Time, row.CanDelete))
	}
	return out, nil
}

func (s *Service) CreateBookComment(ctx context.Context, userID, bookID, body string) (string, error) {
	body, err := validCommentBody(body)
	if err != nil {
		return "", err
	}
	id := mid.AID(time.Now())
	rows, err := s.queries.NovelCommentBookCreate(ctx, sqlc.NovelCommentBookCreateParams{
		ID:     id,
		UserID: userID,
		Body:   body,
		BookID: bookID,
	})
	if err != nil {
		return "", fmt.Errorf("novel: create book comment: %w", err)
	}
	if rows == 0 {
		return "", ErrBookMissing
	}
	return id, nil
}

func (s *Service) ListParagraphComments(ctx context.Context, chapterID, viewer string, paragraphIndex int32, before string) ([]Comment, error) {
	rows, err := s.queries.NovelCommentParagraphList(ctx, sqlc.NovelCommentParagraphListParams{
		Viewer:         viewer,
		ChapterID:      chapterID,
		ParagraphIndex: paragraphIndex,
		BeforeID:       before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list paragraph comments: %w", err)
	}
	out := make([]Comment, 0, len(rows))
	for _, row := range rows {
		out = append(out, commentView(row.ID, row.UserID, row.Username, row.BookID, row.ChapterID, row.Kind, row.ParagraphIndex, row.Rating, row.Body, row.CreatedAt.Time, row.CanDelete))
	}
	return out, nil
}

func paragraphCount(body string) int {
	count := 0
	for _, paragraph := range paragraphBreak.Split(body, -1) {
		if strings.TrimSpace(paragraph) != "" {
			count++
		}
	}
	return count
}

func (s *Service) CreateParagraphComment(ctx context.Context, userID, chapterID string, paragraphIndex int32, body string) (string, error) {
	body, err := validCommentBody(body)
	if err != nil {
		return "", err
	}
	if paragraphIndex < 0 {
		return "", ErrInvalid
	}
	chapter, err := s.queries.NovelCommentChapterBody(ctx, sqlc.NovelCommentChapterBodyParams{ChapterID: chapterID, Viewer: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrMissing
	}
	if err != nil {
		return "", fmt.Errorf("novel: load chapter for comment: %w", err)
	}
	if int(paragraphIndex) >= paragraphCount(chapter.Body) {
		return "", ErrInvalid
	}
	id := mid.AID(time.Now())
	rows, err := s.queries.NovelCommentParagraphCreate(ctx, sqlc.NovelCommentParagraphCreateParams{
		ID:             id,
		UserID:         userID,
		ParagraphIndex: paragraphIndex,
		Body:           body,
		ChapterID:      chapterID,
	})
	if err != nil {
		return "", fmt.Errorf("novel: create paragraph comment: %w", err)
	}
	if rows == 0 {
		return "", ErrMissing
	}
	return id, nil
}

func (s *Service) ParagraphCommentCounts(ctx context.Context, chapterID, viewer string) ([]ParagraphCommentCount, error) {
	rows, err := s.queries.NovelCommentParagraphCounts(ctx, sqlc.NovelCommentParagraphCountsParams{ChapterID: chapterID, Viewer: viewer})
	if err != nil {
		return nil, fmt.Errorf("novel: paragraph comment counts: %w", err)
	}
	out := make([]ParagraphCommentCount, 0, len(rows))
	for _, row := range rows {
		out = append(out, ParagraphCommentCount{ParagraphIndex: row.ParagraphIndex, CommentCount: row.CommentCount})
	}
	return out, nil
}

func (s *Service) ListReviews(ctx context.Context, chapterID, viewer, before string) (ReviewPage, error) {
	summary, err := s.queries.NovelCommentReviewSummary(ctx, sqlc.NovelCommentReviewSummaryParams{ChapterID: chapterID, Viewer: viewer})
	if err != nil {
		return ReviewPage{}, fmt.Errorf("novel: review summary: %w", err)
	}
	rows, err := s.queries.NovelCommentReviewList(ctx, sqlc.NovelCommentReviewListParams{Viewer: viewer, ChapterID: chapterID, BeforeID: before})
	if err != nil {
		return ReviewPage{}, fmt.Errorf("novel: list reviews: %w", err)
	}
	items := make([]Comment, 0, len(rows))
	for _, row := range rows {
		items = append(items, commentView(row.ID, row.UserID, row.Username, row.BookID, row.ChapterID, row.Kind, row.ParagraphIndex, row.Rating, row.Body, row.CreatedAt.Time, row.CanDelete))
	}
	return ReviewPage{Items: items, ReviewCount: summary.ReviewCount, RatingAverage: summary.RatingAverage}, nil
}

func (s *Service) SaveReview(ctx context.Context, userID, chapterID string, rating int16, body string) (string, error) {
	if rating < 1 || rating > 5 {
		return "", ErrInvalid
	}
	body, err := validReviewBody(body)
	if err != nil {
		return "", err
	}
	id := mid.AID(time.Now())
	saved, err := s.queries.NovelCommentReviewUpsert(ctx, sqlc.NovelCommentReviewUpsertParams{
		ID:        id,
		UserID:    userID,
		Rating:    rating,
		Body:      body,
		ChapterID: chapterID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrMissing
	}
	if err != nil {
		return "", fmt.Errorf("novel: save review: %w", err)
	}
	return saved, nil
}

func (s *Service) DeleteComment(ctx context.Context, userID, commentID string) error {
	rows, err := s.queries.NovelCommentDelete(ctx, sqlc.NovelCommentDeleteParams{CommentID: commentID, UserID: userID})
	if err != nil {
		return fmt.Errorf("novel: delete comment: %w", err)
	}
	if rows == 0 {
		return ErrCommentMissing
	}
	return nil
}
