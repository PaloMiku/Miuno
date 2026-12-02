/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// endpointEndpoint shows the parameters of an endpoint of the upstream backend.
//
// The upstream backend reads them out of the list of the endpoints it holds,
// so that the console of the API of the frontend shows the parameters of an
// endpoint before it calls it. Miuno keeps the same list in its own parameter
// table, so that the answer of the port is the answer of the compatibility
// surface.
//
// An endpoint the upstream backend does not have is answered with nothing at
// all, and an endpoint that takes no parameters is answered with an empty
// list, which is what the upstream backend answers.
func endpointEndpoint(_ context.Context, req *api.Request) (any, error) {
	name, ok := req.Params.String("endpoint")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	params, found := api.ParamsOf(name)
	if !found {
		return json.RawMessage("null"), nil
	}

	out := make([]map[string]string, 0, len(params))
	for _, p := range params {
		out = append(out, map[string]string{"name": p.Name, "type": p.Type})
	}

	return map[string]any{"params": out}, nil
}
