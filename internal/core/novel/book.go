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
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

type BookSummary struct {
	ID                   string
	AuthorID             string
	Username             string
	Title                string
	Description          string
	CoverURL             *string
	Draft                bool
	ChapterCount         int32
	HasDrafts            bool
	LatestChapterID      string
	LatestChapterTitle   string
	LatestChapterExcerpt string
}

type BookDetail struct {
	BookSummary
	InBookshelf bool
}

type ChapterSummary struct {
	ID        string
	Title     string
	Series    string
	AuthorID  string
	Draft     bool
	VolumeID  *string
	Username  string
	Excerpt   string
	Length    int32
	Position  int32
	UpdatedAt time.Time
}

type ChapterLink struct {
	ID    string
	Title string
	Draft bool
}

type ChapterProgress struct {
	Position int32
}

type AfterwordReactionCount struct {
	Reaction string
	Count    int32
}

type AfterwordReactionState struct {
	Reactions  []AfterwordReactionCount
	MyReaction string
}

type ChapterContext struct {
	ID                 string
	AuthorID           string
	BookID             string
	VolumeID           *string
	Title              string
	Series             string
	Body               string
	Afterword          string
	Draft              bool
	Username           string
	BookTitle          string
	BookDescription    string
	Previous           *ChapterLink
	Next               *ChapterLink
	Progress           *ChapterProgress
	AfterwordReactions []AfterwordReactionCount
	AfterwordReaction  string
}

type ShelfProgress struct {
	ChapterID    string
	ChapterTitle string
	Position     int32
}

type ShelfItem struct {
	ID       string
	Book     BookSummary
	Progress *ShelfProgress
}

type BookManuscript struct {
	Title        string
	Description  string
	CoverFileID  *string
	CoverFileSet bool
	Draft        bool
	DraftSet     bool
}

func (s *Service) ListBooks(ctx context.Context, author, before string) ([]BookSummary, error) {
	rows, err := s.queries.NovelBookListPublic(ctx, sqlc.NovelBookListPublicParams{
		AuthorID: author,
		BeforeID: before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list books: %w", err)
	}
	coverIDs := make([]*string, 0, len(rows))
	for _, row := range rows {
		coverIDs = append(coverIDs, row.CoverFileID)
	}
	coverFiles, err := s.coverFiles(ctx, coverIDs)
	if err != nil {
		return nil, err
	}
	out := make([]BookSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, BookSummary{
			ID:                   row.ID,
			AuthorID:             row.AuthorID,
			Username:             row.Username,
			Title:                row.Title,
			Description:          row.Description,
			CoverURL:             coverURL(coverFiles, row.CoverFileID, row.AuthorID),
			Draft:                row.Draft,
			ChapterCount:         row.ChapterCount,
			HasDrafts:            false,
			LatestChapterID:      row.LatestChapterID,
			LatestChapterTitle:   row.LatestChapterTitle,
			LatestChapterExcerpt: row.LatestChapterExcerpt,
		})
	}
	return out, nil
}

func (s *Service) ListMyBooks(ctx context.Context, owner, before string) ([]BookSummary, error) {
	rows, err := s.queries.NovelBookListMine(ctx, sqlc.NovelBookListMineParams{
		Owner:    owner,
		BeforeID: before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list my books: %w", err)
	}
	coverIDs := make([]*string, 0, len(rows))
	for _, row := range rows {
		coverIDs = append(coverIDs, row.CoverFileID)
	}
	coverFiles, err := s.coverFiles(ctx, coverIDs)
	if err != nil {
		return nil, err
	}
	out := make([]BookSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, BookSummary{
			ID:                   row.ID,
			AuthorID:             row.AuthorID,
			Username:             row.Username,
			Title:                row.Title,
			Description:          row.Description,
			CoverURL:             coverURL(coverFiles, row.CoverFileID, row.AuthorID),
			Draft:                row.Draft,
			ChapterCount:         row.ChapterCount,
			HasDrafts:            row.HasDrafts,
			LatestChapterID:      row.LatestChapterID,
			LatestChapterTitle:   row.LatestChapterTitle,
			LatestChapterExcerpt: row.LatestChapterExcerpt,
		})
	}
	return out, nil
}

func (s *Service) ShowBook(ctx context.Context, bookID, viewer string) (BookDetail, error) {
	row, err := s.queries.NovelBookShow(ctx, sqlc.NovelBookShowParams{
		BookID: bookID,
		Viewer: viewer,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return BookDetail{}, ErrBookMissing
	}
	if err != nil {
		return BookDetail{}, fmt.Errorf("novel: show book: %w", err)
	}
	coverFiles, err := s.coverFiles(ctx, []*string{row.CoverFileID})
	if err != nil {
		return BookDetail{}, err
	}
	return BookDetail{
		BookSummary: BookSummary{
			ID:                   row.ID,
			AuthorID:             row.AuthorID,
			Username:             row.Username,
			Title:                row.Title,
			Description:          row.Description,
			CoverURL:             coverURL(coverFiles, row.CoverFileID, row.AuthorID),
			Draft:                row.Draft,
			ChapterCount:         row.ChapterCount,
			HasDrafts:            row.HasDrafts,
			LatestChapterID:      row.LatestChapterID,
			LatestChapterTitle:   row.LatestChapterTitle,
			LatestChapterExcerpt: row.LatestChapterExcerpt,
		},
		InBookshelf: row.InBookshelf,
	}, nil
}

func (s *Service) CreateBook(ctx context.Context, author string, m BookManuscript) (string, error) {
	m, err := validateBookManuscript(m)
	if err != nil {
		return "", err
	}
	var coverFileID *string
	if m.CoverFileSet && m.CoverFileID != nil {
		if err := s.validateBookCover(ctx, author, *m.CoverFileID); err != nil {
			return "", err
		}
		coverFileID = m.CoverFileID
	}
	id := mid.AID(time.Now())
	if err := s.queries.NovelBookCreate(ctx, sqlc.NovelBookCreateParams{
		ID:          id,
		AuthorID:    author,
		Title:       m.Title,
		Description: m.Description,
		CoverFileID: coverFileID,
		Draft:       m.Draft && m.DraftSet,
	}); err != nil {
		return "", fmt.Errorf("novel: create book: %w", err)
	}
	return id, nil
}

func (s *Service) UpdateBook(ctx context.Context, author, bookID string, m BookManuscript) (string, error) {
	m, err := validateBookManuscript(m)
	if err != nil {
		return "", err
	}
	var coverFileID *string
	if m.CoverFileSet && m.CoverFileID != nil {
		if err := s.validateBookCover(ctx, author, *m.CoverFileID); err != nil {
			return "", err
		}
		coverFileID = m.CoverFileID
	}
	count, err := s.queries.NovelBookUpdate(ctx, sqlc.NovelBookUpdateParams{
		ID:             bookID,
		AuthorID:       author,
		Title:          m.Title,
		Description:    m.Description,
		CoverFileGiven: m.CoverFileSet,
		CoverFileID:    coverFileID,
		DraftGiven:     m.DraftSet,
		Draft:          m.Draft,
	})
	if err != nil {
		return "", fmt.Errorf("novel: update book: %w", err)
	}
	if count == 0 {
		return "", ErrBookMissing
	}
	return bookID, nil
}

func (s *Service) DeleteBook(ctx context.Context, author, bookID string) error {
	count, err := s.queries.NovelBookDelete(ctx, sqlc.NovelBookDeleteParams{
		BookID:   bookID,
		AuthorID: author,
	})
	if err != nil {
		return fmt.Errorf("novel: delete book: %w", err)
	}
	if count == 0 {
		return ErrBookMissing
	}
	return nil
}

func validateBookManuscript(m BookManuscript) (BookManuscript, error) {
	m.Title = strings.TrimSpace(m.Title)
	m.Description = strings.TrimSpace(m.Description)
	if !validText(m.Title, 150) || utf8.RuneCountInString(m.Description) > 2000 ||
		strings.ContainsRune(m.Description, 0) {
		return m, ErrInvalid
	}
	return m, nil
}

func (s *Service) validateBookCover(ctx context.Context, author, fileID string) error {
	if fileID == "" {
		return ErrInvalid
	}
	file, err := s.queries.DriveFileOfID(ctx, fileID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalid
	}
	if err != nil {
		return fmt.Errorf("novel: read book cover: %w", err)
	}
	if file.UserID == nil || *file.UserID != author ||
		!strings.HasPrefix(file.Type, "image/") || file.IsSensitive {
		return ErrInvalid
	}
	return nil
}

type coverFile struct {
	url     string
	ownerID *string
}

func (s *Service) coverFiles(ctx context.Context, ids []*string) (map[string]coverFile, error) {
	uniqueIDs := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == nil || *id == "" {
			continue
		}
		if _, exists := seen[*id]; exists {
			continue
		}
		seen[*id] = struct{}{}
		uniqueIDs = append(uniqueIDs, *id)
	}
	filesByID := make(map[string]coverFile, len(uniqueIDs))
	if len(uniqueIDs) == 0 {
		return filesByID, nil
	}
	files, err := s.queries.DriveFilesOfIDs(ctx, uniqueIDs)
	if err != nil {
		return nil, fmt.Errorf("novel: read book covers: %w", err)
	}
	for i := range files {
		file := &files[i]
		if file.IsSensitive || !strings.HasPrefix(file.Type, "image/") {
			continue
		}
		url := drive.PublicURL(file)
		if file.ThumbnailURL != nil && *file.ThumbnailURL != "" {
			url = *file.ThumbnailURL
		}
		filesByID[file.ID] = coverFile{url: url, ownerID: file.UserID}
	}
	return filesByID, nil
}

func coverURL(files map[string]coverFile, fileID *string, authorID string) *string {
	if fileID == nil {
		return nil
	}
	file, ok := files[*fileID]
	if !ok || file.ownerID == nil || *file.ownerID != authorID {
		return nil
	}
	url := file.url
	return &url
}

func (s *Service) ListBookChapters(ctx context.Context, bookID, viewer, before string) ([]ChapterSummary, error) {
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
	rows, err := s.queries.NovelBookChapters(ctx, sqlc.NovelBookChaptersParams{
		BookID:   bookID,
		Viewer:   viewer,
		BeforeID: before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list book chapters: %w", err)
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

func (s *Service) CreateBookChapter(ctx context.Context, author, bookID, volumeID, title, body, afterword string, draft bool) (string, error) {
	m, err := validateManuscript(Manuscript{Title: title, Body: body, Afterword: afterword, Draft: draft})
	if err != nil {
		return "", err
	}
	var volume *string
	if volumeID != "" {
		if err := s.checkVolume(ctx, volumeID, bookID, author); err != nil {
			return "", err
		}
		volume = &volumeID
	}
	id := mid.AID(time.Now())
	count, err := s.queries.NovelBookChapterCreate(ctx, sqlc.NovelBookChapterCreateParams{
		ID:        id,
		AuthorID:  author,
		BookID:    bookID,
		VolumeID:  volume,
		Title:     m.Title,
		Body:      m.Body,
		Afterword: m.Afterword,
		Draft:     m.Draft,
	})
	if err != nil {
		return "", fmt.Errorf("novel: create book chapter: %w", err)
	}
	if count == 0 {
		return "", ErrBookMissing
	}
	return id, nil
}

func (s *Service) ChapterContext(ctx context.Context, chapterID, viewer string) (ChapterContext, error) {
	row, err := s.queries.NovelChapterContext(ctx, sqlc.NovelChapterContextParams{
		ChapterID: chapterID,
		Viewer:    viewer,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return ChapterContext{}, ErrMissing
	}
	if err != nil {
		return ChapterContext{}, fmt.Errorf("novel: read chapter context: %w", err)
	}

	out := ChapterContext{
		ID:              row.ID,
		AuthorID:        row.AuthorID,
		BookID:          row.BookID,
		VolumeID:        row.VolumeID,
		Title:           row.Title,
		Series:          row.Series,
		Body:            row.Body,
		Afterword:       row.Afterword,
		Draft:           row.Draft,
		Username:        row.Username,
		BookTitle:       row.BookTitle,
		BookDescription: row.BookDescription,
	}

	previous, err := s.queries.NovelChapterPrevious(ctx, sqlc.NovelChapterPreviousParams{
		BookID:    row.BookID,
		Viewer:    viewer,
		ChapterID: row.ID,
	})
	if err == nil {
		out.Previous = &ChapterLink{ID: previous.ID, Title: previous.Title, Draft: previous.Draft}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ChapterContext{}, fmt.Errorf("novel: find previous chapter: %w", err)
	}

	next, err := s.queries.NovelChapterNext(ctx, sqlc.NovelChapterNextParams{
		BookID:    row.BookID,
		Viewer:    viewer,
		ChapterID: row.ID,
	})
	if err == nil {
		out.Next = &ChapterLink{ID: next.ID, Title: next.Title, Draft: next.Draft}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ChapterContext{}, fmt.Errorf("novel: find next chapter: %w", err)
	}

	if viewer != "" {
		position, err := s.queries.NovelReadingProgressGet(ctx, sqlc.NovelReadingProgressGetParams{
			UserID:    viewer,
			ChapterID: row.ID,
		})
		if err == nil {
			out.Progress = &ChapterProgress{Position: position}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return ChapterContext{}, fmt.Errorf("novel: read chapter progress: %w", err)
		}
	}

	state, err := s.afterwordReactionState(ctx, row.ID, viewer)
	if err != nil {
		return ChapterContext{}, err
	}
	out.AfterwordReactions = state.Reactions
	out.AfterwordReaction = state.MyReaction

	return out, nil
}

func (s *Service) SetAfterwordReaction(ctx context.Context, userID, chapterID, reaction string) (AfterwordReactionState, error) {
	reaction = strings.TrimSpace(reaction)
	if strings.ContainsRune(reaction, 0) || utf8.RuneCountInString(reaction) > 128 {
		return AfterwordReactionState{}, ErrInvalid
	}
	row, err := s.queries.NovelChapterContext(ctx, sqlc.NovelChapterContextParams{
		ChapterID: chapterID,
		Viewer:    userID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return AfterwordReactionState{}, ErrMissing
	}
	if err != nil {
		return AfterwordReactionState{}, fmt.Errorf("novel: check chapter for afterword reaction: %w", err)
	}
	if strings.TrimSpace(row.Afterword) == "" {
		return AfterwordReactionState{}, ErrInvalid
	}
	if reaction == "" {
		if err := s.queries.NovelAfterwordReactionDelete(ctx, sqlc.NovelAfterwordReactionDeleteParams{
			ChapterID: chapterID,
			UserID:    userID,
		}); err != nil {
			return AfterwordReactionState{}, fmt.Errorf("novel: delete afterword reaction: %w", err)
		}
	} else {
		if err := s.queries.NovelAfterwordReactionSet(ctx, sqlc.NovelAfterwordReactionSetParams{
			ChapterID: chapterID,
			UserID:    userID,
			Reaction:  reaction,
		}); err != nil {
			return AfterwordReactionState{}, fmt.Errorf("novel: set afterword reaction: %w", err)
		}
	}
	return s.afterwordReactionState(ctx, chapterID, userID)
}

func (s *Service) afterwordReactionState(ctx context.Context, chapterID, userID string) (AfterwordReactionState, error) {
	rows, err := s.queries.NovelAfterwordReactionList(ctx, chapterID)
	if err != nil {
		return AfterwordReactionState{}, fmt.Errorf("novel: list afterword reactions: %w", err)
	}
	state := AfterwordReactionState{Reactions: make([]AfterwordReactionCount, 0, len(rows))}
	for _, row := range rows {
		state.Reactions = append(state.Reactions, AfterwordReactionCount{Reaction: row.Reaction, Count: row.Count})
	}
	if userID != "" {
		mine, err := s.queries.NovelAfterwordReactionMine(ctx, sqlc.NovelAfterwordReactionMineParams{
			ChapterID: chapterID,
			UserID:    userID,
		})
		if err == nil {
			state.MyReaction = mine
		} else if !errors.Is(err, sql.ErrNoRows) {
			return AfterwordReactionState{}, fmt.Errorf("novel: read afterword reaction: %w", err)
		}
	}
	return state, nil
}

func (s *Service) Shelf(ctx context.Context, owner, before string) ([]ShelfItem, error) {
	rows, err := s.queries.NovelBookshelfList(ctx, sqlc.NovelBookshelfListParams{
		Owner:    owner,
		BeforeID: before,
	})
	if err != nil {
		return nil, fmt.Errorf("novel: list bookshelf: %w", err)
	}
	coverIDs := make([]*string, 0, len(rows))
	for _, row := range rows {
		coverIDs = append(coverIDs, row.CoverFileID)
	}
	coverFiles, err := s.coverFiles(ctx, coverIDs)
	if err != nil {
		return nil, err
	}
	out := make([]ShelfItem, 0, len(rows))
	for _, row := range rows {
		item := ShelfItem{
			ID: row.ShelfID,
			Book: BookSummary{
				ID:                   row.BookID,
				AuthorID:             row.AuthorID,
				Username:             row.Username,
				Title:                row.Title,
				Description:          row.Description,
				CoverURL:             coverURL(coverFiles, row.CoverFileID, row.AuthorID),
				Draft:                row.Draft,
				ChapterCount:         row.ChapterCount,
				HasDrafts:            row.HasDrafts,
				LatestChapterID:      row.LatestChapterID,
				LatestChapterTitle:   row.LatestChapterTitle,
				LatestChapterExcerpt: row.LatestChapterExcerpt,
			},
		}
		if row.ProgressChapterID != "" {
			item.Progress = &ShelfProgress{
				ChapterID:    row.ProgressChapterID,
				ChapterTitle: row.ProgressChapterTitle,
				Position:     row.ProgressPosition,
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) AddToShelf(ctx context.Context, userID, bookID string) error {
	visible, err := s.queries.NovelBookVisible(ctx, sqlc.NovelBookVisibleParams{
		BookID: bookID,
		Viewer: userID,
	})
	if err != nil {
		return fmt.Errorf("novel: check bookshelf book: %w", err)
	}
	if !visible {
		return ErrBookMissing
	}
	if err := s.queries.NovelBookshelfAdd(ctx, sqlc.NovelBookshelfAddParams{
		ID:     mid.AID(time.Now()),
		UserID: userID,
		BookID: bookID,
	}); err != nil {
		return fmt.Errorf("novel: add to bookshelf: %w", err)
	}
	return nil
}

func (s *Service) RemoveFromShelf(ctx context.Context, userID, bookID string) error {
	if err := s.queries.NovelBookshelfRemove(ctx, sqlc.NovelBookshelfRemoveParams{
		UserID: userID,
		BookID: bookID,
	}); err != nil {
		return fmt.Errorf("novel: remove from bookshelf: %w", err)
	}
	return nil
}

func (s *Service) SaveReadingProgress(ctx context.Context, userID, chapterID string, position int32) error {
	if position < 0 || position > 10000 {
		return ErrInvalid
	}
	row, err := s.queries.NovelChapterContext(ctx, sqlc.NovelChapterContextParams{
		ChapterID: chapterID,
		Viewer:    userID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMissing
	}
	if err != nil {
		return fmt.Errorf("novel: check chapter for progress: %w", err)
	}
	if err := s.queries.NovelReadingProgressSave(ctx, sqlc.NovelReadingProgressSaveParams{
		UserID:    userID,
		ChapterID: row.ID,
		BookID:    row.BookID,
		Position:  position,
	}); err != nil {
		return fmt.Errorf("novel: save reading progress: %w", err)
	}
	return nil
}
