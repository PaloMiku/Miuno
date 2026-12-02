/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifier of the error of a search that the instance does not allow.
//
// The upstream backend declares it in the meta of the notes/search endpoint,
// so that a client of the upstream backend reacts the same way to this
// backend.
const errIDSearchUnavailable = "0b44998d-77aa-4427-80d0-d2c9b8523011"

// notesSearch searches the notes of the instance.
//
// The rules are the ones of the upstream notes/search endpoint.
func notesSearch(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	query, ok := req.Params.String("query")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	// The upstream backend only lets the accounts that may search the notes
	// search them.
	//
	// The policy is off by default, so a search is refused until the
	// instance or a role of the caller allows it.
	users := req.Deps.Users

	var userID *string
	if me != nil {
		userID = &me.ID
	}

	policies, err := users.PoliciesOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	if allowed, _ := policies["canSearchNotes"].(bool); !allowed {
		return nil, newSearchError("Search of notes unavailable.", "UNAVAILABLE", errIDSearchUnavailable)
	}

	limit, err := searchLimit(req.Params)
	if err != nil {
		return nil, err
	}

	rangeStartAt, err := searchMoment(req.Params, "rangeStartAt")
	if err != nil {
		return nil, err
	}
	rangeEndAt, err := searchMoment(req.Params, "rangeEndAt")
	if err != nil {
		return nil, err
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return nil, err
	}
	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return nil, err
	}
	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return nil, err
	}

	// The upstream backend turns the moments into identifiers, and an
	// identifier wins over a moment.
	if sinceID == nil && sinceDate != nil {
		value := mid.AID(*sinceDate)
		sinceID = &value
	}
	if untilID == nil && untilDate != nil {
		value := mid.AID(*untilDate)
		untilID = &value
	}

	noteUserID, err := idParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}
	channelID, err := idParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	var host *string
	if raw, present := req.Params["host"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		host = &value
	}

	service := req.Deps.Searches

	notes, err := service.Notes(ctx, me, search.NotesOptions{
		Query:        query,
		UserID:       noteUserID,
		ChannelID:    channelID,
		Host:         host,
		RangeStartAt: rangeStartAt,
		RangeEndAt:   rangeEndAt,
		SinceID:      sinceID,
		UntilID:      untilID,
		Limit:        limit,
	})
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// notesSearchByTag searches the notes that hold the given tags.
//
// The rules are the ones of the upstream notes/search-by-tag endpoint.
func notesSearchByTag(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	groups, err := searchTagGroups(req.Params)
	if err != nil {
		return nil, err
	}

	limit, err := searchLimit(req.Params)
	if err != nil {
		return nil, err
	}

	reply, err := boolParam(req.Params, "reply")
	if err != nil {
		return nil, err
	}
	renote, err := boolParam(req.Params, "renote")
	if err != nil {
		return nil, err
	}
	withFiles, err := boolParam(req.Params, "withFiles")
	if err != nil {
		return nil, err
	}
	poll, err := boolParam(req.Params, "poll")
	if err != nil {
		return nil, err
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return nil, err
	}
	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return nil, err
	}
	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return nil, err
	}

	// The upstream backend only reads the moments when it has no identifier,
	// because an identifier wins over a moment.
	if sinceID == nil && untilID == nil {
		if sinceDate != nil {
			value := mid.AID(*sinceDate)
			sinceID = &value
		}
		if untilDate != nil {
			value := mid.AID(*untilDate)
			untilID = &value
		}
	}

	service := req.Deps.Searches

	notes, err := service.NotesByTag(ctx, me, search.TagOptions{
		Tags:      groups,
		Reply:     reply,
		Renote:    renote,
		WithFiles: withFiles != nil && *withFiles,
		Poll:      poll,
		SinceID:   sinceID,
		UntilID:   untilID,
		Limit:     limit,
	})
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// searchTagGroups reads the tags of a search of the tags of the notes.
//
// The rules are the ones of the upstream parameter definition: the endpoint
// takes either one tag or groups of tags, the tags of a group are chained
// with AND and the groups are chained with OR.
func searchTagGroups(params api.Params) ([][]string, error) {
	if raw, present := params["tag"]; present {
		tag, ok := raw.(string)
		if !ok || tag == "" {
			return nil, apierr.NewInvalidParam()
		}
		return [][]string{{tag}}, nil
	}

	raw, present := params["query"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}

	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, apierr.NewInvalidParam()
	}

	groups := make([][]string, 0, len(list))
	for _, item := range list {
		inner, ok := item.([]any)
		if !ok || len(inner) == 0 {
			return nil, apierr.NewInvalidParam()
		}

		tags := make([]string, 0, len(inner))
		for _, tag := range inner {
			text, ok := tag.(string)
			if !ok || text == "" {
				return nil, apierr.NewInvalidParam()
			}
			tags = append(tags, text)
		}
		groups = append(groups, tags)
	}

	return groups, nil
}

// searchLimit reads the limit of a search.
//
// The rules are the ones of the upstream parameter definition: the limit is
// between one and a hundred notes.
func searchLimit(params api.Params) (int, error) {
	raw, present := params["limit"]
	if !present {
		return 10, nil
	}

	value, ok := raw.(float64)
	if !ok || value < 1 || value > 100 {
		return 0, apierr.NewInvalidParam()
	}
	return int(value), nil
}

// searchMoment reads a moment of a search.
//
// The upstream endpoints take the moment in milliseconds since the epoch,
// and the schema of them declares the moment nullable: the upstream frontend
// sends an explicit null when the caller picked no moment of its own
// (packages/backend/src/models/json-schema/Note.ts), so a null is the absence
// of the moment rather than a value that does not parse.
func searchMoment(params api.Params, name string) (*time.Time, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}

	value, ok := raw.(float64)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	moment := time.UnixMilli(int64(value))
	return &moment, nil
}

// newSearchError renders an error of the search endpoints.
func newSearchError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
