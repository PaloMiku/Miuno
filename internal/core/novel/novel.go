// SPDX-FileCopyrightText: Miuno
// SPDX-License-Identifier: AGPL-3.0-only

// Package novel manages standalone fiction and author-owned drafts.
package novel

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

var (
	ErrMissing = errors.New("novel not found")
	ErrInvalid = errors.New("invalid novel")
)

type Service struct{ queries *sqlc.Queries }

func NewService(q *sqlc.Queries) *Service { return &Service{queries: q} }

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
	Draft               bool
}

func (s *Service) Save(ctx context.Context, author, id string, m Manuscript) (string, error) {
	m.Title = strings.TrimSpace(m.Title)
	m.Series = strings.TrimSpace(m.Series)
	if m.Title == "" || (!m.Draft && strings.TrimSpace(m.Body) == "") ||
		utf8.RuneCountInString(m.Title) > 150 || utf8.RuneCountInString(m.Series) > 100 ||
		utf8.RuneCountInString(m.Body) > 50000 || strings.ContainsRune(m.Body, 0) || strings.ContainsRune(m.Title+m.Series, 0) {
		return "", ErrInvalid
	}
	p := sqlc.NovelCreateParams{ID: id, AuthorID: author, Title: m.Title, Series: m.Series, Body: m.Body, Draft: m.Draft}
	if id == "" {
		p.ID = mid.AID(time.Now())
		return p.ID, s.queries.NovelCreate(ctx, p)
	}
	count, err := s.queries.NovelUpdate(ctx, sqlc.NovelUpdateParams(p))
	if err == nil && count == 0 {
		return "", ErrMissing
	}
	return id, err
}

func (s *Service) Delete(ctx context.Context, id, author string) error {
	count, err := s.queries.NovelDelete(ctx, sqlc.NovelDeleteParams{ID: id, AuthorID: author})
	if err == nil && count == 0 {
		return ErrMissing
	}
	return err
}
