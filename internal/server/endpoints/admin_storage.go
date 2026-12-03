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

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/storage"
)

func registerAdminStorage(r *api.Registry) {
	r.Register(api.Spec{
		Name: "admin/drive/storage-instances", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/instances"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "read:admin:drive", Description: "List configured Drive storage instances without exposing credentials.",
		Response: api.JSON(api.ArrayOf(storageInstanceSchema())), Handler: adminStorageInstances,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-instance-create", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/instances/create"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "write:admin:drive", Description: "Create an independently configured Drive storage instance.",
		Response: api.JSON(storageInstanceSchema()), Handler: adminStorageInstanceCreate,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-instance-update", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/instances/update"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "write:admin:drive", Description: "Update a Drive storage instance that has no stored file references.",
		Response: api.JSON(storageInstanceSchema()), Handler: adminStorageInstanceUpdate,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-instance-delete", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/instances/delete"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "write:admin:drive", Description: "Remove an unreferenced Drive storage instance.",
		Response: api.JSON(api.Object(map[string]api.Schema{"deleted": api.Boolean()})), Handler: adminStorageInstanceDelete,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-instance-default", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/instances/default"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "write:admin:drive", Description: "Choose the default instance for new Drive uploads; an empty ID selects legacy settings.",
		Response: api.JSON(api.Object(map[string]api.Schema{"updated": api.Boolean()})), Handler: adminStorageInstanceDefault,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-instance-health", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/instances/health"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "read:admin:drive", Description: "Check one configured Drive storage instance.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"backendId": api.String(), "kind": api.String(), "status": api.String(),
			"capabilities": api.Object(map[string]api.Schema{
				"rangeRead": api.String(), "multipartWrite": api.String(), "presignedURL": api.String(), "objectCopy": api.String(),
			}),
		})), Handler: adminStorageInstanceHealth,
	})
	r.Register(api.Spec{
		Name: "admin/drive/storage-health", Tags: []string{"admin"},
		Native:            api.NativeRoute{Method: http.MethodPost, Path: "/admin/drive/storage/health"},
		RequireCredential: true, RequireAdmin: true, Secure: true,
		AppPermission: "read:admin:drive", Description: "Check the selected Drive storage configuration and read access.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"backendId": api.String(), "kind": api.String(), "status": api.String(),
			"capabilities": api.Object(map[string]api.Schema{
				"rangeRead": api.String(), "multipartWrite": api.String(),
				"presignedURL": api.String(), "objectCopy": api.String(),
			}),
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

func storageInstanceSchema() api.Schema {
	return api.Object(map[string]api.Schema{
		"id": api.String(), "name": api.String(), "kind": api.String(), "purpose": api.String(),
		"enabled": api.Boolean(), "isDefault": api.Boolean(),
		"config": api.ObjectMap(api.Any()),
		"capabilities": api.Object(map[string]api.Schema{
			"rangeRead": api.String(), "multipartWrite": api.String(),
			"presignedURL": api.String(), "objectCopy": api.String(),
		}),
	})
}

func adminStorageInstances(ctx context.Context, req *api.Request) (any, error) {
	return driveService(req).StorageInstances(ctx)
}

func adminStorageInstanceCreate(ctx context.Context, req *api.Request) (any, error) {
	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	kind, err := requiredStringParam(req.Params, "kind")
	if err != nil {
		return nil, err
	}
	purpose, err := requiredStringParam(req.Params, "purpose")
	if err != nil {
		return nil, err
	}
	config, err := storageInstanceConfigParam(req)
	if err != nil {
		return nil, err
	}
	result, err := driveService(req).CreateStorageInstance(ctx, name, kind, purpose, config)
	if err != nil {
		return nil, storageInstanceAPIError(err)
	}
	return result, nil
}

func adminStorageInstanceUpdate(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredStringParam(req.Params, "id")
	if err != nil {
		return nil, err
	}
	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	purpose, err := requiredStringParam(req.Params, "purpose")
	if err != nil {
		return nil, err
	}
	enabled, err := requiredBoolParam(req.Params, "enabled")
	if err != nil {
		return nil, err
	}
	config, err := storageInstanceConfigParam(req)
	if err != nil {
		return nil, err
	}
	result, err := driveService(req).UpdateStorageInstance(ctx, id, name, purpose, enabled, config)
	if err != nil {
		return nil, storageInstanceAPIError(err)
	}
	return result, nil
}

func adminStorageInstanceDelete(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredStringParam(req.Params, "id")
	if err != nil {
		return nil, err
	}
	if err := driveService(req).DeleteStorageInstance(ctx, id); err != nil {
		return nil, storageInstanceAPIError(err)
	}
	return map[string]any{"deleted": true}, nil
}

func adminStorageInstanceDefault(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredStringParam(req.Params, "id")
	if err != nil {
		return nil, err
	}
	if err := driveService(req).SetDefaultStorageInstance(ctx, id); err != nil {
		return nil, storageInstanceAPIError(err)
	}
	return map[string]any{"updated": true}, nil
}

func adminStorageInstanceHealth(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredStringParam(req.Params, "id")
	if err != nil {
		return nil, err
	}
	return driveService(req).CheckStorageInstance(ctx, id), nil
}

func storageInstanceConfigParam(req *api.Request) (json.RawMessage, error) {
	config, err := requiredObjectParam(req.Params, "config")
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(config)
	if err != nil || len(encoded) > 16*1024 {
		return nil, apierr.NewInvalidParam()
	}
	return encoded, nil
}

func storageInstanceAPIError(err error) error {
	switch {
	case errors.Is(err, drive.ErrStorageInstanceNotFound):
		return apierr.NewInvalidParamWithReason("storage instance does not exist")
	case errors.Is(err, drive.ErrStorageInstanceInUse):
		return apierr.NewInvalidParamWithReason("storage instance is referenced by stored files or active uploads")
	case errors.Is(err, drive.ErrStorageInstanceChanged):
		return apierr.NewInvalidParamWithReason("storage instance changed while the upload was starting")
	case errors.Is(err, drive.ErrStorageInstanceDefault):
		return apierr.NewInvalidParamWithReason("select another default before changing this instance")
	case errors.Is(err, drive.ErrStoragePurposeInUse):
		return apierr.NewInvalidParamWithReason("another storage instance already uses this purpose")
	case errors.Is(err, drive.ErrStorageBackendNotConfigured), errors.Is(err, storage.ErrConfig),
		errors.Is(err, storage.ErrInvalidConfiguration), errors.Is(err, storage.ErrUnsupported):
		return apierr.NewInvalidParamWithReason("storage provider configuration is invalid or unsupported")
	default:
		return err
	}
}

func adminStorageHealth(ctx context.Context, req *api.Request) (any, error) {
	kind, err := requiredStringParam(req.Params, "kind")
	if err != nil || (kind != "local" && kind != "s3" && kind != "webdav" && kind != "sftp" && kind != "ftps") {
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
