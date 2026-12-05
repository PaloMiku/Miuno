/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

func registerNoteLotteries(r *api.Registry) {
	adminListItem := lotterySummarySchema()
	adminListItem.Properties["ownerId"] = api.String().WithNullable()
	adminListItem.Properties["createdAt"] = api.String().WithFormat("date-time")
	r.Register(api.Spec{
		Name:              "admin/notes/lotteries/list",
		Tags:              []string{"admin", "notes", "lotteries"},
		AppPermission:     "read:admin:note-lottery",
		RequireCredential: true,
		RequireModerator:  true,
		AllowGet:          true,
		Description:       "List note lotteries for moderation.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"items":      api.ArrayOf(adminListItem),
			"nextCursor": api.String().WithNullable(),
		}, "items", "nextCursor")),
		Handler: adminNoteLotteriesList,
	})
	r.Register(api.Spec{
		Name:              "admin/notes/lotteries/cancel",
		Tags:              []string{"admin", "notes", "lotteries"},
		AppPermission:     "write:admin:note-lottery",
		RequireCredential: true,
		RequireAdmin:      true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 10},
		Description:       "Cancel an open note lottery before its participant list is frozen.",
		Response:          api.JSON(api.Object(map[string]api.Schema{"cancelled": api.Boolean()}, "cancelled")),
		Handler:           adminNoteLotteriesCancel,
	})
	r.Register(api.Spec{
		Name:        "notes/lotteries/show",
		Tags:        []string{"notes", "lotteries"},
		Description: "Show a lottery attached to a public note.",
		Response:    api.JSON(lotterySummarySchema()),
		Handler:     notesLotteriesShow,
	})
	r.Register(api.Spec{
		Name:        "notes/lotteries/participants",
		Tags:        []string{"notes", "lotteries"},
		Description: "Show the participant snapshot and audit after a lottery is frozen.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"participants": api.ArrayOf(api.Object(map[string]api.Schema{
				"userId":   api.String(),
				"position": api.Integer(),
			}, "userId", "position")),
			"audit": api.ArrayOf(api.Object(map[string]api.Schema{
				"id":        api.String(),
				"actorId":   api.String().WithNullable(),
				"action":    api.String(),
				"payload":   api.Any(),
				"createdAt": api.String().WithFormat("date-time"),
			}, "id", "actorId", "action", "payload", "createdAt")),
		}, "participants", "audit")),
		Handler: notesLotteriesParticipants,
	})
	r.Register(api.Spec{
		Name:              "notes/lotteries/my-participation",
		Tags:              []string{"notes", "lotteries"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the caller's private lottery participation credential.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"participated": api.Boolean(),
			"state":        api.EnumOf("joined", "withdrawn"),
			"joinedAt":     api.String().WithFormat("date-time"),
			"withdrawnAt":  api.String().WithFormat("date-time").WithNullable(),
			"credential":   api.String(),
		}, "participated")),
		Handler: notesLotteriesMyParticipation,
	})
	r.Register(api.Spec{
		Name:              "notes/lotteries/join",
		Tags:              []string{"notes", "lotteries"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Minute, Max: 10},
		Description:       "Join an open lottery and receive a private participation credential.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"joined":     api.Boolean(),
			"credential": api.String(),
		}, "joined", "credential")),
		Handler: notesLotteriesJoin,
	})
	r.Register(api.Spec{
		Name:              "notes/lotteries/leave",
		Tags:              []string{"notes", "lotteries"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Minute, Max: 10},
		Description:       "Withdraw from an open lottery.",
		Response:          api.JSON(api.Object(map[string]api.Schema{"left": api.Boolean()}, "left")),
		Handler:           notesLotteriesLeave,
	})
	r.Register(api.Spec{
		Name:              "notes/lotteries/cancel",
		Tags:              []string{"notes", "lotteries"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 5},
		Description:       "Cancel an open lottery owned by the caller before its deadline.",
		Response:          api.JSON(api.Object(map[string]api.Schema{"cancelled": api.Boolean()}, "cancelled")),
		Handler:           notesLotteriesCancel,
	})
}

func lotterySummarySchema() api.Schema {
	return api.Object(map[string]api.Schema{
		"id":               api.String(),
		"noteId":           api.String().WithNullable(),
		"state":            api.EnumOf("open", "frozen", "drawn", "cancelled"),
		"winnerCount":      api.Integer(),
		"endsAt":           api.String().WithFormat("date-time"),
		"participantCount": api.Integer(),
		"beaconRound":      api.Integer().WithNullable(),
		"seedCommit":       api.String().WithNullable(),
		"frozenAt":         api.String().WithFormat("date-time").WithNullable(),
		"drawnAt":          api.String().WithFormat("date-time").WithNullable(),
		"cancelledAt":      api.String().WithFormat("date-time").WithNullable(),
		"participantsHash": api.String().WithNullable(),
		"myParticipation":  api.Boolean(),
		"winnerIds":        api.ArrayOf(api.String()),
		"proof":            api.Ref("NoteLotteryProof"),
	}, "id", "noteId", "state", "winnerCount", "endsAt", "participantCount", "frozenAt", "drawnAt", "cancelledAt")
}
