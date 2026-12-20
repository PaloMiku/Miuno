/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// notesShowPartialBulk returns the part of the notes with the given
// identifiers.
//
// The part of a note holds the identifier of the note, the reactions of the
// note and the custom emojis of the reactions.
//
// The rules are the ones of the upstream notes/show-partial-bulk endpoint.
func notesShowPartialBulk(ctx context.Context, req *api.Request) (any, error) {
	noteIDs, err := noteIDList(req.Params, "noteIds", 1, 100)
	if err != nil {
		return nil, err
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Notes

	partial, err := service.Partial(ctx, noteIDs, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(partial))
	for _, p := range partial {
		out = append(out, p)
	}
	return out, nil
}

// noteIDList reads a list of identifiers of the notes.
//
// The checks are the ones of the upstream backend, which validates the
// parameters with a JSON schema.
func noteIDList(params api.Params, name string, min, max int) ([]string, error) {
	raw, present := params[name]
	if !present {
		return nil, apierr.NewInvalidParam()
	}

	items, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if len(items) < min || len(items) > max {
		return nil, apierr.NewInvalidParam()
	}

	ids := make([]string, 0, len(items))
	for _, item := range items {
		id, ok := item.(string)
		if !ok || !idPattern.MatchString(id) {
			return nil, apierr.NewInvalidParam()
		}
		ids = append(ids, id)
	}
	return ids, nil
}
