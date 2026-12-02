/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// RemoteArticle contains a verified author's publicly readable article.
type RemoteArticle struct {
	URI, URL, UserID, Title, Summary, Content, CoverURL, Visibility string
	Tags                                                            []string
	PublishedAt, UpdatedAt                                          time.Time
}

// SaveRemote keeps a sanitized copy without replacing a newer change or a tombstone.
func (s *Service) SaveRemote(ctx context.Context, article RemoteArticle) error {
	title, err := cleanTitle(article.Title)
	if err != nil {
		return err
	}
	summary, err := cleanSummary(article.Summary)
	if err != nil {
		return err
	}
	content, err := cleanContent(article.Content)
	if err != nil {
		return err
	}
	cover, err := cleanCoverURL(article.CoverURL)
	if err != nil {
		return err
	}
	tags, err := cleanTags(article.Tags)
	if err != nil {
		return err
	}
	if !IsVisibility(article.Visibility) || article.URI == "" || article.UserID == "" || article.PublishedAt.IsZero() || article.UpdatedAt.IsZero() {
		return ErrInvalidInput
	}
	if summary == "" {
		summary = summaryOf(content)
	}
	id := mid.AID(time.Now())
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.BlogRemoteLock(ctx, sqlc.BlogRemoteLockParams{URI: article.URI, UserID: article.UserID}); err != nil {
			return err
		}
		deleted, err := q.BlogRemoteTombstoneExists(ctx, sqlc.BlogRemoteTombstoneExistsParams{URI: article.URI, UserID: article.UserID})
		if err != nil || deleted {
			return err
		}
		return q.BlogPostUpsertRemote(ctx, sqlc.BlogPostUpsertRemoteParams{
			ID: id, UserID: article.UserID, Slug: slugOf(title, id), Title: title, Summary: summary,
			Content: content, CoverURL: cover, Visibility: article.Visibility, Tags: tags,
			ReadingMinutes: int32(readingMinutesOf(content)), PublishedAt: sqlc.At(article.PublishedAt),
			UpdatedAt: sqlc.At(article.UpdatedAt), RemoteURI: &article.URI, RemoteURL: nullableString(article.URL),
		})
	})
	if err != nil {
		return fmt.Errorf("blog: save remote article: %w", err)
	}
	return nil
}

// HideRemote removes an article from public view after its audience narrows.
func (s *Service) HideRemote(ctx context.Context, uri, userID string, updatedAt time.Time) error {
	if err := s.queries.BlogPostHideRemote(ctx, sqlc.BlogPostHideRemoteParams{
		RemoteURI: &uri, UserID: userID, UpdatedAt: sqlc.At(updatedAt),
	}); err != nil {
		return fmt.Errorf("blog: hide remote article: %w", err)
	}
	return nil
}

// DeleteRemote leaves a tombstone so an old activity cannot restore the article.
func (s *Service) DeleteRemote(ctx context.Context, uri, userID string) error {
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.BlogRemoteLock(ctx, sqlc.BlogRemoteLockParams{URI: uri, UserID: userID}); err != nil {
			return err
		}
		if err := q.BlogRemoteTombstoneCreate(ctx, sqlc.BlogRemoteTombstoneCreateParams{URI: uri, UserID: userID}); err != nil {
			return err
		}
		return q.BlogPostDeleteRemote(ctx, sqlc.BlogPostDeleteRemoteParams{RemoteURI: &uri, UserID: userID})
	})
	if err != nil {
		return fmt.Errorf("blog: delete remote article: %w", err)
	}
	return nil
}

// RemoteDeleted reports a deletion received from the article's author.
func (s *Service) RemoteDeleted(ctx context.Context, uri, userID string) (bool, error) {
	return s.queries.BlogRemoteTombstoneExists(ctx, sqlc.BlogRemoteTombstoneExistsParams{URI: uri, UserID: userID})
}

// KnowsRemote reports whether the author has an article at the given address.
func (s *Service) KnowsRemote(ctx context.Context, uri, userID string) (bool, error) {
	return s.queries.BlogRemoteIsArticle(ctx, sqlc.BlogRemoteIsArticleParams{URI: &uri, UserID: userID})
}
