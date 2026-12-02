/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// usersSearch searches the accounts of the instance.
//
// The rules are the ones of the upstream users/search endpoint.
func usersSearch(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	query, ok := req.Params.String("query")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	limit, err := searchLimit(req.Params)
	if err != nil {
		return nil, err
	}

	offset := 0
	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || value < 0 {
			return nil, apierr.NewInvalidParam()
		}
		offset = int(value)
	}

	origin := "combined"
	if raw, present := req.Params["origin"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch value {
		case "local", "remote", "combined":
			origin = value
		default:
			return nil, apierr.NewInvalidParam()
		}
	}

	detail := true
	if raw, present := req.Params["detail"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		detail = value
	}

	found, err := req.Deps.Users.Search(ctx, user.SearchOptions{
		Query:  query,
		Offset: offset,
		Limit:  limit,
		Origin: origin,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	return packUsers(ctx, req, found, me, detail)
}

// usersSearchByUsernameAndHost searches the accounts of the instance by their
// name and their instance.
//
// The rules are the ones of the upstream users/search-by-username-and-host
// endpoint.
func usersSearchByUsernameAndHost(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	username, err := optionalStringParam(req.Params, "username")
	if err != nil {
		return nil, err
	}

	host, err := optionalStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	// The upstream endpoint takes the name of the account or the instance of
	// the account, and one of them has to be there.
	if !req.Params.Has("username") && !req.Params.Has("host") {
		return nil, apierr.NewInvalidParam()
	}

	limit, err := searchLimit(req.Params)
	if err != nil {
		return nil, err
	}

	detail := true
	if raw, present := req.Params["detail"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		detail = value
	}

	users := req.Deps.Users

	found, err := users.SearchByUsernameAndHost(ctx, user.UsernameAndHostOptions{
		Username: username,
		Host:     host,
		Limit:    limit,
		Me:       me,
	})
	if err != nil {
		return nil, err
	}

	return packUsers(ctx, req, found, me, detail)
}

// packUsers renders the accounts of a search.
//
// The rules are the ones of the upstream UserEntityService.packMany: the
// accounts are packed in detail or in short, the way the caller asked for.
func packUsers(ctx context.Context, req *api.Request, users []*sqlc.User, me *sqlc.User, detail bool) (any, error) {
	service := req.Deps.Users

	schema := user.SchemaLite
	if detail {
		schema = user.SchemaDetailed
	}

	out := make([]any, 0, len(users))
	if len(users) == 0 {
		return out, nil
	}

	packed, err := service.PackMany(ctx, users, user.PackOptions{
		Schema: schema,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	for _, account := range packed {
		out = append(out, account)
	}
	return out, nil
}

// optionalStringParam reads a parameter that holds a text or nothing.
//
// The upstream endpoints take the parameters of this shape as nullable.
func optionalStringParam(params api.Params, name string) (*string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}

	value, ok := raw.(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}
