/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// limitParam reads the number of rows a list returns.
//
// The upstream parameter definitions allow a caller to ask for up to a hundred rows.
func limitParam(req *api.Request) (int, error) {
	raw, present := req.Params["limit"]
	if !present {
		return 10, nil
	}
	value, ok := raw.(float64)
	if !ok || value < 1 || value > 100 {
		return 0, apierr.NewInvalidParam()
	}
	return int(value), nil
}
