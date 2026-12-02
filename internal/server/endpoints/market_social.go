/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/market"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// marketLike puts the like of the caller on a resource or takes it away.
//
// The like is the mark that a resource of the market is worth a look, and the
// ranking of the market reads it beside the favorite.
func marketLike(ctx context.Context, req *api.Request) (any, error) {
	return marketMark(ctx, req, true)
}

// marketFavorite keeps a resource in the favorites of the caller or takes it
// out of them.
//
// The favorite is the mark of an account that means to come back to the
// resource, so the ranking of the market weighs it above the like.
func marketFavorite(ctx context.Context, req *api.Request) (any, error) {
	return marketMark(ctx, req, false)
}

// marketMark writes one mark of the caller on a resource of the market.
//
// A mark that the caller sends without the flag of it is put on the resource:
// the call of the endpoint is the act of marking, and the flag takes the mark
// back.
func marketMark(ctx context.Context, req *api.Request, like bool) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	itemID, err := requiredIDParam(req.Params, "itemId")
	if err != nil {
		return nil, err
	}

	on := true
	if raw, present := req.Params["on"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		on = value
	}

	service := req.Deps.MarketItems

	var count int
	if like {
		count, err = service.SetLike(ctx, itemID, me.ID, on)
	} else {
		count, err = service.SetFavorite(ctx, itemID, me.ID, on)
	}
	if err != nil {
		if errors.Is(err, market.ErrNoSuchItem) {
			return nil, newMarketError("No such item.", "NO_SUCH_MARKET_ITEM", errIDNoSuchMarketItem)
		}
		return nil, err
	}

	return map[string]any{
		"on":    on,
		"count": count,
	}, nil
}
