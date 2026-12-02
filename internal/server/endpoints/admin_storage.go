/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func registerAdminStorage(r *api.Registry) {
	r.Register(api.Spec{
		Name: "admin/drive/storage-health", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/health"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "read:admin:drive", Description: "Check the selected Drive storage configuration and read access.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"backendId": api.String(), "kind": api.String(), "status": api.String(),
		})),
		Handler: adminStorageHealth,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-audit", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/audit"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "write:admin:drive", Description: "Review one page of historical Drive files and optionally bind verified local locations.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"items": api.ArrayOf(api.Object(map[string]api.Schema{"fileId": api.String(), "reason": api.String()})),
			"next":  api.String(), "backfilled": api.Integer(),
		})),
		Handler: adminStorageAudit,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-jobs", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/jobs"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "read:admin:drive", Description: "List storage journal entries of a selected state.",
		Response: api.JSON(api.ArrayOf(api.Object(map[string]api.Schema{
			"fileId": api.String(), "backendId": api.String(), "state": api.String(), "attempts": api.Integer(), "reason": api.String(),
		}))),
		Handler: adminStorageJobs,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-derivatives", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/derivatives"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "write:admin:drive", Description: "Review or rebuild the derivatives of published Drive files.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"items": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileId": api.String(), "status": api.String(), "repaired": api.Boolean(),
			})),
			"next": api.String(), "repaired": api.Integer(),
		})),
		Handler: adminStorageDerivatives,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-reconcile", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/reconcile"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "read:admin:drive", Description: "Report storage journal and object differences without writing.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"items": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileId": api.String(), "state": api.String(), "reason": api.String(),
			})),
			"next": api.String(),
			"duplicateKeys": api.ArrayOf(api.Object(map[string]api.Schema{
				"backendId": api.String(), "objectKey": api.String(), "uses": api.Integer(),
			})),
		})),
		Handler: adminStorageReconcile,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-cache", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/cache"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "read:admin:drive", Description: "Classify the remote Drive rows without removing any of them.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"items": api.ArrayOf(api.Object(map[string]api.Schema{
				"fileId": api.String(), "classification": api.String(), "action": api.String(),
			})),
			"next": api.String(),
		})),
		Handler: adminStorageCache,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-reclaim", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/reclaim"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "write:admin:drive", Description: "Recheck one retained object after the operator reviewed its references.",
		Response: api.JSON(api.Object(map[string]api.Schema{"requeued": api.Boolean()})),
		Handler:  adminStorageReclaim,
	})
}

func adminStorageHealth(ctx context.Context, req *api.Request) (any, error) {
	kind, err := requiredStringParam(req.Params, "kind")
	if err != nil || (kind != "local" && kind != "s3") {
		return nil, apierr.NewInvalidParam()
	}
	return driveService(req).CheckStorage(ctx, kind), nil
}

func adminStorageAudit(ctx context.Context, req *api.Request) (any, error) {
	after, limit, err := storagePage(req)
	if err != nil {
		return nil, err
	}
	var backfill bool
	if value, exists := req.Params["backfill"]; exists {
		var ok bool
		backfill, ok = value.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
	}
	return driveService(req).ReviewStorage(ctx, after, limit, backfill)
}

func adminStorageJobs(ctx context.Context, req *api.Request) (any, error) {
	after, limit, err := storagePage(req)
	if err != nil {
		return nil, err
	}
	state, err := requiredStringParam(req.Params, "state")
	if err != nil {
		return nil, err
	}
	switch state {
	case "writing", "ready", "retained", "pending", "quarantined", "failed", "deleted":
		return driveService(req).StorageJobs(ctx, state, after, limit)
	default:
		return nil, apierr.NewInvalidParam()
	}
}

func adminStorageDerivatives(ctx context.Context, req *api.Request) (any, error) {
	after, limit, err := storagePage(req)
	if err != nil {
		return nil, err
	}
	repair := false
	if value, exists := req.Params["repair"]; exists {
		var ok bool
		repair, ok = value.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
	}
	return driveService(req).ReviewDerivatives(ctx, after, limit, repair)
}

func adminStorageReconcile(ctx context.Context, req *api.Request) (any, error) {
	after, limit, err := storagePage(req)
	if err != nil {
		return nil, err
	}
	return driveService(req).ReconcileStorage(ctx, after, limit)
}

func adminStorageCache(ctx context.Context, req *api.Request) (any, error) {
	after, limit, err := storagePage(req)
	if err != nil {
		return nil, err
	}
	return driveService(req).ReviewCache(ctx, after, limit)
}

func adminStorageReclaim(ctx context.Context, req *api.Request) (any, error) {
	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}
	var reason *string
	if value, exists := req.Params["reason"]; exists {
		text, ok := value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		reason = &text
	}
	requeued, err := driveService(req).RequeueRetained(ctx, fileID, reason)
	if err != nil {
		return nil, err
	}
	return map[string]any{"requeued": requeued}, nil
}

func storagePage(req *api.Request) (string, int32, error) {
	after := ""
	if value, exists := req.Params["after"]; exists {
		var ok bool
		after, ok = value.(string)
		if !ok || len(after) > 32 {
			return "", 0, apierr.NewInvalidParam()
		}
	}
	limit := 20
	if _, exists := req.Params["limit"]; exists {
		var err error
		limit, err = requiredIntParam(req.Params, "limit")
		if err != nil || limit < 1 || limit > 50 {
			return "", 0, apierr.NewInvalidParam()
		}
	}
	return after, int32(limit), nil
}
