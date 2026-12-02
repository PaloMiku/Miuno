/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package pagination builds the condition and the order of a paginated query.
//
// The rules are the ones of the upstream QueryService.makePaginationQuery
// (packages/backend/src/core/QueryService.ts), which every list of the
// upstream backend uses.
package pagination

import (
	"fmt"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/mid"
)

// Params holds the pagination of a list.
type Params struct {
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
	// SinceDate is the moment of the newest row of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest row of the list.
	UntilDate *time.Time
	// Column names the column of the identifier the pagination works on.
	//
	// It holds "id" when the caller names no column, which is the column of
	// the table of every list that reads one table alone. A list that joins
	// another table has to name the column of its own table, because the
	// identifier of the other table would make the column of the pagination
	// ambiguous.
	Column string
}

// Build builds the condition and the order of a paginated query.
//
// The conditions and the arguments are the ones of the caller, the condition
// of the pagination is added to them.
func Build(conditions []string, args []any, params Params) (string, string, []any) {
	conditions, direction, args := BuildConditions(conditions, args, params)
	return Where(conditions), direction, args
}

// Bounds holds the two ends of a paginated list.
//
// The ends are the identifiers of the rows the list starts and stops at, and
// they are the arguments that the queries of the compiler take.
type Bounds struct {
	// SinceID is the identifier of the newest row of the list.
	//
	// It holds nothing when the list names no end at all.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	//
	// It holds nothing when the list names no end at all.
	UntilID *string
	// Ascending tells whether the list walks up rather than down.
	//
	// It holds true when the list names the row it starts at and nothing
	// that ends it, which is the only case in which the upstream backend
	// walks a list up.
	Ascending bool
}

// Resolve answers with the two ends of a paginated list.
//
// The rules are the ones of the upstream QueryService.makePaginationQuery:
// an identifier wins over a moment, because the upstream backend looks at
// the identifiers first and at the moments only when it finds no identifier
// at all. A client that names both an identifier and a moment therefore
// gets the list the identifiers describe and not the list the moments
// describe.
//
// The moments become identifiers here, because the moments of the upstream
// backend are the identifiers of the rows of the moment, which is what
// mid.AID answers with.
func Resolve(params Params) Bounds {
	bounds := Bounds{}

	switch {
	case params.SinceID != nil && params.UntilID != nil:
		bounds.SinceID = params.SinceID
		bounds.UntilID = params.UntilID
	case params.SinceID != nil:
		bounds.SinceID = params.SinceID
		bounds.Ascending = true
	case params.UntilID != nil:
		bounds.UntilID = params.UntilID
	case params.SinceDate != nil && params.UntilDate != nil:
		since := mid.AID(*params.SinceDate)
		until := mid.AID(*params.UntilDate)
		bounds.SinceID = &since
		bounds.UntilID = &until
	case params.SinceDate != nil:
		since := mid.AID(*params.SinceDate)
		bounds.SinceID = &since
		bounds.Ascending = true
	case params.UntilDate != nil:
		until := mid.AID(*params.UntilDate)
		bounds.UntilID = &until
	}

	return bounds
}


// BuildConditions builds the conditions and the order of a paginated query.
//
// The conditions of the pagination are added to the conditions of the caller,
// which come first. A caller that needs a condition of its own after the ones
// of the pagination uses this function, so that the order of the conditions
// stays the one of the upstream backend.
func BuildConditions(conditions []string, args []any, params Params) ([]string, string, []any) {
	column := params.Column
	if column == "" {
		column = "id"
	}
	switch {
	case params.SinceID != nil && params.UntilID != nil:
		args = append(args, *params.SinceID, *params.UntilID)
		conditions = append(conditions,
			fmt.Sprintf(`%s > $%d`, column, len(args)-1),
			fmt.Sprintf(`%s < $%d`, column, len(args)))
		return conditions, "DESC", args
	case params.SinceID != nil:
		args = append(args, *params.SinceID)
		conditions = append(conditions, fmt.Sprintf(`%s > $%d`, column, len(args)))
		return conditions, "ASC", args
	case params.UntilID != nil:
		args = append(args, *params.UntilID)
		conditions = append(conditions, fmt.Sprintf(`%s < $%d`, column, len(args)))
		return conditions, "DESC", args
	case params.SinceDate != nil && params.UntilDate != nil:
		args = append(args, mid.AID(*params.SinceDate), mid.AID(*params.UntilDate))
		conditions = append(conditions,
			fmt.Sprintf(`%s > $%d`, column, len(args)-1),
			fmt.Sprintf(`%s < $%d`, column, len(args)))
		return conditions, "DESC", args
	case params.SinceDate != nil:
		args = append(args, mid.AID(*params.SinceDate))
		conditions = append(conditions, fmt.Sprintf(`%s > $%d`, column, len(args)))
		return conditions, "ASC", args
	case params.UntilDate != nil:
		args = append(args, mid.AID(*params.UntilDate))
		conditions = append(conditions, fmt.Sprintf(`%s < $%d`, column, len(args)))
		return conditions, "DESC", args
	default:
		return conditions, "DESC", args
	}
}

// Where renders the condition of a query.
func Where(conditions []string) string {
	if len(conditions) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(conditions, " AND ")
}
