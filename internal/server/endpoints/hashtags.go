/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/hashtag"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/mfm"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifier of the error of the hashtag endpoints.
//
// The upstream backend declares it in the meta of the endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const errIDNoSuchHashtag = "110ee688-193e-4a3a-9ecf-c167b2e6981e"

// hashtagsList returns the hashtags of the instance.
//
// The rules are the ones of the upstream hashtags/list endpoint. The port has
// no other instance, so the counters of the accounts of the other instances
// are always zero.
func hashtagsList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := currentUser(ctx, req); err != nil {
		return nil, err
	}

	sort, ok := req.Params["sort"].(string)
	if !ok || !isHashtagSort(sort) {
		return nil, apierr.NewInvalidParam()
	}

	opts := hashtag.ListOptions{Sort: sort}

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Limit = int(limit)
	}

	if value, err := boolParam(req.Params, "attachedToUserOnly"); err != nil {
		return nil, err
	} else if value != nil {
		opts.AttachedToUserOnly = *value
	}
	if value, err := boolParam(req.Params, "attachedToLocalUserOnly"); err != nil {
		return nil, err
	} else if value != nil {
		opts.AttachedToLocalUserOnly = *value
	}
	if value, err := boolParam(req.Params, "attachedToRemoteUserOnly"); err != nil {
		return nil, err
	} else if value != nil {
		opts.AttachedToRemoteUserOnly = *value
	}

	// mentionedOnly keeps the hashtags that a note of the instance carries,
	// and drops the ones that only the profile of an account holds.
	if value, err := boolParam(req.Params, "mentionedOnly"); err != nil {
		return nil, err
	} else if value != nil {
		opts.MentionedOnly = *value
	}

	service := req.Deps.Hashtags

	hashtags, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	return service.PackMany(ctx, hashtags)
}

// hashtagsSearch looks the hashtags up by their name.
//
// The rules are the ones of the upstream hashtags/search endpoint.
func hashtagsSearch(ctx context.Context, req *api.Request) (any, error) {
	if _, err := currentUser(ctx, req); err != nil {
		return nil, err
	}

	query, ok := req.Params["query"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	limit := 10
	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return nil, apierr.NewInvalidParam()
		}
		limit = int(value)
	}

	offset := 0
	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || !validOffset(value) {
			return nil, apierr.NewInvalidParam()
		}
		offset = int(value)
	}

	service := req.Deps.Hashtags

	// mentionedOnly keeps the hashtags that a note of the instance carries,
	// and drops the ones that only the profile of an account holds.
	mentionedOnly := false
	if value, err := boolParam(req.Params, "mentionedOnly"); err != nil {
		return nil, err
	} else if value != nil {
		mentionedOnly = *value
	}

	names, err := service.Search(ctx, query, limit, offset, mentionedOnly)
	if err != nil {
		return nil, err
	}

	return names, nil
}

// hashtagsShow shows a hashtag.
//
// The rules are the ones of the upstream hashtags/show endpoint.
func hashtagsShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := currentUser(ctx, req); err != nil {
		return nil, err
	}

	tag, ok := req.Params["tag"].(string)
	if !ok || tag == "" {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Hashtags

	target, err := service.FindByName(ctx, normalizeTag(tag))
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, &apierr.APIError{
			Message:        "No such hashtag.",
			Code:           "NO_SUCH_HASHTAG",
			ID:             errIDNoSuchHashtag,
			Kind:           apierr.KindClient,
			HTTPStatusCode: http.StatusBadRequest,
		}
	}

	return service.Pack(ctx, target)
}

// hashtagsTrend returns the hashtags the instance talks about.
//
// The rules are the ones of the upstream hashtags/trend endpoint.
func hashtagsTrend(ctx context.Context, req *api.Request) (any, error) {
	if _, err := currentUser(ctx, req); err != nil {
		return nil, err
	}

	service := req.Deps.Hashtags

	return service.Trend(ctx)
}

// hashtagsUsers returns the accounts that hold a hashtag in their profile.
//
// The rules are the ones of the upstream hashtags/users endpoint. The port has
// no other instance, so the accounts of the other instances are never
// answered.
func hashtagsUsers(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	tag, ok := req.Params["tag"].(string)
	if !ok || tag == "" {
		return nil, apierr.NewInvalidParam()
	}

	sort, ok := req.Params["sort"].(string)
	if !ok || !isHashtagUserSort(sort) {
		return nil, apierr.NewInvalidParam()
	}

	opts := hashtag.UsersOptions{Sort: sort}

	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Limit = int(value)
	}

	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || !validOffset(value) {
			return nil, apierr.NewInvalidParam()
		}
		opts.Offset = int(value)
	}

	if raw, present := req.Params["state"]; present {
		state, ok := raw.(string)
		if !ok || (state != "all" && state != "alive") {
			return nil, apierr.NewInvalidParam()
		}
		opts.Alive = state == "alive"
	}

	if raw, present := req.Params["origin"]; present {
		origin, ok := raw.(string)
		if !ok || (origin != "combined" && origin != "local" && origin != "remote") {
			return nil, apierr.NewInvalidParam()
		}
		opts.Origin = origin
	}

	service := req.Deps.Hashtags

	users, err := service.Users(ctx, normalizeTag(tag), opts)
	if err != nil {
		return nil, err
	}

	packed, err := req.Deps.Users.PackMany(ctx, users, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, account := range packed {
		out = append(out, account)
	}
	return out, nil
}

// isHashtagSort reports whether the order of the list of the hashtags is an
// order the upstream backend knows.
func isHashtagSort(sort string) bool {
	switch sort {
	case "+mentionedUsers", "-mentionedUsers",
		"+mentionedLocalUsers", "-mentionedLocalUsers",
		"+mentionedRemoteUsers", "-mentionedRemoteUsers",
		"+attachedUsers", "-attachedUsers",
		"+attachedLocalUsers", "-attachedLocalUsers",
		"+attachedRemoteUsers", "-attachedRemoteUsers":
		return true
	default:
		return false
	}
}

// isHashtagUserSort reports whether the order of the list of the accounts of
// a hashtag is an order the upstream backend knows.
func isHashtagUserSort(sort string) bool {
	switch sort {
	case "+follower", "-follower",
		"+createdAt", "-createdAt",
		"+updatedAt", "-updatedAt":
		return true
	default:
		return false
	}
}

// normalizeTag renders a hashtag the way the upstream implementation stores
// it, so that it is looked up the same way.
//
// The rules are the ones of the upstream normalizeForSearch.
func normalizeTag(tag string) string {
	return mfm.NormalizeTag(tag)
}
