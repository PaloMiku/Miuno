/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func adminNoteLotteriesList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}
	state, _ := req.Params.String("state")
	switch state {
	case "", notelottery.StateOpen, notelottery.StateFrozen, notelottery.StateDrawn, notelottery.StateCancelled:
	default:
		return nil, apierr.NewInvalidParam()
	}
	limit := 50
	if req.Params.Has("limit") {
		value, ok := req.Params.Int("limit")
		if !ok || value < 1 || value > 100 {
			return nil, apierr.NewInvalidParam()
		}
		limit = value
	}
	beforeID := ""
	if req.Params.Has("beforeId") {
		value, ok := req.Params.String("beforeId")
		if !ok || !idPattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		beforeID = value
	}
	rows, err := req.Deps.NoteLotteries.AdminList(ctx, state, beforeID, int32(limit+1))
	if err != nil {
		return nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		lottery := &sqlc.NoteLottery{
			ID:               row.ID,
			NoteID:           row.NoteID,
			OwnerID:          row.OwnerID,
			State:            row.State,
			WinnerCount:      row.WinnerCount,
			EndsAt:           row.EndsAt,
			FrozenAt:         row.FrozenAt,
			DrawnAt:          row.DrawnAt,
			CancelledAt:      row.CancelledAt,
			BeaconRound:      row.BeaconRound,
			SeedCommit:       row.SeedCommit,
			ParticipantsHash: row.ParticipantsHash,
		}
		item := lotteryView(lottery, row.ParticipantCount)
		item["ownerId"] = row.OwnerID
		item["createdAt"] = row.CreatedAt.Time.UTC().Format(time.RFC3339Nano)
		items = append(items, item)
	}
	var nextCursor any
	if hasMore && len(rows) > 0 {
		nextCursor = rows[len(rows)-1].ID
	}
	return map[string]any{"items": items, "nextCursor": nextCursor}, nil
}

func adminNoteLotteriesCancel(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}
	lotteryID, err := requiredIDParam(req.Params, "lotteryId")
	if err != nil {
		return nil, err
	}
	reason, err := requiredStringParam(req.Params, "reason")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.NoteLotteries.CancelForModeration(ctx, lotteryID, me.ID, reason, time.Time{}); err != nil {
		return nil, noteLotteryError(err)
	}
	return map[string]any{"cancelled": true}, nil
}
