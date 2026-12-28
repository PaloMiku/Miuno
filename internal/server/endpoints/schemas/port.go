/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package schemas

import "github.com/PaloMiku/miuno/internal/server/api"

// registerPortComponents adds the shapes of the entities that only this port
// has.
//
// The upstream backend has no market and no status of an account, so their
// names are the names of the port and the shapes are written here rather than
// read from the upstream contract.
func registerPortComponents(r *api.Registry) {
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
	r.RegisterComponent("UpdaterPublicKey", api.Object(map[string]api.Schema{
		"id":        api.String(),
		"algorithm": api.String(),
	}, "id", "algorithm"))

	r.RegisterComponent("UpdaterService", api.Object(map[string]api.Schema{
		"version":       api.String(),
		"protocol":      api.String(),
		"channel":       api.String(),
		"releaseSource": api.String(),
		"publicKeys":    api.ArrayOf(api.Ref("UpdaterPublicKey")),
		"capabilities":  api.ArrayOf(api.String()),
	}, "version", "protocol", "channel", "releaseSource", "publicKeys", "capabilities"))

	r.RegisterComponent("UpdaterRelease", api.Object(map[string]api.Schema{
		"version":                     api.String(),
		"channel":                     api.String(),
		"packageUrl":                  api.String(),
		"sha256":                      api.String(),
		"size":                        api.Integer(),
		"minSupportedVersion":         api.String(),
		"migrationRollbackCompatible": api.Boolean(),
		"releaseNotes":                api.String(),
	}, "version", "channel", "packageUrl", "sha256", "size", "minSupportedVersion", "migrationRollbackCompatible", "releaseNotes"))

	r.RegisterComponent("UpdaterCheckResult", api.Object(map[string]api.Schema{
		"currentVersion":  api.String(),
		"enabled":         api.Boolean(),
		"status":          api.String().WithEnum("not_configured", "not_installed", "ready", "incompatible", "check_failed"),
		"channel":         api.String(),
		"releaseSource":   api.String(),
		"checkedAt":       api.String().WithNullable(),
		"signatureValid":  api.Boolean().WithNullable(),
		"updateAvailable": api.Boolean(),
		"release":         api.Ref("UpdaterRelease").WithNullable(),
		"releases":        api.ArrayOf(api.Ref("UpdaterRelease")),
		"errorCode":       api.String().WithNullable(),
		"errorMessage":    api.String().WithNullable(),
	}, "currentVersion", "enabled", "status", "channel", "releaseSource", "checkedAt", "signatureValid", "updateAvailable", "release", "releases", "errorCode", "errorMessage"))

	r.RegisterComponent("UpdaterTask", api.Object(map[string]api.Schema{
		"id":                   api.String(),
		"kind":                 api.String().WithEnum("upgrade", "rollback"),
		"state":                api.String().WithEnum("pending", "preparing", "backing_up", "downloading", "verifying", "migrating", "switching", "verifying_health", "succeeded", "failed", "rolled_back"),
		"fromVersion":          api.String(),
		"toVersion":            api.String(),
		"channel":              api.String(),
		"operatorId":           api.String(),
		"manifestSha256":       api.String(),
		"packageSha256":        api.String(),
		"backupPath":           api.String().WithNullable(),
		"errorCode":            api.String().WithNullable(),
		"createdAt":            api.String(),
		"updatedAt":            api.String(),
		"startedAt":            api.String().WithNullable(),
		"finishedAt":           api.String().WithNullable(),
		"recoveryInstructions": api.String(),
	}, "id", "kind", "state", "fromVersion", "toVersion", "channel", "operatorId", "manifestSha256", "packageSha256", "backupPath", "errorCode", "createdAt", "updatedAt", "startedAt", "finishedAt"))
	r.RegisterComponent("UpdaterAudit", api.Object(map[string]api.Schema{
		"id":          api.Integer(),
		"taskId":      api.String(),
		"actorUserId": api.String().WithNullable(),
		"action":      api.String(),
		"fromState":   api.String(),
		"toState":     api.String(),
		"errorCode":   api.String().WithNullable(),
		"detail":      api.Any(),
		"createdAt":   api.String(),
	}, "id", "taskId", "actorUserId", "action", "fromState", "toState", "errorCode", "detail", "createdAt"))

}

// portResponses holds the answers of the endpoints that only this port has.
func portResponses() map[string]*api.Response {
	noBody := api.NoBody()

	return map[string]*api.Response{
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

		"miuno/avatar-decoration/import-zip": api.JSON(api.Object(map[string]api.Schema{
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
			"warnings": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileName": api.String(),
				"name":     api.String(),
				"reason":   api.String(),
			}, "fileName", "name", "reason")),
		}, "imported", "replaced", "skipped", "failed", "total", "errors", "warnings")),
		"miuno/avatar-decoration/export": api.JSON(api.Object(map[string]api.Schema{
			"fileId":   api.String(),
			"url":      api.String(),
			"name":     api.String(),
			"exported": api.Integer(),
			"missing":  api.Integer(),
			"failures": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileName": api.String(),
				"name":     api.String(),
				"reason":   api.String(),
			}, "fileName", "name", "reason")),
		}, "fileId", "url", "name", "exported", "missing", "failures")),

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
			"warnings": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileName": api.String(),
				"name":     api.String(),
				"reason":   api.String(),
			}, "fileName", "name", "reason")),
		}, "imported", "replaced", "skipped", "failed", "total", "errors", "warnings")),
		"miuno/emoji/export": api.JSON(api.Object(map[string]api.Schema{
			"fileId":   api.String(),
			"url":      api.String(),
			"name":     api.String(),
			"exported": api.Integer(),
			"missing":  api.Integer(),
			"failures": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileName": api.String(),
				"name":     api.String(),
				"reason":   api.String(),
			}, "fileName", "name", "reason")),
		}, "fileId", "url", "name", "exported", "missing", "failures")),

		"miuno/oauth/providers": api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"id":   api.String(),
			"name": api.String(),
			"type": api.String(),
		}, "id", "name", "type"))),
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
		"miuno/mcp/oauth/authorization": api.JSON(api.Object(map[string]api.Schema{
			"clientName":  api.String(),
			"redirectUri": api.String(),
			"scopes":      api.ArrayOf(api.String()),
			"permissions": api.ArrayOf(api.String()),
			"resource":    api.String(),
			"expiresAt":   api.String().WithFormat("date-time"),
		}, "clientName", "redirectUri", "scopes", "permissions", "resource", "expiresAt")),
		"miuno/mcp/oauth/approve": api.JSON(api.Object(map[string]api.Schema{
			"redirectUrl": api.String(),
		}, "redirectUrl")),
		"miuno/mcp/oauth/deny": api.JSON(api.Object(map[string]api.Schema{
			"redirectUrl": api.String(),
		}, "redirectUrl")),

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

		"admin/updater/status": api.JSON(api.Object(map[string]api.Schema{
			"currentVersion": api.String(),
			"enabled":        api.Boolean(),
			"status":         api.String().WithEnum("not_configured", "not_installed", "ready", "incompatible"),
			"channel":        api.String(),
			"releaseSource":  api.String(),
			"publicKeyCount": api.Integer(),
			"updater":        api.Ref("UpdaterService").WithNullable(),
			"recentTasks":    api.ArrayOf(api.Ref("UpdaterTask")),
		}, "currentVersion", "enabled", "status", "channel", "releaseSource", "publicKeyCount", "updater", "recentTasks")),
		"admin/updater/check":       api.JSON(api.Ref("UpdaterCheckResult")),
		"admin/updater/create-task": api.JSON(api.Ref("UpdaterTask")),
		"admin/updater/task": api.JSON(api.Object(map[string]api.Schema{
			"task":  api.Ref("UpdaterTask"),
			"audit": api.ArrayOf(api.Ref("UpdaterAudit")),
		}, "task", "audit")),
		"admin/updater/releases": api.JSON(api.Object(map[string]api.Schema{
			"status":   api.String().WithEnum("not_configured", "not_installed", "ready", "incompatible"),
			"channel":  api.String(),
			"releases": api.ArrayOf(api.Ref("UpdaterRelease")),
		}, "status", "channel", "releases")),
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
	}
}
