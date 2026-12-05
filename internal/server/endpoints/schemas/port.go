/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package schemas

import "github.com/PaloMiku/miuno/internal/server/api"

// registerPortComponents adds the shapes of the entities that only this port
// has.
//
// The upstream backend has no market, no ticket and no status of an account,
// so their names are the names of the port and the shapes are written here
// rather than read from the upstream contract.
func registerPortComponents(r *api.Registry) {
	r.RegisterComponent("NoteLotteryProof", api.Object(map[string]api.Schema{
		"protocolVersion":  api.String(),
		"lotteryId":        api.String(),
		"noteId":           api.String(),
		"winnerCount":      api.Integer(),
		"endsAt":           api.String().WithFormat("date-time"),
		"frozenAt":         api.String().WithFormat("date-time"),
		"participantIds":   api.ArrayOf(api.String()),
		"participantsHash": api.String(),
		"seed":             api.String(),
		"seedCommit":       api.String(),
		"chainHash":        api.String(),
		"round":            api.Integer(),
		"signature":        api.String(),
		"randomness":       api.String(),
		"winners":          api.ArrayOf(api.String()),
	}, "protocolVersion", "lotteryId", "noteId", "winnerCount", "endsAt", "frozenAt", "participantIds", "participantsHash", "seed", "seedCommit", "chainHash", "round", "signature", "randomness", "winners"))

	r.RegisterComponent("NoteLottery", api.Object(map[string]api.Schema{
		"id":               api.String(),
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
		"proof":            api.Ref("NoteLotteryProof"),
		"myParticipation":  api.Boolean(),
	}, "id", "state", "winnerCount", "endsAt", "participantCount"))

	r.RegisterComponent("MarketItem", api.Object(map[string]api.Schema{
		"id":            api.String(),
		"userId":        api.String(),
		"kind":          api.String(),
		"slug":          api.String(),
		"name":          api.String(),
		"description":   api.String(),
		"createdAt":     api.Integer(),
		"updatedAt":     api.Integer(),
		"state":         api.String(),
		"downloads":     api.Integer(),
		"sha256":        api.String(),
		"size":          api.Integer(),
		"likeCount":     api.Integer(),
		"favoriteCount": api.Integer(),
		"sourceUrl":     api.String(),
		"coverUrl":      api.String(),
		"images":        api.ArrayOf(api.String()),
		"preview":       api.ObjectMap(api.String()).WithNullable(),
		"hasCSS":        api.Boolean(),
		"publisher": api.Object(map[string]api.Schema{
			"id":       api.String(),
			"username": api.String(),
			"name":     api.String().WithNullable(),
		}, "id", "username", "name"),
	}, "id", "userId", "kind", "slug", "name", "description", "createdAt",
		"updatedAt", "state", "downloads", "sha256", "size", "likeCount",
		"favoriteCount", "sourceUrl", "coverUrl", "images", "preview", "hasCSS"))

	r.RegisterComponent("Ticket", api.Object(map[string]api.Schema{
		"id":        api.String(),
		"userId":    api.String(),
		"title":     api.String(),
		"category":  api.String(),
		"priority":  api.String(),
		"state":     api.String(),
		"createdAt": api.String().WithFormat("date-time"),
		"updatedAt": api.String().WithFormat("date-time"),
	}, "id", "userId", "title", "category", "priority", "state", "createdAt", "updatedAt"))

	r.RegisterComponent("TicketUser", api.Object(map[string]api.Schema{
		"id":        api.String(),
		"username":  api.String(),
		"name":      api.String().WithNullable(),
		"avatarUrl": api.String().WithNullable(),
	}, "id", "username", "name", "avatarUrl"))

	r.RegisterComponent("TicketMessage", api.Object(map[string]api.Schema{
		"id":        api.String(),
		"ticketId":  api.String(),
		"userId":    api.String(),
		"isStaff":   api.Boolean(),
		"body":      api.String(),
		"createdAt": api.String().WithFormat("date-time"),
		"user":      api.Ref("TicketUser").WithNullable(),
	}, "id", "ticketId", "userId", "isStaff", "body", "createdAt", "user"))

	r.RegisterComponent("TicketAttachment", api.Object(map[string]api.Schema{
		"id":        api.String(),
		"ticketId":  api.String(),
		"fileId":    api.String(),
		"userId":    api.String(),
		"createdAt": api.String().WithFormat("date-time"),
	}, "id", "ticketId", "fileId", "userId", "createdAt"))

	r.RegisterComponent("UserStatus", api.Object(map[string]api.Schema{
		"emoji":     api.String().WithNullable(),
		"text":      api.String().WithNullable(),
		"expiresAt": api.String().WithFormat("date-time").WithNullable(),
		"presence":  api.String(),
	}, "presence"))

	r.RegisterComponent("SignupApproval", api.Object(map[string]api.Schema{
		"id":        api.String(),
		"username":  api.String(),
		"email":     api.String(),
		"reason":    api.String(),
		"createdAt": api.String().WithFormat("date-time"),
	}, "id", "username", "email", "reason", "createdAt"))

	r.RegisterComponent("NoteRevision", api.Object(map[string]api.Schema{
		"id":        api.String(),
		"text":      api.String().WithNullable(),
		"cw":        api.String().WithNullable(),
		"fileIds":   api.ArrayOf(api.String()),
		"files":     api.ArrayOf(api.Ref("DriveFile")),
		"updatedAt": api.String(),
	}, "id", "text", "cw", "fileIds", "files", "updatedAt"))

	r.RegisterComponent("BlogAuthor", api.Object(map[string]api.Schema{
		"id":          api.String(),
		"username":    api.String(),
		"name":        api.String().WithNullable(),
		"host":        api.String().WithNullable(),
		"avatarUrl":   api.String().WithNullable(),
		"description": api.String().WithNullable(),
	}, "id", "username", "name", "host", "avatarUrl", "description"))

	r.RegisterComponent("BlogPost", api.Object(map[string]api.Schema{
		"id":             api.String(),
		"userId":         api.String(),
		"slug":           api.String(),
		"title":          api.String(),
		"summary":        api.String(),
		"content":        api.String().WithNullable(),
		"coverUrl":       api.String().WithNullable(),
		"remoteUrl":      api.String().WithNullable(),
		"visibility":     api.String(),
		"state":          api.String(),
		"tags":           api.ArrayOf(api.String()),
		"pinned":         api.Boolean(),
		"readingMinutes": api.Integer(),
		"version":        api.Integer(),
		"publishedAt":    api.String().WithNullable(),
		"createdAt":      api.String(),
		"updatedAt":      api.String(),
		"author":         api.Ref("BlogAuthor"),
	}, "id", "userId", "slug", "title", "summary", "coverUrl", "remoteUrl",
		"visibility", "state", "tags", "pinned", "readingMinutes",
		"version", "publishedAt", "createdAt", "updatedAt", "author"))

	r.RegisterComponent("BlogTag", api.Object(map[string]api.Schema{
		"tag":   api.String(),
		"count": api.Integer(),
	}, "tag", "count"))

	r.RegisterComponent("BlogPage", api.Object(map[string]api.Schema{
		"posts":   api.ArrayOf(api.Ref("BlogPost")),
		"hasMore": api.Boolean(),
	}, "posts", "hasMore"))

	r.RegisterComponent("BlogPostPage", api.Object(map[string]api.Schema{
		"posts": api.ArrayOf(api.Ref("BlogPost")),
	}, "posts"))

	r.RegisterComponent("BlogAuthorSpace", api.Object(map[string]api.Schema{
		"user":       api.Ref("BlogAuthor"),
		"postCount":  api.Integer(),
		"pinnedPost": api.Ref("BlogPost").WithNullable(),
	}, "user", "postCount", "pinnedPost"))
}

// portResponses holds the answers of the endpoints that only this port has.
func portResponses() map[string]*api.Response {
	noBody := api.NoBody()

	return map[string]*api.Response{
		"miuno/discovery/notes": api.JSON(api.ArrayOf(api.Ref("Note"))),

		"miuno/market/publish": api.JSON(api.Ref("MarketItem")),
		"miuno/market/list": api.JSON(api.Object(map[string]api.Schema{
			"items": api.ArrayOf(api.Ref("MarketItem")),
			"total": api.Integer(),
		}, "items", "total")),
		"miuno/market/download": api.JSON(api.Object(map[string]api.Schema{
			"body":   api.String(),
			"css":    api.String(),
			"sha256": api.String(),
		}, "body", "css", "sha256")),
		"miuno/market/remove":   noBody,
		"miuno/market/moderate": noBody,
		"miuno/market/like": api.JSON(api.Object(map[string]api.Schema{
			"on":    api.Boolean(),
			"count": api.Integer(),
		}, "on", "count")),
		"miuno/market/favorite": api.JSON(api.Object(map[string]api.Schema{
			"on":    api.Boolean(),
			"count": api.Integer(),
		}, "on", "count")),

		"miuno/emoji/import-zip": api.JSON(api.Object(map[string]api.Schema{
			"imported": api.Integer(),
			"replaced": api.Integer(),
			"skipped":  api.Integer(),
			"failed":   api.Integer(),
			"total":    api.Integer(),
			"errors": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileName": api.String(),
				"name":     api.String(),
				"reason":   api.String(),
			}, "fileName", "name", "reason")),
		}, "imported", "replaced", "skipped", "failed", "total", "errors")),
		"miuno/emoji/export": api.JSON(api.Object(map[string]api.Schema{
			"fileId":   api.String(),
			"url":      api.String(),
			"name":     api.String(),
			"exported": api.Integer(),
			"missing":  api.Integer(),
		}, "fileId", "url", "name", "exported", "missing")),

		"miuno/oauth/url": api.JSON(api.Object(map[string]api.Schema{
			"url": api.String(),
		}, "url")),
		"miuno/oauth/bindings": api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"id":        api.String(),
			"provider":  api.String(),
			"username":  api.String(),
			"createdAt": api.String().WithFormat("date-time"),
		}, "id", "provider", "username", "createdAt"))),
		"miuno/oauth/unbind": api.JSON(api.Object(nil)),

		"miuno/ticket/create": api.JSON(api.Object(map[string]api.Schema{
			"ticket": api.Ref("Ticket"),
		}, "ticket")),
		"miuno/ticket/list": api.JSON(api.Object(map[string]api.Schema{
			"tickets": api.ArrayOf(api.Ref("Ticket")),
		}, "tickets")),
		"miuno/ticket/show": api.JSON(api.Object(map[string]api.Schema{
			"ticket":      api.Ref("Ticket"),
			"messages":    api.ArrayOf(api.Ref("TicketMessage")),
			"attachments": api.ArrayOf(api.Ref("TicketAttachment")),
		}, "ticket", "messages", "attachments")),
		"miuno/ticket/reply": api.JSON(api.Object(map[string]api.Schema{
			"messages": api.ArrayOf(api.Ref("TicketMessage")),
		}, "messages")),
		"miuno/ticket/close": api.JSON(api.Object(map[string]api.Schema{
			"ticket": api.Ref("Ticket"),
		}, "ticket")),
		"miuno/ticket/priority": api.JSON(api.Object(map[string]api.Schema{
			"ticket": api.Ref("Ticket"),
		}, "ticket")),
		"miuno/ticket/attach": api.JSON(api.Object(map[string]api.Schema{
			"attachments": api.ArrayOf(api.Ref("TicketAttachment")),
		}, "attachments")),
		"miuno/ticket/detach": api.JSON(api.Object(map[string]api.Schema{
			"attachments": api.ArrayOf(api.Ref("TicketAttachment")),
		}, "attachments")),
		"miuno/ticket/delete": noBody,

		"miuno/i/update-status": api.JSON(api.Object(map[string]api.Schema{
			"status":  api.Ref("UserStatus"),
			"cleared": api.Boolean(),
		})),

		"admin/signup-approval/list": api.JSON(api.ArrayOf(api.Ref("SignupApproval"))),
		"admin/signup-approval/approve": api.JSON(api.Object(map[string]api.Schema{
			"succeeded": api.ArrayOf(api.String()),
			"failed": api.ArrayOf(api.Object(map[string]api.Schema{
				"id":    api.String(),
				"error": api.String(),
			}, "id", "error")),
		}, "succeeded", "failed")),
		"admin/signup-approval/reject": api.JSON(api.Object(map[string]api.Schema{
			"succeeded": api.ArrayOf(api.String()),
			"failed": api.ArrayOf(api.Object(map[string]api.Schema{
				"id":    api.String(),
				"error": api.String(),
			}, "id", "error")),
		}, "succeeded", "failed")),

		"admin/federation/list-gone-suspended": api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"host":            api.String(),
			"suspensionState": api.String(),
		}, "host", "suspensionState"))),
		"admin/federation/unsuspend-gone": noBody,

		"federation/instances": api.JSON(api.ArrayOf(api.Ref("FederationInstance"))),

		"channels/members": api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"user": api.Ref("UserLite"),
			"role": api.String(),
		}, "user", "role"))),
		"channels/member/update": noBody,
		"channels/member/remove": noBody,
		"channels/thread/close": api.JSON(api.Object(map[string]api.Schema{
			"noteId":   api.String(),
			"isClosed": api.Boolean(),
		}, "noteId", "isClosed")),
		"channels/thread/answer": api.JSON(api.Object(map[string]api.Schema{
			"noteId":           api.String(),
			"acceptedAnswerId": api.String().WithNullable(),
		}, "noteId", "acceptedAnswerId")),

		"notes/edit":      noBody,
		"notes/revisions": api.JSON(api.ArrayOf(api.Ref("NoteRevision"))),

		"reset-db": noBody,

		// The signup answers the account it made, beside the token of it,
		// and answers nothing while the signup waits for a mail or for the
		// approval of a moderator.
		"signup": api.OptionalJSON(api.Any().WithAllOf(
			api.Ref("MeDetailed"),
			api.Object(map[string]api.Schema{"token": api.String()}, "token"),
		)),
		"signin-flow": api.JSON(api.Object(map[string]api.Schema{
			"finished":    api.Boolean(),
			"next":        api.Any().WithNullable(),
			"authRequest": api.Any(),
			"id":          api.String(),
			"i":           api.String(),
		}, "finished")),
		"signin-with-passkey": api.JSON(api.Object(map[string]api.Schema{
			"option":  api.Any(),
			"context": api.String(),
			"signinResponse": api.Object(map[string]api.Schema{
				"finished": api.Boolean(),
				"id":       api.String(),
				"i":        api.String(),
			}, "finished", "id", "i"),
		})),
		"signup-pending": api.JSON(api.Object(map[string]api.Schema{
			"finished": api.Boolean(),
			"id":       api.String(),
			"i":        api.String(),
		}, "finished", "id", "i")),

		"miuno/blog/post/create":    api.JSON(api.Ref("BlogPost")),
		"miuno/blog/post/update":    api.JSON(api.Ref("BlogPost")),
		"miuno/blog/post/delete":    noBody,
		"miuno/blog/post/show":      api.JSON(api.Ref("BlogPost")),
		"miuno/blog/post/list":      api.JSON(api.Ref("BlogPage")),
		"miuno/blog/post/mine":      api.JSON(api.Ref("BlogPostPage")),
		"miuno/blog/post/publish":   api.JSON(api.Ref("BlogPost")),
		"miuno/blog/post/unpublish": api.JSON(api.Ref("BlogPost")),
		"miuno/blog/post/archive":   api.JSON(api.Ref("BlogPost")),
		"miuno/blog/post/pin":       api.JSON(api.Ref("BlogPost")),
		"miuno/blog/author":         api.JSON(api.Ref("BlogAuthorSpace")),
		"miuno/blog/tags":           api.JSON(api.ArrayOf(api.Ref("BlogTag"))),
	}
}
