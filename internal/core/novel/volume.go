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
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

type Volume struct {
	ID           string
	BookID       string
	AuthorID     string
	Title        string
	Position     int32
	ChapterCount int32
}

func (s *Service) ListVolumes(ctx context.Context, bookID, viewer string) ([]Volume, error) {
	visible, err := s.queries.NovelBookVisible(ctx, sqlc.NovelBookVisibleParams{
		BookID: bookID,
		Viewer: viewer,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: check book visibility: %w", err)
	}
	if !visible {
		return nil, ErrBookMissing
	}
	rows, err := s.queries.NovelVolumeList(ctx, sqlc.NovelVolumeListParams{
		BookID: bookID,
		Viewer: viewer,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list volumes: %w", err)
	}
	out := make([]Volume, 0, len(rows))
	for _, row := range rows {
		out = append(out, Volume{
			ID:           row.ID,
			BookID:       row.BookID,
			AuthorID:     row.AuthorID,
			Title:        row.Title,
			Position:     row.Position,
			ChapterCount: row.ChapterCount,
		})
	}
	return out, nil
}

func (s *Service) CreateVolume(ctx context.Context, author, bookID, title string) (string, error) {
	title = strings.TrimSpace(title)
	if !validText(title, 150) {
		return "", ErrInvalid
	}
	id := mid.AID(time.Now())
	count, err := s.queries.NovelVolumeCreate(ctx, sqlc.NovelVolumeCreateParams{
		ID:       id,
		AuthorID: author,
		BookID:   bookID,
		Title:    title,
	})
	if err != nil {
		return "", fmt.Errorf("novel: create volume: %w", err)
	}
	if count == 0 {
		return "", ErrBookMissing
	}
	return id, nil
}

func (s *Service) UpdateVolume(ctx context.Context, author, volumeID, title string) error {
	title = strings.TrimSpace(title)
	if !validText(title, 150) {
		return ErrInvalid
	}
	count, err := s.queries.NovelVolumeUpdate(ctx, sqlc.NovelVolumeUpdateParams{
		VolumeID: volumeID,
		AuthorID: author,
		Title:    title,
	})
	if err != nil {
		return fmt.Errorf("novel: update volume: %w", err)
	}
	if count == 0 {
		return ErrVolumeMissing
	}
	return nil
}

func (s *Service) AdminVolumes(ctx context.Context, bookID string) ([]Volume, error) {
	book, err := s.AdminShowBook(ctx, bookID)
	if err != nil {
		return nil, err
	}
	rows, err := s.queries.NovelVolumeList(ctx, sqlc.NovelVolumeListParams{
		BookID: bookID,
		Viewer: book.AuthorID,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: admin list volumes: %w", err)
	}
	out := make([]Volume, 0, len(rows))
	for _, row := range rows {
		out = append(out, Volume{
			ID:           row.ID,
			BookID:       row.BookID,
			AuthorID:     row.AuthorID,
			Title:        row.Title,
			Position:     row.Position,
			ChapterCount: row.ChapterCount,
		})
	}
	return out, nil
}

func (s *Service) AdminVolume(ctx context.Context, volumeID string) (Volume, error) {
	row, err := s.queries.NovelVolumeGet(ctx, volumeID)
	if errors.Is(err, sql.ErrNoRows) {
		return Volume{}, ErrVolumeMissing
	}
	if err != nil {
		return Volume{}, fmt.Errorf("novel: admin read volume: %w", err)
	}
	return Volume{ID: row.ID, BookID: row.BookID, AuthorID: row.AuthorID, Title: row.Title}, nil
}

func (s *Service) AdminCreateVolume(ctx context.Context, bookID, title string) (string, error) {
	title = strings.TrimSpace(title)
	if !validText(title, 150) {
		return "", ErrInvalid
	}
	book, err := s.AdminShowBook(ctx, bookID)
	if err != nil {
		return "", err
	}
	id := mid.AID(time.Now())
	count, err := s.queries.NovelVolumeCreate(ctx, sqlc.NovelVolumeCreateParams{
		ID:       id,
		AuthorID: book.AuthorID,
		BookID:   bookID,
		Title:    title,
	})
	if err != nil {
		return "", fmt.Errorf("novel: admin create volume: %w", err)
	}
	if count == 0 {
		return "", ErrBookMissing
	}
	return id, nil
}

func (s *Service) AdminUpdateVolume(ctx context.Context, volumeID, title string) error {
	title = strings.TrimSpace(title)
	if !validText(title, 150) {
		return ErrInvalid
	}
	volume, err := s.AdminVolume(ctx, volumeID)
	if err != nil {
		return err
	}
	count, err := s.queries.NovelVolumeUpdate(ctx, sqlc.NovelVolumeUpdateParams{
		VolumeID: volumeID,
		AuthorID: volume.AuthorID,
		Title:    title,
	})
	if err != nil {
		return fmt.Errorf("novel: admin update volume: %w", err)
	}
	if count == 0 {
		return ErrVolumeMissing
	}
	return nil
}

func (s *Service) AdminDeleteVolume(ctx context.Context, volumeID string) error {
	volume, err := s.AdminVolume(ctx, volumeID)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(ctx context.Context, q *sqlc.Queries) error {
		count, err := q.NovelVolumeDelete(ctx, sqlc.NovelVolumeDeleteParams{
			VolumeID: volumeID,
			AuthorID: volume.AuthorID,
		})
		if err != nil {
			return fmt.Errorf("novel: admin delete volume: %w", err)
		}
		if count == 0 {
			return ErrVolumeMissing
		}
		return reorderChaptersByVolume(ctx, q, volume.BookID, volume.AuthorID)
	})
}

func (s *Service) DeleteVolume(ctx context.Context, author, volumeID string) error {
	return s.withTx(ctx, func(ctx context.Context, q *sqlc.Queries) error {
		volume, err := q.NovelVolumeGet(ctx, volumeID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrVolumeMissing
		}
		if err != nil {
			return fmt.Errorf("novel: read volume: %w", err)
		}
		if volume.AuthorID != author {
			return ErrVolumeMissing
		}
		count, err := q.NovelVolumeDelete(ctx, sqlc.NovelVolumeDeleteParams{
			VolumeID: volumeID,
			AuthorID: author,
		})
		if err != nil {
			return fmt.Errorf("novel: delete volume: %w", err)
		}
		if count == 0 {
			return ErrVolumeMissing
		}
		return reorderChaptersByVolume(ctx, q, volume.BookID, author)
	})
}
