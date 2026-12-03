/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func validRangeRequest(start, length int64) bool {
	return start >= 0 && length > 0 && start <= math.MaxInt64-(length-1)
}

func parseContentRange(value string, start, length int64) (int64, error) {
	if !validRangeRequest(start, length) {
		return 0, fmt.Errorf("%w: invalid byte range", ErrOperation)
	}
	unit, rangeAndSize, ok := strings.Cut(strings.TrimSpace(value), " ")
	if !ok || unit != "bytes" {
		return 0, fmt.Errorf("%w: invalid Content-Range", ErrOperation)
	}
	bounds, totalText, ok := strings.Cut(rangeAndSize, "/")
	if !ok || totalText == "*" {
		return 0, fmt.Errorf("%w: invalid Content-Range", ErrOperation)
	}
	first, lastText, ok := strings.Cut(bounds, "-")
	if !ok {
		return 0, fmt.Errorf("%w: invalid Content-Range", ErrOperation)
	}
	firstByte, firstErr := strconv.ParseInt(first, 10, 64)
	lastByte, lastErr := strconv.ParseInt(lastText, 10, 64)
	total, totalErr := strconv.ParseInt(totalText, 10, 64)
	if firstErr != nil || lastErr != nil || totalErr != nil || length <= 0 ||
		firstByte != start || lastByte != start+length-1 || total <= lastByte {
		return 0, fmt.Errorf("%w: mismatched Content-Range", ErrOperation)
	}
	return total, nil
}
