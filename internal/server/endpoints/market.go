/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"regexp"

	"github.com/PaloMiku/miuno/internal/core/market"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The shape of the slug of a resource of the market.
//
// The slug is the name an installer asks for, so it is a name of the web: a
// word of the smaller letters and the digits with the dashes between them.
var marketSlugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,126}[a-z0-9])?$`)

// The largest text a resource of the market carries.
//
// A plugin of the client is a script of AiScript and a theme is a
// declaration of JSON; both of them fit in a few tens of the kilobytes, and
// the limit is a fence against the drive of the instance filling with
// resources nobody reads.
const marketBodyLimit = 256 * 1024

// The largest sheet of the styles a theme of the market carries.
//
// The sheet of a theme of the client restyles the parts of the client that the
// colours of the theme cannot name, and it is written by hand: a sheet of a
// few hundred lines covers the frames and the corners of a client, and the
// limit keeps a resource from turning into a package of its own.
const marketCSSLimit = 128 * 1024

// marketPublish publishes a resource into the market.
//
// The policy of the publishing is the one of the roles of the instance, and
// the policy of the trust decides whether the resource waits in the review
// or lands in the market at once: a developer the operator trusts publishes
// past the review, and one the operator does not trust yet leaves the
// resource for the operator to look at.
func marketPublish(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	policies, err := users.PoliciesOf(ctx, &me.ID)
	if err != nil {
		return nil, err
	}
	if allowed, _ := policies["canPublishToMarket"].(bool); !allowed {
		return nil, newMarketError("You are not allowed to publish to the market.", "MARKET_PUBLISH_FORBIDDEN", errIDMarketPublishForbidden)
	}

	kind, err := marketKindParam(req)
	if err != nil {
		return nil, err
	}

	slug, err := marketSlugParam(req)
	if err != nil {
		return nil, err
	}

	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	if name == "" || len(name) > 256 {
		return nil, apierr.NewInvalidParam()
	}

	description, err := optionalStringParam(req.Params, "description")
	if err != nil {
		return nil, err
	}

	body, err := requiredStringParam(req.Params, "body")
	if err != nil {
		return nil, err
	}
	if body == "" || len(body) > marketBodyLimit {
		return nil, apierr.NewInvalidParam()
	}

	// The sheet of the styles of a theme is published beside the colours of
	// it. A plugin has no sheet, and a sheet that the caller sends with a
	// plugin is refused rather than dropped, because a publisher that sends
	// one expects the installer to apply it.
	css, err := optionalStringParam(req.Params, "css")
	if err != nil {
		return nil, err
	}
	if css != nil {
		if kind != market.KindTheme {
			return nil, apierr.NewInvalidParam()
		}
		if len(*css) > marketCSSLimit {
			return nil, apierr.NewInvalidParam()
		}
	}

	service := req.Deps.MarketItems

	// The address of the source of the resource, the picture that stands for
	// it and the pictures beside it. None of them is required: a theme that
	// was written in the editor has no repository, and a market of resources
	// without pictures is still a market.
	sourceURL, err := marketURLParam(req.Params, "sourceUrl")
	if err != nil {
		return nil, err
	}

	coverURL, err := marketURLParam(req.Params, "coverUrl")
	if err != nil {
		return nil, err
	}

	images, err := marketImagesParam(req.Params)
	if err != nil {
		return nil, err
	}

	// The colours of a theme are published beside the declaration of it, the
	// way the sheet of the styles is, and a plugin carries neither.
	preview, err := marketPreviewParam(req.Params)
	if err != nil {
		return nil, err
	}
	if len(preview) > 0 && kind != market.KindTheme {
		return nil, apierr.NewInvalidParam()
	}

	item, err := service.Publish(ctx, me.ID, market.PublishOptions{
		Kind:        kind,
		Slug:        slug,
		Name:        name,
		Description: derefString(description),
		Body:        body,
		CSS:         derefString(css),
		SourceURL:   sourceURL,
		CoverURL:    coverURL,
		Images:      images,
		Preview:     preview,
		Trusted:     trustedPublisher(policies),
	})
	if err != nil {
		if isDuplicate(err) {
			return nil, newMarketError("The slug is taken already.", "MARKET_SLUG_TAKEN", errIDMarketSlugTaken)
		}
		return nil, err
	}

	return packMarketItem(ctx, req, item)
}

// marketList answers the resources of the market.
//
// The market is open to the visitor of the instance the way the list of the
// emojis is: a market that hides itself is a market that serves nobody.
func marketList(ctx context.Context, req *api.Request) (any, error) {
	opts := market.ListOptions{}

	if raw, present := req.Params["kind"]; present {
		kind, ok := raw.(string)
		if !ok || (kind != "" && !market.IsKind(kind)) {
			return nil, apierr.NewInvalidParam()
		}
		opts.Kind = kind
	}
	if raw, present := req.Params["query"]; present {
		query, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.Query = query
	}
	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Limit = int(limit)
	}
	if raw, present := req.Params["offset"]; present {
		offset, ok := raw.(float64)
		if !ok || offset < 0 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Offset = int(offset)
	}
	if raw, present := req.Params["sort"]; present {
		sort, ok := raw.(string)
		if !ok || (sort != "" && !market.IsSort(sort)) {
			return nil, apierr.NewInvalidParam()
		}
		opts.Sort = sort
	}
	if raw, present := req.Params["favorited"]; present {
		favorited, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.Favorited = favorited
	}

	// The list of one's own belongs to the account that asks for it: the
	// publisher of a resource watches the state of the resource the way the
	// operator of the market watches it, so the list of one's own answers
	// the resources of the caller in every state they are in.
	if raw, present := req.Params["mine"]; present {
		mine, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if mine {
			me, err := requireUser(ctx, req)
			if err != nil {
				return nil, err
			}
			opts.Mine = me.ID
		}
	}

	// A name of a state is a window that the moderation of the instance
	// alone looks through: the queue of the review is the queue the operator
	// works on, and a visitor of the market has no business in it.
	if raw, present := req.Params["state"]; present {
		state, ok := raw.(string)
		if !ok || (state != "" && !market.IsState(state)) {
			return nil, apierr.NewInvalidParam()
		}
		if state != "" {
			if _, err := requireModerator(ctx, req); err != nil {
				return nil, err
			}
			opts.State = state
		}
	}

	// The marks of the resources belong to an account, so the list reads them
	// out of the account of the caller when the caller is known. A visitor
	// reads the same list without the marks of it.
	viewer, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if viewer != nil {
		opts.ViewerID = viewer.ID
	}

	service := req.Deps.MarketItems

	items, total, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	marks, err := service.MarksOf(ctx, opts.ViewerID, ids)
	if err != nil {
		return nil, err
	}

	packed := make([]any, 0, len(items))
	for _, item := range items {
		p, err := packMarketItem(ctx, req, item)
		if err != nil {
			return nil, err
		}
		mark := marks[item.ID]
		p["liked"] = mark.Liked
		p["favorited"] = mark.Favorited
		packed = append(packed, p)
	}

	return map[string]any{
		"items": packed,
		"total": total,
	}, nil
}

// marketDownload answers the text of the resource and counts the download.
//
// The answer carries the checksum of the text, and the installer of the
// client checks the text against it before it runs the text.
//
// A theme answers with the sheet of the styles of it as well, because the
// colours of a theme and the sheet of it are two parts of one resource, and
// the installer of the client applies the colours, the sheet or both of them
// as the account asks.
//
// The market serves a resource that is published alone, and the answer to a
// resource that waits in the review or sleeps in the archive is the one it
// gives to a resource that is not there at all — the moderation of the
// instance alone reads those, and the reading of it counts no download.
func marketDownload(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredIDParam(req.Params, "itemId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.MarketItems

	var body, css, sum string
	item, err := service.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if item == nil || item.State != market.StatePublished {
		if _, err := requireModerator(ctx, req); err != nil {
			return nil, newMarketError("No such item.", "NO_SUCH_MARKET_ITEM", errIDNoSuchMarketItem)
		}
		if item == nil {
			return nil, newMarketError("No such item.", "NO_SUCH_MARKET_ITEM", errIDNoSuchMarketItem)
		}
		body, css, sum, err = service.BodyUnchecked(ctx, id)
	} else {
		body, css, sum, err = service.BodyOf(ctx, id)
	}
	if err != nil {
		if errors.Is(err, market.ErrNoSuchItem) {
			return nil, newMarketError("No such item.", "NO_SUCH_MARKET_ITEM", errIDNoSuchMarketItem)
		}
		return nil, err
	}

	return map[string]any{
		"body":   body,
		"css":    css,
		"sha256": sum,
	}, nil
}

// marketRemove throws a resource of the caller away.
//
// The publisher removes the resources of its own and no others; the operator
// removes any of them, through the moderation endpoints of the market.
func marketRemove(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	itemID, err := requiredIDParam(req.Params, "itemId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.MarketItems

	item, err := service.FindByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, newMarketError("No such item.", "NO_SUCH_MARKET_ITEM", errIDNoSuchMarketItem)
	}
	if item.UserID != me.ID {
		return nil, newMarketError("You are not the publisher of the item.", "MARKET_NOT_PUBLISHER", errIDMarketNotPublisher)
	}

	return nil, service.Delete(ctx, itemID)
}

// marketModerate moves a resource between the states.
//
// The move is the one the moderation of the instance makes: a resource out
// of the review into the market, or out of the market into the archive when
// the operator wants it gone without deleting what the publisher wrote.
func marketModerate(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	itemID, err := requiredIDParam(req.Params, "itemId")
	if err != nil {
		return nil, err
	}

	state, err := requiredStringParam(req.Params, "state")
	if err != nil {
		return nil, err
	}
	if state != market.StateReview && state != market.StatePublished && state != market.StateArchived {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.MarketItems

	return nil, service.SetState(ctx, itemID, state)
}

// trustedPublisher answers whether the policies of the caller publish past
// the review.
func trustedPublisher(policies map[string]any) bool {
	trusted, _ := policies["canPublishToMarket"].(bool)
	return trusted
}

// derefString answers the text of the pointer, and the empty text of nothing.
func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
