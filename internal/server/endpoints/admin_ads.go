/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/ad"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the advertisements of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminNoSuchAdUpdate = "b7aa1727-1354-47bc-a182-3a9c3973d300"
	errIDAdminNoSuchAdDelete = "ccac9863-3a03-416e-b899-8a64041118b1"
)

// adminAdCreate makes an advertisement.
//
// The rules are the ones of the upstream admin/ad/create endpoint.
func adminAdCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readAdCreateParams(req)
	if err != nil {
		return nil, err
	}

	service := ad.New(req.Deps.Pool, req.Deps.Queries)

	created, err := service.Create(ctx, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "createAd", map[string]any{
		"adId": created.ID,
		"ad":   adEntity(created),
	}); err != nil {
		return nil, err
	}

	return adPacked(created), nil
}

// adminAdList lists the advertisements of the instance.
//
// The rules are the ones of the upstream admin/ad/list endpoint.
func adminAdList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	opts, err := readAdListParams(req)
	if err != nil {
		return nil, err
	}

	service := ad.New(req.Deps.Pool, req.Deps.Queries)

	ads, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for i := range ads {
		out = append(out, adPacked(&ads[i]))
	}
	return out, nil
}

// adminAdUpdate changes an advertisement.
//
// The rules are the ones of the upstream admin/ad/update endpoint: only the
// properties that the caller names change.
func adminAdUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	adID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	sets, err := readAdUpdateParams(req)
	if err != nil {
		return nil, err
	}

	service := ad.New(req.Deps.Pool, req.Deps.Queries)

	before, err := service.FindByID(ctx, adID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, newAdminError("No such ad.", "NO_SUCH_AD", errIDAdminNoSuchAdUpdate)
	}

	after, err := service.Update(ctx, adID, sets)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateAd", map[string]any{
		"adId":   adID,
		"before": adEntity(before),
		"after":  adEntity(after),
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminAdDelete takes an advertisement away.
//
// The rules are the ones of the upstream admin/ad/delete endpoint.
func adminAdDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	adID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := ad.New(req.Deps.Pool, req.Deps.Queries)

	before, err := service.FindByID(ctx, adID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, newAdminError("No such ad.", "NO_SUCH_AD", errIDAdminNoSuchAdDelete)
	}

	if err := service.Delete(ctx, adID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteAd", map[string]any{
		"adId": adID,
		"ad":   adEntity(before),
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adPacked renders an advertisement in the shape that the API returns.
func adPacked(a *sqlc.Ad) map[string]any {
	return map[string]any{
		"id":          a.ID,
		"expiresAt":   isoTime(sqlc.Moment(a.ExpiresAt)),
		"startsAt":    isoTime(sqlc.Moment(a.StartsAt)),
		"dayOfWeek":   a.DayOfWeek,
		"isSensitive": a.IsSensitive,
		"url":         a.URL,
		"imageUrl":    a.ImageURL,
		"memo":        a.Memo,
		"place":       a.Place,
		"priority":    a.Priority,
		"ratio":       a.Ratio,
	}
}

// adEntity renders an advertisement in the shape of the upstream entity, the
// way the log of the moderators holds it.
func adEntity(a *sqlc.Ad) map[string]any {
	if a == nil {
		return nil
	}
	return map[string]any{
		"id":          a.ID,
		"expiresAt":   isoTime(sqlc.Moment(a.ExpiresAt)),
		"startsAt":    isoTime(sqlc.Moment(a.StartsAt)),
		"place":       a.Place,
		"priority":    a.Priority,
		"ratio":       a.Ratio,
		"url":         a.URL,
		"imageUrl":    a.ImageURL,
		"memo":        a.Memo,
		"dayOfWeek":   a.DayOfWeek,
		"isSensitive": a.IsSensitive,
	}
}

// readAdCreateParams reads the parameters of an advertisement to make.
//
// The rules are the ones of the upstream param definition of the admin/ad/create
// endpoint.
func readAdCreateParams(req *api.Request) (ad.CreateOptions, error) {
	var out ad.CreateOptions

	url, err := requiredStringParam(req.Params, "url")
	if err != nil {
		return out, err
	}
	if url == "" {
		return out, apierr.NewInvalidParam()
	}
	out.URL = url

	memo, err := requiredStringParam(req.Params, "memo")
	if err != nil {
		return out, err
	}
	out.Memo = memo

	place, err := requiredStringParam(req.Params, "place")
	if err != nil {
		return out, err
	}
	out.Place = place

	priority, err := requiredStringParam(req.Params, "priority")
	if err != nil {
		return out, err
	}
	out.Priority = priority

	ratio, err := requiredIntParam(req.Params, "ratio")
	if err != nil {
		return out, err
	}
	out.Ratio = ratio

	imageURL, err := requiredStringParam(req.Params, "imageUrl")
	if err != nil {
		return out, err
	}
	if imageURL == "" {
		return out, apierr.NewInvalidParam()
	}
	out.ImageURL = imageURL

	dayOfWeek, err := requiredIntParam(req.Params, "dayOfWeek")
	if err != nil {
		return out, err
	}
	out.DayOfWeek = dayOfWeek

	expiresAt, err := requiredIntParam(req.Params, "expiresAt")
	if err != nil {
		return out, err
	}
	moment, err := momentOfMilliseconds(expiresAt)
	if err != nil {
		return out, err
	}
	out.ExpiresAt = moment

	startsAt, err := requiredIntParam(req.Params, "startsAt")
	if err != nil {
		return out, err
	}
	moment, err = momentOfMilliseconds(startsAt)
	if err != nil {
		return out, err
	}
	out.StartsAt = moment

	// The upstream backend lets the sensitivity of the advertisement be left
	// out, and it is false then.
	if raw, present := req.Params["isSensitive"]; present {
		value, ok := raw.(bool)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.IsSensitive = value
	}

	return out, nil
}

// readAdUpdateParams reads the parameters of a change of an advertisement.
//
// The rules are the ones of the upstream param definition of the admin/ad/update
// endpoint: a parameter that was not sent leaves the value alone, a parameter
// that was sent as null clears the value, and a parameter that was sent with a
// value changes it.
//
// The upstream backend reads the moments of the advertisement with a test for
// the value, so that a moment of zero leaves the value alone.
func readAdUpdateParams(req *api.Request) (map[string]any, error) {
	out := map[string]any{}

	for _, name := range []string{"url", "imageUrl"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set {
			continue
		}
		if value.Null {
			return nil, apierr.NewInvalidParam()
		}
		text, _ := value.Value.(string)
		if text == "" {
			return nil, apierr.NewInvalidParam()
		}
		out[name] = text
	}

	for _, name := range []string{"memo", "place", "priority"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set {
			continue
		}
		if value.Null {
			return nil, apierr.NewInvalidParam()
		}
		text, _ := value.Value.(string)
		out[name] = text
	}

	for _, name := range []string{"ratio", "dayOfWeek"} {
		value, err := optionalNumberParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if value.Set {
			out[name] = value.Value
		}
	}

	for _, name := range []string{"expiresAt", "startsAt"} {
		value, err := optionalNumberParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set {
			continue
		}
		number, _ := value.Value.(int)
		if number == 0 {
			continue
		}
		moment, err := momentOfMilliseconds(number)
		if err != nil {
			return nil, err
		}
		out[name] = sqlc.At(moment)
	}

	flag, err := optionalFlagParam(req.Params, "isSensitive")
	if err != nil {
		return nil, err
	}
	if flag.Set {
		out["isSensitive"] = flag.Value
	}

	return out, nil
}

// readAdListParams reads the parameters of a list of the advertisements of the
// administration.
//
// The rules are the ones of the upstream param definition of the admin/ad/list
// endpoint.
func readAdListParams(req *api.Request) (ad.ListOptions, error) {
	out := ad.ListOptions{Limit: 10}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.UntilDate = untilDate

	publishing, err := boolParam(req.Params, "publishing")
	if err != nil {
		return out, err
	}
	out.Publishing = publishing

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Limit = int(limit)
	}

	return out, nil
}
