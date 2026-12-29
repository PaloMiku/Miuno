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
	"log/slog"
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
	ReplyID        *string
	ReplyUsername  *string
	LikeCount      int32
	Liked          bool
	Body           string
	CreatedAt      time.Time
	CanDelete      bool
}

type ParagraphCommentCount struct {
	ParagraphIndex int32
	CommentCount   int32
}

func commentView(row sqlc.NovelCommentBookListRow) Comment {
	return Comment{
		ID: row.ID, UserID: row.UserID, Username: row.Username, BookID: row.BookID,
		ChapterID: row.ChapterID, Kind: row.Kind, ParagraphIndex: row.ParagraphIndex,
		ReplyID: row.ReplyID, ReplyUsername: row.ReplyUsername, LikeCount: row.LikeCount, Liked: row.Liked,
		Body: row.Body, CreatedAt: row.CreatedAt.Time, CanDelete: row.CanDelete != nil && *row.CanDelete,
	}
}

func validCommentBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 2000 || strings.ContainsRune(body, 0) {
		return "", ErrInvalid
	}
	return body, nil
}

func (s *Service) ListBookComments(ctx context.Context, bookID, viewer, before, commentID string) ([]Comment, error) {
	rows, err := s.queries.NovelCommentBookList(ctx, sqlc.NovelCommentBookListParams{
		Viewer:    viewer,
		BookID:    bookID,
		CommentID: commentID,
		BeforeID:  before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list book comments: %w", err)
	}
	out := make([]Comment, 0, len(rows))
	for _, row := range rows {
		out = append(out, commentView(row))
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

func (s *Service) ListParagraphComments(ctx context.Context, chapterID, viewer string, paragraphIndex int32, before, commentID string) ([]Comment, error) {
	rows, err := s.queries.NovelCommentParagraphList(ctx, sqlc.NovelCommentParagraphListParams{
		Viewer:         viewer,
		ChapterID:      chapterID,
		ParagraphIndex: paragraphIndex,
		CommentID:      commentID,
		BeforeID:       before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list paragraph comments: %w", err)
	}
	out := make([]Comment, 0, len(rows))
	for _, row := range rows {
		out = append(out, commentView(sqlc.NovelCommentBookListRow(row)))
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

func (s *Service) ListChapterComments(ctx context.Context, chapterID, viewer, before, commentID string) ([]Comment, error) {
	rows, err := s.queries.NovelCommentChapterList(ctx, sqlc.NovelCommentChapterListParams{
		Viewer:    viewer,
		ChapterID: chapterID,
		CommentID: commentID,
		BeforeID:  before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list chapter comments: %w", err)
	}
	out := make([]Comment, 0, len(rows))
	for _, row := range rows {
		out = append(out, commentView(sqlc.NovelCommentBookListRow(row)))
	}
	return out, nil
}

func (s *Service) CreateChapterComment(ctx context.Context, userID, chapterID, body string) (string, error) {
	body, err := validCommentBody(body)
	if err != nil {
		return "", err
	}
	id := mid.AID(time.Now())
	rows, err := s.queries.NovelCommentChapterCreate(ctx, sqlc.NovelCommentChapterCreateParams{
		ID:        id,
		UserID:    userID,
		Body:      body,
		ChapterID: chapterID,
	})
	if err != nil {
		return "", fmt.Errorf("novel: create chapter comment: %w", err)
	}
	if rows == 0 {
		return "", ErrMissing
	}
	return id, nil
}

func (s *Service) ReplyToComment(ctx context.Context, userID, commentID, body string) (string, error) {
	body, err := validCommentBody(body)
	if err != nil {
		return "", err
	}
	id := mid.AID(time.Now())
	recipient, err := s.queries.NovelCommentReply(ctx, sqlc.NovelCommentReplyParams{ID: id, UserID: userID, CommentID: commentID, Body: body})
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrCommentMissing
	}
	if err != nil {
		return "", fmt.Errorf("novel: reply to comment: %w", err)
	}
	s.notifyComment(ctx, recipient, userID, id, "novelCommentReply")
	return id, nil
}

func (s *Service) SetCommentLike(ctx context.Context, userID, commentID string, liked bool) (int32, error) {
	result, err := s.queries.NovelCommentLikeSet(ctx, sqlc.NovelCommentLikeSetParams{CommentID: commentID, UserID: userID, Liked: liked})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrCommentMissing
	}
	if err != nil {
		return 0, fmt.Errorf("novel: set comment like: %w", err)
	}
	if result.NewlyLiked {
		s.notifyComment(ctx, result.Recipient, userID, commentID, "novelCommentLike")
	}
	return result.LikeCount, nil
}

func (s *Service) notifyComment(ctx context.Context, recipient, actor, commentID, kind string) {
	if recipient == actor {
		return
	}
	// The comment or like has committed. A delivery failure must not invite a duplicate write.
	if err := s.notifications.Create(ctx, recipient, sqlc.Notification{Type: kind, NotifierID: actor, NovelCommentID: commentID}); err != nil {
		slog.WarnContext(ctx, "novel: notify comment author", "comment", commentID, "kind", kind, "error", err)
	}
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
