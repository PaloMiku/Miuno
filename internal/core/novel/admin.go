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
	"strings"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// AdminBook is a book as an administrator sees it, including drafts and books
// whose author is suspended.
type AdminBook struct {
	ID                   string
	AuthorID             string
	Username             string
	AuthorSuspended      bool
	AuthorDeleted        bool
	Title                string
	Description          string
	CoverURL             *string
	Draft                bool
	ChapterCount         int32
	PublishedCount       int32
	DraftCount           int32
	TotalLength          int32
	LatestChapterID      string
	LatestChapterTitle   string
	LatestChapterExcerpt string
}

// AdminChapter is a chapter as an administrator sees it, including drafts and
// chapters whose author is suspended.
type AdminChapter struct {
	ID              string
	AuthorID        string
	Username        string
	AuthorSuspended bool
	AuthorDeleted   bool
	BookID          string
	BookTitle       string
	BookDescription string
	VolumeID        *string
	Title           string
	Series          string
	Body            string
	Draft           bool
}

func adminSearchPattern(search string) string {
	search = strings.TrimSpace(search)
	if search == "" {
		return ""
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
	return "%" + escaped + "%"
}

func validAdminBookStatus(status string) bool {
	switch status {
	case "", "published", "draft", "empty":
		return true
	default:
		return false
	}
}

func (s *Service) AdminListBooks(ctx context.Context, search, status, author, before string) ([]AdminBook, error) {
	status = strings.TrimSpace(status)
	if !validAdminBookStatus(status) {
		return nil, ErrInvalid
	}
	rows, err := s.queries.NovelAdminBookList(ctx, sqlc.NovelAdminBookListParams{
		Search:   adminSearchPattern(search),
		Status:   status,
		AuthorID: author,
		BeforeID: before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: admin list books: %w", err)
	}
	coverIDs := make([]*string, 0, len(rows))
	for _, row := range rows {
		coverIDs = append(coverIDs, row.CoverFileID)
	}
	coverFiles, err := s.coverFiles(ctx, coverIDs)
	if err != nil {
		return nil, err
	}
	out := make([]AdminBook, 0, len(rows))
	for _, row := range rows {
		out = append(out, AdminBook{
			ID:                   row.ID,
			AuthorID:             row.AuthorID,
			Username:             row.Username,
			AuthorSuspended:      row.AuthorSuspended,
			AuthorDeleted:        row.AuthorDeleted,
			Title:                row.Title,
			Description:          row.Description,
			CoverURL:             coverURL(coverFiles, row.CoverFileID, row.AuthorID),
			Draft:                row.Draft,
			ChapterCount:         row.ChapterCount,
			PublishedCount:       row.PublishedCount,
			DraftCount:           row.DraftCount,
			TotalLength:          row.TotalLength,
			LatestChapterID:      row.LatestChapterID,
			LatestChapterTitle:   row.LatestChapterTitle,
			LatestChapterExcerpt: row.LatestChapterExcerpt,
		})
	}
	return out, nil
}

func (s *Service) AdminShowBook(ctx context.Context, bookID string) (AdminBook, error) {
	row, err := s.queries.NovelAdminBookShow(ctx, bookID)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminBook{}, ErrBookMissing
	}
	if err != nil {
		return AdminBook{}, fmt.Errorf("novel: admin show book: %w", err)
	}
	coverFiles, err := s.coverFiles(ctx, []*string{row.CoverFileID})
	if err != nil {
		return AdminBook{}, err
	}
	return AdminBook{
		ID:                   row.ID,
		AuthorID:             row.AuthorID,
		Username:             row.Username,
		AuthorSuspended:      row.AuthorSuspended,
		AuthorDeleted:        row.AuthorDeleted,
		Title:                row.Title,
		Description:          row.Description,
		CoverURL:             coverURL(coverFiles, row.CoverFileID, row.AuthorID),
		Draft:                row.Draft,
		ChapterCount:         row.ChapterCount,
		PublishedCount:       row.PublishedCount,
		DraftCount:           row.DraftCount,
		TotalLength:          row.TotalLength,
		LatestChapterID:      row.LatestChapterID,
		LatestChapterTitle:   row.LatestChapterTitle,
		LatestChapterExcerpt: row.LatestChapterExcerpt,
	}, nil
}

func (s *Service) AdminBookChapters(ctx context.Context, bookID, before string) ([]ChapterSummary, error) {
	if _, err := s.AdminShowBook(ctx, bookID); err != nil {
		return nil, err
	}
	rows, err := s.queries.NovelAdminBookChapters(ctx, sqlc.NovelAdminBookChaptersParams{
		BookID:   bookID,
		BeforeID: before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: admin list book chapters: %w", err)
	}
	out := make([]ChapterSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, ChapterSummary{
			ID:        row.ID,
			Title:     row.Title,
			Series:    row.Series,
			AuthorID:  row.AuthorID,
			Draft:     row.Draft,
			VolumeID:  row.VolumeID,
			Username:  row.Username,
			Excerpt:   row.Excerpt,
			Length:    row.Length,
			Position:  row.Position,
			UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return out, nil
}

func (s *Service) AdminChapter(ctx context.Context, chapterID string) (AdminChapter, error) {
	row, err := s.queries.NovelAdminChapterShow(ctx, chapterID)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminChapter{}, ErrMissing
	}
	if err != nil {
		return AdminChapter{}, fmt.Errorf("novel: admin show chapter: %w", err)
	}
	return AdminChapter{
		ID:              row.ID,
		AuthorID:        row.AuthorID,
		Username:        row.Username,
		AuthorSuspended: row.AuthorSuspended,
		AuthorDeleted:   row.AuthorDeleted,
		BookID:          row.BookID,
		BookTitle:       row.BookTitle,
		BookDescription: row.BookDescription,
		VolumeID:        row.VolumeID,
		Title:           row.Title,
		Series:          row.Series,
		Body:            row.Body,
		Draft:           row.Draft,
	}, nil
}

func (s *Service) AdminUpdateBook(ctx context.Context, bookID, title, description string, draft bool) error {
	m, err := validateBookManuscript(BookManuscript{Title: title, Description: description})
	if err != nil {
		return err
	}
	count, err := s.queries.NovelAdminBookUpdate(ctx, sqlc.NovelAdminBookUpdateParams{
		BookID:      bookID,
		Title:       m.Title,
		Description: m.Description,
		Draft:       draft,
	})
	if err != nil {
		return fmt.Errorf("novel: admin update book: %w", err)
	}
	if count == 0 {
		return ErrBookMissing
	}
	return nil
}

func (s *Service) AdminDeleteBook(ctx context.Context, bookID string) error {
	count, err := s.queries.NovelAdminBookDelete(ctx, bookID)
	if err != nil {
		return fmt.Errorf("novel: admin delete book: %w", err)
	}
	if count == 0 {
		return ErrBookMissing
	}
	return nil
}

func (s *Service) AdminUpdateChapter(ctx context.Context, chapterID string, m Manuscript) error {
	m, err := validateManuscript(m)
	if err != nil {
		return err
	}
	var volumeID *string
	if m.VolumeSet && m.VolumeID != "" {
		chapter, err := s.queries.NovelAdminChapterShow(ctx, chapterID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMissing
		}
		if err != nil {
			return fmt.Errorf("novel: check chapter for volume: %w", err)
		}
		if err := s.checkVolume(ctx, m.VolumeID, chapter.BookID, chapter.AuthorID); err != nil {
			return err
		}
		value := m.VolumeID
		volumeID = &value
	}
	count, err := s.queries.NovelAdminChapterUpdate(ctx, sqlc.NovelAdminChapterUpdateParams{
		ChapterID: chapterID,
		Title:     m.Title,
		Series:    m.Series,
		Body:      m.Body,
		Draft:     m.Draft,
		VolumeSet: m.VolumeSet,
		VolumeID:  volumeID,
	})
	if err != nil {
		return fmt.Errorf("novel: admin update chapter: %w", err)
	}
	if count == 0 {
		return ErrMissing
	}
	return nil
}

func (s *Service) AdminDeleteChapter(ctx context.Context, chapterID string) error {
	count, err := s.queries.NovelAdminChapterDelete(ctx, chapterID)
	if err != nil {
		return fmt.Errorf("novel: admin delete chapter: %w", err)
	}
	if count == 0 {
		return ErrMissing
	}
	return nil
}
