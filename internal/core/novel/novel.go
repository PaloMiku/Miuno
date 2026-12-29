// SPDX-FileCopyrightText: Miuno
// SPDX-License-Identifier: AGPL-3.0-only

// Package novel manages books, chapters and author-owned drafts.
package novel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

var (
	ErrMissing       = errors.New("novel not found")
	ErrBookMissing   = errors.New("novel book not found")
	ErrVolumeMissing = errors.New("novel volume not found")
	ErrInvalid       = errors.New("invalid novel")
)

type Service struct {
	pool          *db.Pool
	queries       *sqlc.Queries
	notifications *notification.Service
}

func NewService(pool *db.Pool, q *sqlc.Queries, notifications *notification.Service) *Service {
	return &Service{pool: pool, queries: q, notifications: notifications}
}

func (s *Service) withTx(ctx context.Context, fn func(context.Context, *sqlc.Queries) error) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(ctx, sqlc.New(tx))
	})
}

func (s *Service) List(ctx context.Context, owner, author, series, before string) ([]sqlc.NovelListRow, error) {
	if owner != "" {
		author = owner
	}
	return s.queries.NovelList(ctx, sqlc.NovelListParams{Owner: owner, Author: author, SeriesName: series, BeforeID: before})
}

func (s *Service) Show(ctx context.Context, id, viewer string) (sqlc.NovelShowRow, error) {
	row, err := s.queries.NovelShow(ctx, sqlc.NovelShowParams{ID: id, Viewer: viewer})
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMissing
	}
	return row, err
}

type Manuscript struct {
	Title, Series, Body string
	Afterword           string
	AfterwordSet        bool
	Draft               bool
	VolumeID            string
	VolumeSet           bool
}

func (s *Service) Save(ctx context.Context, author, id string, m Manuscript) (string, error) {
	m, err := validateManuscript(m)
	if err != nil {
		return "", err
	}

	if id != "" {
		var volumeID *string
		if m.VolumeSet && m.VolumeID != "" {
			chapter, err := s.queries.NovelChapterContext(ctx, sqlc.NovelChapterContextParams{
				ChapterID: id,
				Viewer:    author,
			})
			if errors.Is(err, sql.ErrNoRows) {
				return "", ErrMissing
			}
			if err != nil {
				return "", fmt.Errorf("novel: check chapter for volume: %w", err)
			}
			if chapter.AuthorID != author {
				return "", ErrMissing
			}
			if err := s.checkVolume(ctx, m.VolumeID, chapter.BookID, author); err != nil {
				return "", err
			}
			value := m.VolumeID
			volumeID = &value
		}
		count, err := s.queries.NovelUpdate(ctx, sqlc.NovelUpdateParams{
			ID:           id,
			AuthorID:     author,
			Title:        m.Title,
			Series:       m.Series,
			Body:         m.Body,
			Draft:        m.Draft,
			Afterword:    m.Afterword,
			AfterwordSet: m.AfterwordSet,
			VolumeSet:    m.VolumeSet,
			VolumeID:     volumeID,
		})
		if err == nil && count == 0 {
			return "", ErrMissing
		}
		return id, err
	}

	if m.VolumeSet && m.VolumeID != "" {
		return "", ErrInvalid
	}
	novelID := mid.AID(time.Now())
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		bookID, err := legacyBookID(ctx, q, author, novelID, m)
		if err != nil {
			return err
		}
		return q.NovelCreate(ctx, sqlc.NovelCreateParams{
			ID:        novelID,
			AuthorID:  author,
			BookID:    bookID,
			Title:     m.Title,
			Series:    m.Series,
			Body:      m.Body,
			Afterword: m.Afterword,
			Draft:     m.Draft,
		})
	})
	if err != nil {
		return "", fmt.Errorf("novel: save: %w", err)
	}
	return novelID, nil
}

func (s *Service) Delete(ctx context.Context, id, author string) error {
	count, err := s.queries.NovelDelete(ctx, sqlc.NovelDeleteParams{ID: id, AuthorID: author})
	if err == nil && count == 0 {
		return ErrMissing
	}
	return err
}

func (s *Service) checkVolume(ctx context.Context, volumeID, bookID, author string) error {
	volume, err := s.queries.NovelVolumeGet(ctx, volumeID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrVolumeMissing
	}
	if err != nil {
		return fmt.Errorf("novel: read volume: %w", err)
	}
	if volume.BookID != bookID || volume.AuthorID != author {
		return ErrInvalid
	}
	return nil
}

func validateManuscript(m Manuscript) (Manuscript, error) {
	m.Title = strings.TrimSpace(m.Title)
	m.Series = strings.TrimSpace(m.Series)
	m.Afterword = strings.TrimSpace(m.Afterword)
	if !validText(m.Title, 150) || (m.Series != "" && !validText(m.Series, 100)) ||
		(!m.Draft && strings.TrimSpace(m.Body) == "") ||
		utf8.RuneCountInString(m.Body) > 50000 || strings.ContainsRune(m.Body, 0) ||
		utf8.RuneCountInString(m.Afterword) > 5000 || strings.ContainsRune(m.Afterword, 0) {
		return m, ErrInvalid
	}
	return m, nil
}

func validText(value string, max int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= max && !strings.ContainsRune(value, 0)
}

func legacyBookID(ctx context.Context, q *sqlc.Queries, author, novelID string, m Manuscript) (string, error) {
	if m.Series != "" {
		bookID, err := q.NovelBookIDForSeries(ctx, sqlc.NovelBookIDForSeriesParams{
			AuthorID: author,
			Series:   m.Series,
		})
		if err == nil {
			return bookID, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("novel: find series book: %w", err)
		}
	}
	bookID := mid.AID(time.Now())
	title := m.Title
	if m.Series != "" {
		title = m.Series
	}
	if err := q.NovelBookCreate(ctx, sqlc.NovelBookCreateParams{
		ID:          bookID,
		AuthorID:    author,
		Title:       title,
		Description: "",
	}); err != nil {
		return "", fmt.Errorf("novel: create legacy book for %s: %w", novelID, err)
	}
	return bookID, nil
}
