/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package novel

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

const (
	maxBatchChapters = 200
	maxOrderItems    = 1000
	maxOrderPosition = 1_000_000
)

// ChapterBatchInput describes one bulk operation on chapters owned by an author.
type ChapterBatchInput struct {
	Operation  string
	ChapterIDs []string
	VolumeID   *string
	Find       string
	Replace    string
}

// PositionItem moves one chapter or volume to a new explicit position.
type PositionItem struct {
	ID       string
	Position int32
}

func validIDList(ids []string, max int) ([]string, bool) {
	if len(ids) == 0 || len(ids) > max {
		return nil, false
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || strings.ContainsRune(id, 0) {
			return nil, false
		}
		if _, ok := seen[id]; ok {
			return nil, false
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}

func validPositions(items []PositionItem) ([]PositionItem, bool) {
	if len(items) == 0 || len(items) > maxOrderItems {
		return nil, false
	}
	seenID := make(map[string]struct{}, len(items))
	seenPosition := make(map[int32]struct{}, len(items))
	out := make([]PositionItem, 0, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if id == "" || item.Position <= 0 || item.Position > maxOrderPosition {
			return nil, false
		}
		if _, ok := seenID[id]; ok {
			return nil, false
		}
		if _, ok := seenPosition[item.Position]; ok {
			return nil, false
		}
		seenID[id] = struct{}{}
		seenPosition[item.Position] = struct{}{}
		out = append(out, PositionItem{ID: id, Position: item.Position})
	}
	return out, true
}

func (s *Service) BatchChapters(ctx context.Context, author, bookID string, input ChapterBatchInput) ([]ChapterSummary, error) {
	ids, ok := validIDList(input.ChapterIDs, maxBatchChapters)
	if !ok {
		return nil, ErrInvalid
	}
	operation := strings.TrimSpace(input.Operation)
	var volumeID *string
	findText := input.Find
	replaceText := input.Replace
	switch operation {
	case "move":
		if input.VolumeID != nil {
			trimmed := strings.TrimSpace(*input.VolumeID)
			if trimmed != "" {
				volumeID = &trimmed
			}
		}
	case "publish", "draft", "delete":
	case "rename":
		if findText == "" || utf8.RuneCountInString(findText) > 150 || strings.ContainsRune(findText, 0) ||
			utf8.RuneCountInString(replaceText) > 150 || strings.ContainsRune(replaceText, 0) {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}

	owned, err := s.queries.NovelBookOwned(ctx, sqlc.NovelBookOwnedParams{BookID: bookID, AuthorID: author})
	if err != nil {
		return nil, fmt.Errorf("novel: check book ownership: %w", err)
	}
	if !owned {
		return nil, ErrBookMissing
	}
	if volumeID != nil {
		if err := s.checkVolume(ctx, *volumeID, bookID, author); err != nil {
			return nil, err
		}
	}

	err = s.withTx(ctx, func(ctx context.Context, q *sqlc.Queries) error {
		ownedIDs, err := q.NovelBookChapterOwnedIDs(ctx, sqlc.NovelBookChapterOwnedIDsParams{
			BookID: bookID, AuthorID: author, ChapterIds: ids,
		})
		if err != nil {
			return fmt.Errorf("novel: check batch chapters: %w", err)
		}
		if len(ownedIDs) != len(ids) {
			return ErrMissing
		}

		var count int64
		switch operation {
		case "move":
			count, err = q.NovelBookChaptersBatchVolume(ctx, sqlc.NovelBookChaptersBatchVolumeParams{
				VolumeID: volumeID, BookID: bookID, AuthorID: author, ChapterIds: ids,
			})
		case "publish":
			count, err = q.NovelBookChaptersBatchDraft(ctx, sqlc.NovelBookChaptersBatchDraftParams{
				Draft: false, BookID: bookID, AuthorID: author, ChapterIds: ids,
			})
		case "draft":
			count, err = q.NovelBookChaptersBatchDraft(ctx, sqlc.NovelBookChaptersBatchDraftParams{
				Draft: true, BookID: bookID, AuthorID: author, ChapterIds: ids,
			})
		case "delete":
			count, err = q.NovelBookChaptersBatchDelete(ctx, sqlc.NovelBookChaptersBatchDeleteParams{
				BookID: bookID, AuthorID: author, ChapterIds: ids,
			})
		case "rename":
			count, err = q.NovelBookChaptersBatchRename(ctx, sqlc.NovelBookChaptersBatchRenameParams{
				FindText: findText, ReplaceText: replaceText,
				BookID: bookID, AuthorID: author, ChapterIds: ids,
			})
		}
		if err != nil {
			return fmt.Errorf("novel: batch chapters: %w", err)
		}
		if count != int64(len(ids)) {
			return ErrInvalid
		}
		if operation == "move" {
			if err := reorderChaptersByVolume(ctx, q, bookID, author); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if operation == "delete" {
		return []ChapterSummary{}, nil
	}

	rows, err := s.queries.NovelBookChaptersByIDs(ctx, sqlc.NovelBookChaptersByIDsParams{
		BookID: bookID, AuthorID: author, ChapterIds: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: read batch chapters: %w", err)
	}
	out := make([]ChapterSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, chapterSummaryFromBatchRow(row))
	}
	return out, nil
}

func chapterSummaryFromBatchRow(row sqlc.NovelBookChaptersByIDsRow) ChapterSummary {
	return ChapterSummary{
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
	}
}

func (s *Service) ReorderBookChapters(ctx context.Context, author, bookID string, input []PositionItem) error {
	items, ok := validPositions(input)
	if !ok {
		return ErrInvalid
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}

	err := s.withTx(ctx, func(ctx context.Context, q *sqlc.Queries) error {
		owned, err := q.NovelBookOwned(ctx, sqlc.NovelBookOwnedParams{BookID: bookID, AuthorID: author})
		if err != nil {
			return fmt.Errorf("novel: check book ownership: %w", err)
		}
		if !owned {
			return ErrBookMissing
		}
		ownedIDs, err := q.NovelBookChapterOwnedIDs(ctx, sqlc.NovelBookChapterOwnedIDsParams{
			BookID: bookID, AuthorID: author, ChapterIds: ids,
		})
		if err != nil {
			return fmt.Errorf("novel: check chapter order: %w", err)
		}
		if len(ownedIDs) != len(ids) {
			return ErrMissing
		}
		for _, item := range items {
			count, err := q.NovelBookChapterSetPosition(ctx, sqlc.NovelBookChapterSetPositionParams{
				Position: item.Position, ChapterID: item.ID, BookID: bookID, AuthorID: author,
			})
			if err != nil {
				return fmt.Errorf("novel: set chapter position: %w", err)
			}
			if count == 0 {
				return ErrMissing
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) ReorderVolumes(ctx context.Context, author, bookID string, input []PositionItem) error {
	items, ok := validPositions(input)
	if !ok {
		return ErrInvalid
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}

	return s.withTx(ctx, func(ctx context.Context, q *sqlc.Queries) error {
		owned, err := q.NovelBookOwned(ctx, sqlc.NovelBookOwnedParams{BookID: bookID, AuthorID: author})
		if err != nil {
			return fmt.Errorf("novel: check book ownership: %w", err)
		}
		if !owned {
			return ErrBookMissing
		}
		ownedIDs, err := q.NovelVolumeOwnedIDs(ctx, sqlc.NovelVolumeOwnedIDsParams{
			BookID: bookID, AuthorID: author, VolumeIds: ids,
		})
		if err != nil {
			return fmt.Errorf("novel: check volume order: %w", err)
		}
		if len(ownedIDs) != len(ids) {
			return ErrVolumeMissing
		}
		for _, item := range items {
			count, err := q.NovelVolumeSetPosition(ctx, sqlc.NovelVolumeSetPositionParams{
				Position: item.Position, VolumeID: item.ID, BookID: bookID, AuthorID: author,
			})
			if err != nil {
				return fmt.Errorf("novel: set volume position: %w", err)
			}
			if count == 0 {
				return ErrVolumeMissing
			}
		}
		return reorderChaptersByVolume(ctx, q, bookID, author)
	})
}

func reorderChaptersByVolume(ctx context.Context, q *sqlc.Queries, bookID, author string) error {
	placements, err := q.NovelBookChapterPlacements(ctx, sqlc.NovelBookChapterPlacementsParams{
		BookID: bookID, AuthorID: author,
	})
	if err != nil {
		return fmt.Errorf("novel: read placement order: %w", err)
	}
	volumes, err := q.NovelVolumeList(ctx, sqlc.NovelVolumeListParams{BookID: bookID, Viewer: author})
	if err != nil {
		return fmt.Errorf("novel: read volume order: %w", err)
	}
	volumeRank := make(map[string]int, len(volumes))
	for i, volume := range volumes {
		volumeRank[volume.ID] = i
	}
	ungroupedRank := len(volumes)
	rank := func(volumeID *string) int {
		if volumeID == nil {
			return ungroupedRank
		}
		if value, ok := volumeRank[*volumeID]; ok {
			return value
		}
		return ungroupedRank
	}
	sort.SliceStable(placements, func(i, j int) bool {
		return rank(placements[i].VolumeID) < rank(placements[j].VolumeID)
	})
	for i, placement := range placements {
		count, err := q.NovelBookChapterSetPosition(ctx, sqlc.NovelBookChapterSetPositionParams{
			Position: int32(i + 1), ChapterID: placement.ID, BookID: bookID, AuthorID: author,
		})
		if err != nil {
			return fmt.Errorf("novel: reorder volume chapters: %w", err)
		}
		if count == 0 {
			return ErrMissing
		}
	}
	return nil
}
