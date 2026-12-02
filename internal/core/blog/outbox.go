/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog

import (
	"context"
	"fmt"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// OutboxPage returns the author's listed articles in descending identifier order.
func (s *Service) OutboxPage(ctx context.Context, userID, sinceID, untilID string, limit int) ([]Post, error) {
	rows, err := s.queries.BlogPostOutboxPage(ctx, sqlc.BlogPostOutboxPageParams{
		UserID: userID, SinceID: nullableString(sinceID), UntilID: nullableString(untilID), Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("blog: read articles for the outbox: %w", err)
	}
	posts := make([]Post, 0, len(rows))
	for _, row := range rows {
		posts = append(posts, *postOf(row))
	}
	if sinceID != "" {
		for i, j := 0, len(posts)-1; i < j; i, j = i+1, j-1 {
			posts[i], posts[j] = posts[j], posts[i]
		}
	}
	return posts, nil
}

// OutboxCount counts listed articles available to the federation.
func (s *Service) OutboxCount(ctx context.Context, userID string) (int, error) {
	count, err := s.queries.BlogPostOutboxCount(ctx, userID)
	return int(count), err
}
