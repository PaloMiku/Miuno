/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package market

import (
	"context"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// ErrNoSuchItem is the refusal of a mark on a resource the market does not
// serve.
var ErrNoSuchItem = errors.New("market: no such item")

// Mark is the mark that one account leaves on one resource.
type Mark struct {
	// Liked reports whether the account likes the resource.
	Liked bool
	// Favorited reports whether the account keeps the resource in its
	// favorites.
	Favorited bool
}

// SetLike puts the like of the account on the resource or takes it away.
//
// One account likes one resource once, so a like that the account holds
// already changes nothing. The count of the likes of the resource is read out
// of the rows of the likes rather than counted up and down, so that a like
// that is put twice and taken away once leaves the count where the rows say.
func (s *Service) SetLike(ctx context.Context, itemID, userID string, on bool) (int, error) {
	if err := s.requireServed(ctx, itemID); err != nil {
		return 0, err
	}

	if on {
		if err := s.queries.MarketLikeCreate(ctx, sqlc.MarketLikeCreateParams{
			ID:     mid.AID(time.Now()),
			ItemID: itemID,
			UserID: userID,
		}); err != nil {
			return 0, err
		}
	} else {
		if err := s.queries.MarketLikeDelete(ctx, sqlc.MarketLikeDeleteParams{
			ItemID: itemID,
			UserID: userID,
		}); err != nil {
			return 0, err
		}
	}

	count, err := s.queries.MarketItemRecountLikes(ctx, itemID)
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// SetFavorite keeps the resource in the favorites of the account or takes it
// out of them.
//
// The favorite is the mark of an account that means to come back to the
// resource, so the ranking of the market weighs it above the like.
func (s *Service) SetFavorite(ctx context.Context, itemID, userID string, on bool) (int, error) {
	if err := s.requireServed(ctx, itemID); err != nil {
		return 0, err
	}

	if on {
		if err := s.queries.MarketFavoriteCreate(ctx, sqlc.MarketFavoriteCreateParams{
			ID:     mid.AID(time.Now()),
			ItemID: itemID,
			UserID: userID,
		}); err != nil {
			return 0, err
		}
	} else {
		if err := s.queries.MarketFavoriteDelete(ctx, sqlc.MarketFavoriteDeleteParams{
			ItemID: itemID,
			UserID: userID,
		}); err != nil {
			return 0, err
		}
	}

	count, err := s.queries.MarketItemRecountFavorites(ctx, itemID)
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// requireServed refuses a mark on a resource that the market does not serve.
//
// A resource that waits in the review or that the operator archived is not in
// the market, and an account that marks it would mark a card it may not read.
func (s *Service) requireServed(ctx context.Context, itemID string) error {
	served, err := s.queries.MarketItemServed(ctx, sqlc.MarketItemServedParams{
		ID:          itemID,
		ServedState: StatePublished,
	})
	if err != nil {
		return err
	}
	if !served {
		return ErrNoSuchItem
	}
	return nil
}

// MarksOf answers the marks that the account leaves on the resources.
//
// The marks of the resources the account did not mark are absent from the
// answer, and the caller reads an absent mark as no mark at all.
func (s *Service) MarksOf(ctx context.Context, viewerID string, itemIDs []string) (map[string]Mark, error) {
	marks := make(map[string]Mark, len(itemIDs))
	if viewerID == "" || len(itemIDs) == 0 {
		return marks, nil
	}

	liked, err := s.queries.MarketLikeItemIDs(ctx, sqlc.MarketLikeItemIDsParams{
		UserID:  viewerID,
		ItemIDs: itemIDs,
	})
	if err != nil {
		return nil, err
	}
	for _, itemID := range liked {
		mark := marks[itemID]
		mark.Liked = true
		marks[itemID] = mark
	}

	favorited, err := s.queries.MarketFavoriteItemIDs(ctx, sqlc.MarketFavoriteItemIDsParams{
		UserID:  viewerID,
		ItemIDs: itemIDs,
	})
	if err != nil {
		return nil, err
	}
	for _, itemID := range favorited {
		mark := marks[itemID]
		mark.Favorited = true
		marks[itemID] = mark
	}

	return marks, nil
}
