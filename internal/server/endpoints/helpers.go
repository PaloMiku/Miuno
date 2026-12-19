/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// maxOffset is the largest offset a caller may ask for.
//
// The queries of the database name the offset with a 32-bit integer, so an
// offset above this bound would wrap rather than skip that many rows.
const maxOffset = 1<<31 - 1

// validOffset tells whether a caller-provided offset fits a query.
func validOffset(value float64) bool {
	return value >= 0 && value <= maxOffset
}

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
