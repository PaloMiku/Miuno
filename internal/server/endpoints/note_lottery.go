/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func notesLotteriesShow(ctx context.Context, req *api.Request) (any, error) {
	lottery, me, err := readLottery(ctx, req)
	if err != nil {
		return nil, err
	}
	count, err := req.Deps.NoteLotteries.ParticipantCount(ctx, lottery.ID)
	if err != nil {
		return nil, err
	}
	if lottery.State == notelottery.StateFrozen || lottery.State == notelottery.StateDrawn {
		participants, err := req.Deps.NoteLotteries.Participants(ctx, lottery.ID)
		if err != nil {
			return nil, err
		}
		count = int64(len(participants))
	}
	view := lotteryView(lottery, count)
	if me != nil {
		participant, err := req.Deps.NoteLotteries.Participation(ctx, lottery.ID, me.ID)
		if err != nil {
			return nil, err
		}
		view["myParticipation"] = participant != nil && participant.State == "joined"
	}
	if lottery.State == notelottery.StateDrawn {
		winners, err := req.Deps.NoteLotteries.Winners(ctx, lottery.ID)
		if err != nil {
			return nil, err
		}
		winnerIDs := make([]string, len(winners))
		for i, winner := range winners {
			winnerIDs[i] = winner.UserID
		}
		view["winnerIds"] = winnerIDs
		view["proof"] = json.RawMessage(lottery.Proof)
	}
	return view, nil
}

func notesLotteriesJoin(ctx context.Context, req *api.Request) (any, error) {
	lottery, me, err := readLottery(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}
	credential, err := req.Deps.NoteLotteries.JoinWithCredential(ctx, lottery.ID, me.ID, time.Time{})
	if err != nil {
		return nil, noteLotteryError(err)
	}
	return map[string]any{"joined": true, "credential": credential}, nil
}

func notesLotteriesLeave(ctx context.Context, req *api.Request) (any, error) {
	lottery, me, err := readLottery(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}
	if err := req.Deps.NoteLotteries.Leave(ctx, lottery.ID, me.ID, time.Time{}); err != nil {
		return nil, noteLotteryError(err)
	}
	return map[string]any{"left": true}, nil
}

func notesLotteriesMyParticipation(ctx context.Context, req *api.Request) (any, error) {
	lottery, me, err := readLottery(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}
	participant, err := req.Deps.NoteLotteries.Participation(ctx, lottery.ID, me.ID)
	if err != nil {
		return nil, err
	}
	if participant == nil {
		return map[string]any{"participated": false}, nil
	}
	return map[string]any{
		"participated": true,
		"state":        participant.State,
		"joinedAt":     participant.JoinedAt.Time.UTC().Format(time.RFC3339Nano),
		"withdrawnAt":  nullableTime(participant.WithdrawnAt),
		"credential":   participant.Credential,
	}, nil
}

func notesLotteriesParticipants(ctx context.Context, req *api.Request) (any, error) {
	lottery, _, err := readLottery(ctx, req)
	if err != nil {
		return nil, err
	}
	participants := []map[string]any{}
	events := []map[string]any{}
	if lottery.State == notelottery.StateFrozen || lottery.State == notelottery.StateDrawn {
		snapshot, err := req.Deps.NoteLotteries.Participants(ctx, lottery.ID)
		if err != nil {
			return nil, err
		}
		participants = make([]map[string]any, len(snapshot))
		for i, entry := range snapshot {
			participants[i] = map[string]any{"userId": entry.UserID, "position": entry.Position}
		}
		audit, err := req.Deps.NoteLotteries.Audit(ctx, lottery.ID)
		if err != nil {
			return nil, err
		}
		events = make([]map[string]any, len(audit))
		for i, event := range audit {
			var payload any
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return nil, err
			}
			events[i] = map[string]any{
				"id":        event.ID,
				"actorId":   event.ActorID,
				"action":    event.Action,
				"payload":   payload,
				"createdAt": event.CreatedAt.Time.UTC().Format(time.RFC3339Nano),
			}
		}
	}
	return map[string]any{"participants": participants, "audit": events}, nil
}

func notesLotteriesCancel(ctx context.Context, req *api.Request) (any, error) {
	lottery, me, err := readLottery(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}
	if err := req.Deps.NoteLotteries.Cancel(ctx, lottery.ID, me.ID, time.Time{}); err != nil {
		return nil, noteLotteryError(err)
	}
	return map[string]any{"cancelled": true}, nil
}

func readLottery(ctx context.Context, req *api.Request) (*sqlc.NoteLottery, *sqlc.User, error) {
	lotteryID, ok := req.Params.String("lotteryId")
	if !ok || !idPattern.MatchString(lotteryID) {
		return nil, nil, apierr.NewInvalidParam()
	}
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	lottery, err := req.Deps.NoteLotteries.Read(ctx, lotteryID)
	if err != nil {
		return nil, nil, err
	}
	if lottery == nil {
		return nil, nil, noSuchLottery()
	}
	if lottery.NoteID == nil {
		if lottery.State == notelottery.StateOpen {
			return nil, nil, noSuchLottery()
		}
		return lottery, me, nil
	}

	n, err := req.Deps.Notes.FindByID(ctx, *lottery.NoteID)
	if err != nil {
		return nil, nil, err
	}
	if n == nil || n.Visibility != "public" {
		return nil, nil, noSuchLottery()
	}
	author, err := req.Deps.Notes.Users().FindByID(ctx, n.UserID)
	if err != nil {
		return nil, nil, err
	}
	if author != nil && author.RequireSigninToViewContents && me == nil {
		return nil, nil, newNoteError("Content restricted by user. Please sign in to view.", "CONTENT_RESTRICTED_BY_USER", errIDContentRestrictedByUser)
	}
	if me != nil {
		blockers, err := req.Deps.UserReactions.Blockers(ctx, me.ID)
		if err != nil {
			return nil, nil, err
		}
		if notequery.IsUserRelated(n, blockers, false) {
			return nil, nil, noSuchLottery()
		}
	} else {
		instance, err := req.Deps.Meta.Instance(ctx)
		if err != nil {
			return nil, nil, err
		}
		if !notequery.VisitorMayRead(instance.UGCVisibilityForVisitor, n) {
			return nil, nil, newNoteError("Content restricted by server settings. Please sign in to view.", "CONTENT_RESTRICTED_BY_SERVER", errIDContentRestrictedByServer)
		}
	}
	return lottery, me, nil
}

func lotteryView(lottery *sqlc.NoteLottery, participants int64) map[string]any {
	return map[string]any{
		"id":               lottery.ID,
		"noteId":           lottery.NoteID,
		"state":            lottery.State,
		"winnerCount":      lottery.WinnerCount,
		"endsAt":           lottery.EndsAt.Time.UTC().Format(time.RFC3339Nano),
		"participantCount": participants,
		"beaconRound":      lottery.BeaconRound,
		"seedCommit":       lottery.SeedCommit,
		"frozenAt":         nullableTime(lottery.FrozenAt),
		"drawnAt":          nullableTime(lottery.DrawnAt),
		"cancelledAt":      nullableTime(lottery.CancelledAt),
		"participantsHash": lottery.ParticipantsHash,
	}
}

func nullableTime(value pgtype.Timestamptz) any {
	if !value.Valid {
		return nil
	}
	return value.Time.UTC().Format(time.RFC3339Nano)
}

func noteLotteryError(err error) error {
	switch {
	case errors.Is(err, notelottery.ErrNoSuchLottery):
		return noSuchLottery()
	case errors.Is(err, notelottery.ErrNotOpen):
		return lotteryError("This lottery is closed.", "LOTTERY_NOT_OPEN", http.StatusBadRequest)
	case errors.Is(err, notelottery.ErrLotteryDisabled):
		return lotteryError("Note lotteries are disabled by this instance.", "LOTTERY_DISABLED", http.StatusForbidden)
	case errors.Is(err, notelottery.ErrNoteNotOwned):
		return lotteryError("You cannot manage this lottery.", "LOTTERY_NOT_OWNED", http.StatusForbidden)
	case errors.Is(err, notelottery.ErrNotParticipating):
		return lotteryError("You are not participating in this lottery.", "LOTTERY_NOT_PARTICIPATING", http.StatusBadRequest)
	case errors.Is(err, notelottery.ErrInvalidCancellationReason):
		return lotteryError("A cancellation reason of at most 500 characters is required.", "INVALID_CANCELLATION_REASON", http.StatusBadRequest)
	case errors.Is(err, notelottery.ErrInvalidLottery), errors.Is(err, note.ErrInvalidLotteryNote):
		return lotteryError("The lottery settings are invalid.", "INVALID_LOTTERY", http.StatusBadRequest)
	default:
		return err
	}
}

func noSuchLottery() error {
	return lotteryError("No such lottery.", "NO_SUCH_LOTTERY", http.StatusNotFound)
}

func lotteryError(message, code string, status int) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             "07f0f26e-54f5-4711-a798-43bd3b956bea",
		Kind:           apierr.KindClient,
		HTTPStatusCode: status,
	}
}
