/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package studio owns private drafts and the currently published snapshots.
package studio

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	MaxTitleLength   = 256
	MaxSummaryLength = 1024
	MaxBodyBytes     = 64 * 1024
	MaxRequestID     = 128
	MaxPageSize      = 50
	MaxCursorLength  = 128
	defaultPageSize  = 20
)

var (
	ErrNotFound         = errors.New("studio: content not found")
	ErrIneligibleAuthor = errors.New("studio: an active local author is required")
	ErrInvalidInput     = errors.New("studio: invalid input")
	ErrVersionConflict  = errors.New("studio: workspace version changed")
	ErrDraftChanged     = errors.New("studio: revision is not the current draft")
	ErrRequestConflict  = errors.New("studio: request ID was used with different input")
	ErrIncompleteDraft  = errors.New("studio: publication requires a title and body")
)

type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
}

func NewService(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

type Draft struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
}

type WriteResult struct {
	ContentID           string  `json:"contentId"`
	DraftRevisionID     string  `json:"draftRevisionId"`
	ActivePublicationID *string `json:"activePublicationId"`
	Version             int64   `json:"version,string"`
}

type WorkspaceSummary struct {
	WriteResult
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Workspace struct {
	WorkspaceSummary
	Body                string  `json:"body"`
	BodyFormat          string  `json:"bodyFormat"`
	PublishedRevisionID *string `json:"publishedRevisionId"`
}

type WorkspacePage struct {
	Items      []WorkspaceSummary `json:"items"`
	NextCursor *string            `json:"nextCursor"`
}

type Author struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

type Publication struct {
	Draft
	ContentID     string    `json:"contentId"`
	PublicationID string    `json:"publicationId"`
	Kind          string    `json:"kind"`
	BodyFormat    string    `json:"bodyFormat"`
	Audience      string    `json:"audience"`
	PublishedAt   time.Time `json:"publishedAt"`
	Author        Author    `json:"author"`
}

func (s *Service) GetWorkspace(ctx context.Context, ownerID, contentID string) (Workspace, error) {
	if !mid.AIDRe.MatchString(contentID) {
		return Workspace{}, ErrNotFound
	}
	row, err := s.queries.StudioGetWorkspace(ctx, sqlc.StudioGetWorkspaceParams{ID: contentID, OwnerID: ownerID})
	if err != nil {
		return Workspace{}, studioReadError("read workspace", err)
	}
	return Workspace{
		WorkspaceSummary: WorkspaceSummary{
			WriteResult: WriteResult{ContentID: row.ID, DraftRevisionID: row.DraftRevisionID,
				ActivePublicationID: row.ActivePublicationID, Version: row.Version},
			Kind: row.Kind, Title: row.Title, Summary: row.Summary, UpdatedAt: row.UpdatedAt.Time.UTC(),
		},
		Body: row.Body, BodyFormat: row.BodyFormat, PublishedRevisionID: row.PublishedRevisionID,
	}, nil
}

func (s *Service) ListOwned(ctx context.Context, ownerID, cursor string, limit int) (WorkspacePage, error) {
	if limit == 0 {
		limit = defaultPageSize
	}
	if limit < 1 || limit > MaxPageSize {
		return WorkspacePage{}, ErrInvalidInput
	}
	before, beforeID, err := parseCursor(cursor)
	if err != nil {
		return WorkspacePage{}, err
	}

	rows, err := s.queries.StudioListOwned(ctx, sqlc.StudioListOwnedParams{
		OwnerID: ownerID, BeforeUpdatedAt: before, BeforeID: beforeID, PageSize: int32(limit + 1),
	})
	if err != nil {
		return WorkspacePage{}, fmt.Errorf("studio: list workspaces: %w", err)
	}
	var nextCursor *string
	if len(rows) > limit {
		last := rows[limit-1]
		token := last.UpdatedAt.Time.UTC().Format(time.RFC3339Nano) + "/" + last.ID
		encoded := base64.RawURLEncoding.EncodeToString([]byte(token))
		nextCursor = &encoded
		rows = rows[:limit]
	}

	items := make([]WorkspaceSummary, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkspaceSummary{
			WriteResult: WriteResult{ContentID: row.ID, DraftRevisionID: row.DraftRevisionID,
				ActivePublicationID: row.ActivePublicationID, Version: row.Version},
			Kind: row.Kind, Title: row.Title, Summary: row.Summary, UpdatedAt: row.UpdatedAt.Time.UTC(),
		})
	}
	return WorkspacePage{Items: items, NextCursor: nextCursor}, nil
}

func parseCursor(cursor string) (pgtype.Timestamptz, *string, error) {
	if cursor == "" {
		return pgtype.Timestamptz{}, nil, nil
	}
	if len(cursor) > MaxCursorLength {
		return pgtype.Timestamptz{}, nil, ErrInvalidInput
	}
	payload, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return pgtype.Timestamptz{}, nil, ErrInvalidInput
	}
	moment, id, _ := strings.Cut(string(payload), "/")
	updatedAt, err := time.Parse(time.RFC3339Nano, moment)
	if err != nil || !mid.AIDRe.MatchString(id) {
		return pgtype.Timestamptz{}, nil, ErrInvalidInput
	}
	return pgtype.Timestamptz{Time: updatedAt, Valid: true}, &id, nil
}

// GetPublication reads the current snapshot using its Content ID.
func (s *Service) GetPublication(ctx context.Context, contentID string, visitor bool) (Publication, error) {
	if !mid.AIDRe.MatchString(contentID) {
		return Publication{}, ErrNotFound
	}
	if visitor {
		hide, _, err := notequery.VisitorFlags(ctx, s.pool)
		if err != nil {
			return Publication{}, fmt.Errorf("studio: read visitor policy: %w", err)
		}
		if hide {
			return Publication{}, ErrNotFound
		}
	}
	row, err := s.queries.StudioGetPublication(ctx, contentID)
	if err != nil {
		return Publication{}, studioReadError("read publication", err)
	}
	return Publication{
		Draft:     Draft{Title: row.Title, Summary: row.Summary, Body: row.Body},
		ContentID: row.ID, PublicationID: row.PublicationID, Kind: row.Kind, BodyFormat: row.BodyFormat, Audience: row.Audience,
		PublishedAt: row.PublishedAt.Time.UTC(), Author: Author{ID: row.AuthorID, Username: row.Username},
	}, nil
}

func studioReadError(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("studio: %s: %w", operation, err)
}

func (d Draft) valid() bool {
	return len(d.Body) <= MaxBodyBytes && utf8.RuneCountInString(d.Title) <= MaxTitleLength &&
		utf8.RuneCountInString(d.Summary) <= MaxSummaryLength &&
		validText(d.Title) && validText(d.Summary) && validText(d.Body)
}

func validText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}
