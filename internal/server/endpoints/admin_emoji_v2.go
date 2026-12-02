/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The sort keys the list of the custom emojis may be ordered by.
//
// The upstream backend names them in its definition of the endpoint.
var adminEmojiSortKeys = []string{
	"+id", "-id",
	"+updatedAt", "-updatedAt",
	"+name", "-name",
	"+host", "-host",
	"+uri", "-uri",
	"+publicUrl", "-publicUrl",
	"+type", "-type",
	"+aliases", "-aliases",
	"+category", "-category",
	"+license", "-license",
	"+isSensitive", "-isSensitive",
	"+localOnly", "-localOnly",
	"+roleIdsThatCanBeUsedThisEmojiAsReaction", "-roleIdsThatCanBeUsedThisEmojiAsReaction",
}

// adminEmojiListV2 lists the custom emojis of the instance for the
// administration.
//
// The rules are the ones of the upstream v2/admin/emoji/list endpoint: the
// filters of the query are applied by the database, the list is a page of all
// of the emojis, and the answer tells how many emojis there are.
func adminEmojiListV2(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	opts, err := readAdminEmojiV2Options(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	result, err := service.Fetch(ctx, opts)
	if err != nil {
		return nil, err
	}

	// The roles of the page are read with one query for all of them, so that
	// a page of a hundred restricted emojis is three queries rather than a
	// hundred.
	emojis, err := service.PackDetailedAdminPage(ctx, result.Emojis)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"emojis":   emojis,
		"count":    result.Count,
		"allCount": result.AllCount,
		"allPages": result.AllPages,
	}, nil
}

// readAdminEmojiV2Options reads the parameters of the list of the custom
// emojis.
//
// The rules are the ones of the upstream v2/admin/emoji/list endpoint.
func readAdminEmojiV2Options(req *api.Request) (emoji.FetchOptions, error) {
	opts := emoji.FetchOptions{}

	query, err := readAdminEmojiV2Query(req)
	if err != nil {
		return opts, err
	}
	opts.Query = query

	sinceID, err := optionalIDParam(req.Params, "sinceId")
	if err != nil {
		return opts, err
	}
	opts.SinceID = sinceID

	untilID, err := optionalIDParam(req.Params, "untilId")
	if err != nil {
		return opts, err
	}
	opts.UntilID = untilID

	// The upstream backend turns the moments into the identifiers of the rows
	// that were made at that moment.
	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return opts, err
	}
	if opts.SinceID == nil && sinceDate != nil {
		id := mid.AID(*sinceDate)
		opts.SinceID = &id
	}

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return opts, err
	}
	if opts.UntilID == nil && untilDate != nil {
		id := mid.AID(*untilDate)
		opts.UntilID = &id
	}

	limit, err := limitParam(req)
	if err != nil {
		return opts, err
	}
	opts.Limit = limit

	if raw, present := req.Params["page"]; present {
		value, ok := raw.(float64)
		// The upstream backend lets a page that is not a number of rows
		// reach the database, which then refuses it. The port refuses it
		// right away.
		if !ok || value < 1 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Page = int(value)
	}

	sortKeys, err := readAdminEmojiSortKeys(req)
	if err != nil {
		return opts, err
	}
	opts.SortKeys = sortKeys

	return opts, nil
}

// readAdminEmojiV2Query reads the filters of the list of the custom emojis.
//
// The rules are the ones of the upstream v2/admin/emoji/list endpoint, whose
// query is an object that may be left out.
func readAdminEmojiV2Query(req *api.Request) (*emoji.FetchQuery, error) {
	raw, present := req.Params["query"]
	if !present || raw == nil {
		return nil, nil
	}

	values, ok := raw.(map[string]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	params := api.Params(values)

	query := &emoji.FetchQuery{}

	for _, field := range []struct {
		name  string
		value **string
	}{
		{"updatedAtFrom", &query.UpdatedAtFrom},
		{"updatedAtTo", &query.UpdatedAtTo},
		{"name", &query.Name},
		{"host", &query.Host},
		{"uri", &query.URI},
		{"publicUrl", &query.PublicURL},
		{"type", &query.Type},
		{"aliases", &query.Aliases},
		{"category", &query.Category},
		{"license", &query.License},
	} {
		value, err := optionalStringParam(params, field.name)
		if err != nil {
			return nil, err
		}
		*field.value = value
	}

	if value, present := params["isSensitive"]; present && value != nil {
		flag, ok := value.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		query.IsSensitive = &flag
	}

	if value, present := params["localOnly"]; present && value != nil {
		flag, ok := value.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		query.LocalOnly = &flag
	}

	if value, present := params["hostType"]; present && value != nil {
		hostType, ok := value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch hostType {
		case "local", "remote", "all":
			query.HostType = hostType
		default:
			return nil, apierr.NewInvalidParam()
		}
	}

	roleIDs, err := optionalStringArrayParam(params, "roleIds")
	if err != nil {
		return nil, err
	}
	query.RoleIDs = roleIDs

	return query, nil
}

// readAdminEmojiSortKeys reads the keys the list of the custom emojis is
// ordered by.
//
// The rules are the ones of the upstream v2/admin/emoji/list endpoint, which
// names the keys it accepts.
func readAdminEmojiSortKeys(req *api.Request) ([]string, error) {
	raw, present := req.Params["sortKeys"]
	if !present || raw == nil {
		return nil, nil
	}

	values, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(values))
	for _, value := range values {
		key, ok := value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if !isAdminEmojiSortKey(key) {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, key)
	}
	return out, nil
}

// isAdminEmojiSortKey reports whether the list of the custom emojis may be
// ordered by the key.
func isAdminEmojiSortKey(key string) bool {
	for _, known := range adminEmojiSortKeys {
		if known == key {
			return true
		}
	}
	return false
}
