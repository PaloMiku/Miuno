/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio

import (
	"context"
	"math"
	"sort"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

const (
	organizationPositionStep int64 = 1_048_576
	rebalanceWindow          int64 = 17 // Up to 16 neighbors per side plus a boundary.
)

// MaxReorderChapters is the number of chapters one reorder may move.
const MaxReorderChapters = 200

type rankedItem struct {
	id       string
	position int64
}

// A scope is either the volumes of a project or the chapters of one volume.
// Its project must already be locked by the caller.
type orderScope struct {
	projectID    string
	collectionID string
}

func (scope orderScope) window(ctx context.Context, q *sqlc.Queries, exclude string, pivot *int64, size int32) ([]rankedItem, error) {
	if scope.collectionID != "" {
		rows, err := q.StudioChapterOrderWindow(ctx, sqlc.StudioChapterOrderWindowParams{
			CollectionID: scope.collectionID, ExcludeID: exclude, Pivot: pivot, WindowSize: size,
		})
		items := make([]rankedItem, 0, len(rows))
		for _, row := range rows {
			items = append(items, rankedItem{row.ContentID, row.Position})
		}
		return items, err
	}
	rows, err := q.StudioVolumeOrderWindow(ctx, sqlc.StudioVolumeOrderWindowParams{
		ProjectID: scope.projectID, ExcludeID: exclude, Pivot: pivot, WindowSize: size,
	})
	items := make([]rankedItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, rankedItem{row.ID, row.Position})
	}
	return items, err
}

func (scope orderScope) writeRanks(ctx context.Context, q *sqlc.Queries, ids []string, positions []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if scope.collectionID != "" {
		return q.StudioWriteChapterRanks(ctx, sqlc.StudioWriteChapterRanksParams{
			CollectionID: scope.collectionID, ContentIds: ids, Positions: positions,
		})
	}
	return q.StudioWriteVolumeRanks(ctx, sqlc.StudioWriteVolumeRanksParams{
		ProjectID: scope.projectID, VolumeIds: ids, Positions: positions,
	})
}

func (scope orderScope) place(ctx context.Context, q *sqlc.Queries, exclude string, current int64, pivot *int64) (int64, bool, error) {
	items, err := scope.window(ctx, q, exclude, pivot, 1)
	if err != nil {
		return 0, false, err
	}
	at := insertionIndex(items, pivot)
	lower, upper := int64(0), int64(math.MaxInt64)
	if at > 0 {
		lower = items[at-1].position
	}
	if at < len(items) {
		upper = items[at].position
	}
	if current > lower && (at == len(items) || current < upper) {
		return current, false, nil
	}
	if pivot == nil && upper-lower > organizationPositionStep {
		return lower + organizationPositionStep, true, nil
	}
	if upper-lower > 1 {
		return lower + (upper-lower)/2, true, nil
	}
	position, err := scope.rebalance(ctx, q, exclude, pivot)
	return position, true, err
}

func insertionIndex(items []rankedItem, pivot *int64) int {
	if pivot == nil {
		return len(items)
	}
	return sort.Search(len(items), func(i int) bool { return items[i].position >= *pivot })
}

func (scope orderScope) rebalance(ctx context.Context, q *sqlc.Queries, exclude string, pivot *int64) (int64, error) {
	for size := int32(rebalanceWindow); ; size *= 2 {
		items, err := scope.window(ctx, q, exclude, pivot, size)
		if err != nil {
			return 0, err
		}
		at := insertionIndex(items, pivot)
		lower, upper := int64(0), int64(math.MaxInt64)
		if len(items)-at == int(size) {
			upper = items[len(items)-1].position
			items = items[:len(items)-1]
		}
		if at == int(size) {
			lower = items[0].position
			items = items[1:]
			at--
		}
		// Leave both bounds intact and reserve the slot for the incoming row.
		stride := (upper - lower) / (int64(len(items)) + 2)
		if stride > 0 {
			ids := make([]string, 0, len(items))
			positions := make([]int64, 0, len(items))
			for i, item := range items {
				j := i + 1
				if i >= at {
					j++
				}
				next := lower + int64(j)*stride
				if next != item.position {
					ids = append(ids, item.id)
					positions = append(positions, next)
				}
			}
			if err := q.StudioDeferOrderConstraints(ctx); err != nil {
				return 0, err
			}
			return lower + int64(at+1)*stride, scope.writeRanks(ctx, q, ids, positions)
		}
		if size > math.MaxInt32/2 {
			return 0, ErrInvalidInput
		}
	}
}

// The anchor is on the right of the new gap. A move toward the end of the
// list leaves the anchor on the same side of the moving item.
func crossedPositions(current int64, pivot *int64) (first, last int64) {
	if pivot == nil {
		return current, math.MaxInt64
	}
	if *pivot > current {
		return current, *pivot - 1
	}
	return *pivot, current
}
