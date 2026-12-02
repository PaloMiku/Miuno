/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PaloMiku/miuno/internal/core/market"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the market endpoints.
//
// The endpoints of the market are the endpoints of the port, so the
// identifiers of them are the ones the port names rather than the ones the
// upstream backend declares.
const (
	errIDMarketPublishForbidden = "1d4a6c8e-2b7f-4f3a-8c5d-9e0a1b2c3d4f"
	errIDMarketSlugTaken        = "9f1c2f3a-6b1e-4d0a-9f4e-2f9a5d1c7b31"
	errIDNoSuchMarketItem       = "2e5b7d9f-3c8a-4a4b-9d6e-0f1b2c3d4e5a"
	errIDMarketNotPublisher     = "3f6c8e0a-4d9b-4b5c-8e7f-1a2b3c4d5e6b"
)

// marketKindParam reads the kind of the resource the caller publishes.
func marketKindParam(req *api.Request) (string, error) {
	raw, present := req.Params["kind"]
	if !present {
		return "", apierr.NewInvalidParam()
	}
	kind, ok := raw.(string)
	if !ok || !market.IsKind(kind) {
		return "", apierr.NewInvalidParam()
	}
	return kind, nil
}

// marketSlugParam reads the slug of the resource the caller publishes.
func marketSlugParam(req *api.Request) (string, error) {
	raw, present := req.Params["slug"]
	if !present {
		return "", apierr.NewInvalidParam()
	}
	slug, ok := raw.(string)
	if !ok || !marketSlugPattern.MatchString(slug) {
		return "", apierr.NewInvalidParam()
	}
	return slug, nil
}

// The largest number of the pictures that stand beside the cover of a
// resource.
//
// The card of a resource shows the cover and a strip of the pictures of it,
// and a strip of more than a handful is a page of its own: a market of
// galleries rather than of resources.
const marketImagesLimit = 6

// The largest number of the colours that a theme of the market declares.
//
// A theme of the client declares around forty colours, and the card of a
// theme draws a dozen of them. The limit is the fence against a resource that
// carries a dictionary of its own, not a measurement of the themes.
const marketPreviewLimit = 64

// The shape of the name of a colour of a theme, and of the value of it.
//
// The colours of a theme reach the markup of the card of it, so the value of
// one is a colour rather than a document: a value that holds the marks of the
// markup is refused rather than escaped, because a theme that carries one has
// made a mistake that the publisher reads about.
var (
	marketPreviewKeyPattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	marketPreviewValuePattern = regexp.MustCompile("^[^<>\"`]{1,128}$")
)

// marketURLParam reads an address of the web the caller sends.
//
// The market shows an address rather than storing a copy of what it points
// at, so the address has to be one that a browser fetches: the port refuses
// the other schemes rather than writing a link that does nothing.
func marketURLParam(params api.Params, name string) (string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	if value == "" {
		return "", nil
	}
	if len(value) > 1024 || !marketURLValid(value) {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

// marketURLValid tells whether a text is an address that a browser fetches.
func marketURLValid(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if !parsed.IsAbs() || parsed.Host == "" {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return true
	default:
		return false
	}
}

// marketImagesParam reads the addresses of the pictures of a resource.
func marketImagesParam(params api.Params) ([]string, error) {
	raw, present := params["images"]
	if !present || raw == nil {
		return nil, nil
	}

	list, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if len(list) > marketImagesLimit {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(list))
	for _, entry := range list {
		value, ok := entry.(string)
		if !ok || len(value) > 1024 || !marketURLValid(value) {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, value)
	}
	return out, nil
}

// marketPreviewParam reads the colours of a theme.
//
// The colours are the ones the publishing client computed from the theme, and
// the market keeps them as they come: the card of a theme draws them, and a
// colour that the card cannot draw is a colour that the theme did not declare.
// The reading checks the shape of the names and of the values rather than
// their meaning, because the meaning belongs to the client.
func marketPreviewParam(params api.Params) (map[string]string, error) {
	raw, present := params["preview"]
	if !present || raw == nil {
		return nil, nil
	}

	object, ok := raw.(map[string]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if len(object) > marketPreviewLimit {
		return nil, apierr.NewInvalidParam()
	}

	out := make(map[string]string, len(object))
	for key, entry := range object {
		value, ok := entry.(string)
		if !ok || !marketPreviewKeyPattern.MatchString(key) || !marketPreviewValuePattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		out[key] = value
	}
	return out, nil
}

// packMarketItem packs a resource of the market with the name of its
// publisher, the way a card of the market reads.
func packMarketItem(ctx context.Context, req *api.Request, item *market.Item) (map[string]any, error) {
	service := req.Deps.Users

	publisher, err := service.FindByID(ctx, item.UserID)
	if err != nil {
		return nil, err
	}

	images := item.Images
	if images == nil {
		images = []string{}
	}
	var preview any
	if len(item.Preview) > 0 {
		preview = item.Preview
	}

	packed := map[string]any{
		"id":            item.ID,
		"userId":        item.UserID,
		"kind":          item.Kind,
		"slug":          item.Slug,
		"name":          item.Name,
		"description":   item.Description,
		"createdAt":     item.CreatedAt,
		"updatedAt":     item.UpdatedAt,
		"state":         item.State,
		"downloads":     item.Downloads,
		"sha256":        item.SHA256,
		"size":          item.Size,
		"likeCount":     item.LikeCount,
		"favoriteCount": item.FavoriteCount,
		// The card of a resource names where the resource comes from and
		// what it looks like, so that an account that installs a plugin is
		// able to read what it runs.
		"sourceUrl": item.SourceURL,
		"coverUrl":  item.CoverURL,
		"images":    images,
		"preview":   preview,
		// The card of a theme says whether the resource carries a sheet of
		// the styles beside its colours, so that the installer knows what it
		// may apply before it takes the text of the resource.
		"hasCSS": item.CSS != "",
	}
	if publisher != nil {
		packed["publisher"] = map[string]any{
			"id":       publisher.ID,
			"username": publisher.Username,
			"name":     publisher.Name,
		}
	}
	return packed, nil
}

// isDuplicate reports whether the error is the one of a unique key.
func isDuplicate(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

// newMarketError renders an error of the market endpoints.
func newMarketError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
