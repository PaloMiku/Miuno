/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"time"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifier of the error of the endpoints of the drive of the
// administration.
//
// The upstream backend declares it in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const errIDAdminNoSuchFile = "caf3ca38-c6e5-472e-a30c-b05377dcc240"

// adminDriveCleanup returns the cleanup guard for the upstream endpoint.
func adminDriveCleanup(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	return nil, apierr.NewUnavailable("Automatic Drive cleanup")
}

// adminDriveFiles lists the files of the drive of the whole instance.
//
// The rules are the ones of the upstream admin/drive/files endpoint: the list
// holds the files that the caller asks for, in the order of the pagination.
func adminDriveFiles(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	opts, err := readAdminDriveListParams(req)
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	files, err := service.AdminListFiles(ctx, opts)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for _, file := range files {
		packed, err := packDriveFile(ctx, req, file, drive.PackOptions{
			Detail:   true,
			WithUser: true,
			Self:     true,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// adminDriveShowFile shows one file of the drive of the whole instance.
//
// The rules are the ones of the upstream admin/drive/show-file endpoint: the
// file is looked up by its identifier or by its address, and the request of
// the file is only shown when its owner is no moderator.
func adminDriveShowFile(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	service := driveService(req)

	var (
		file *sqlc.DriveFile
		err  error
	)

	if raw, present := req.Params["fileId"]; present {
		id, ok := raw.(string)
		if !ok || !idPattern.MatchString(id) {
			return nil, apierr.NewInvalidParam()
		}
		file, err = service.FindFile(ctx, id)
		if err != nil {
			return nil, err
		}
	} else if raw, present := req.Params["url"]; present {
		address, ok := raw.(string)
		if !ok || address == "" {
			return nil, apierr.NewInvalidParam()
		}
		file, err = service.FindFileByURL(ctx, address)
		if err != nil {
			return nil, err
		}
	} else {
		return nil, apierr.NewInvalidParam()
	}

	if file == nil {
		return nil, newAdminError("No such file.", "NO_SUCH_FILE", errIDAdminNoSuchFile)
	}

	// The upstream backend only shows the request of the file when the caller
	// is a moderator and the owner of the file is no moderator.
	ownerIsModerator := false
	if file.UserID != nil {
		moderator, err := req.Deps.Users.IsModerator(ctx, *file.UserID)
		if err != nil {
			return nil, err
		}
		ownerIsModerator = moderator
	}

	createdAt, err := mid.ParseAID(file.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"id":                 file.ID,
		"userId":             file.UserID,
		"isLink":             file.IsLink,
		"maybePorn":          file.MaybePorn,
		"maybeSensitive":     file.MaybeSensitive,
		"isSensitive":        file.IsSensitive,
		"folderId":           file.FolderID,
		"webpublicAccessKey": file.WebpublicAccessKey,
		"thumbnailAccessKey": file.ThumbnailAccessKey,
		"accessKey":          file.AccessKey,
		"webpublicType":      file.WebpublicType,
		"webpublicUrl":       file.WebpublicURL,
		"thumbnailUrl":       file.ThumbnailURL,
		"url":                file.URL,
		"storedInternal":     file.StoredInternal,
		"properties":         driveJSON(file.Properties),
		"blurhash":           file.Blurhash,
		"comment":            file.Comment,
		"size":               file.Size,
		"type":               file.Type,
		"name":               file.Name,
		"md5":                file.MD5,
		"createdAt":          createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"requestIp":          file.RequestIP,
		"requestHeaders":     driveRequestHeaders(file, ownerIsModerator),
	}, nil
}

// adminDeleteAllFilesOfAUser throws the files of an account away.
//
// The rules are the ones of the upstream admin/delete-all-files-of-a-user
// endpoint: only an administrator may call it.
func adminDeleteAllFilesOfAUser(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	if _, err := service.DeleteFilesOfUser(ctx, userID); err != nil {
		return nil, err
	}

	return nil, nil
}

// readAdminDriveListParams reads the parameters of a list of the files of the
// drive of the whole instance.
//
// The rules are the ones of the upstream param definition of the
// admin/drive/files endpoint.
func readAdminDriveListParams(req *api.Request) (drive.AdminListOptions, error) {
	out := drive.AdminListOptions{Limit: 10}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.UntilDate = untilDate

	userID, err := idParam(req.Params, "userId")
	if err != nil {
		return out, err
	}
	out.UserID = userID

	if raw, present := req.Params["type"]; present && raw != nil {
		kind, ok := raw.(string)
		if !ok || !driveTypePattern(kind) {
			return out, apierr.NewInvalidParam()
		}
		out.Type = kind
	}

	origin, err := readAdminDriveOriginParam(req, "origin")
	if err != nil {
		return out, err
	}
	out.Origin = origin

	hostname, err := readAdminDriveHostnameParam(req)
	if err != nil {
		return out, err
	}
	out.Hostname = hostname

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Limit = int(limit)
	}

	return out, nil
}

// readAdminDriveOriginParam reads the origin of the accounts of the files of a
// list.
//
// The rules are the ones of the upstream param definition of the
// admin/drive/files endpoint.
func readAdminDriveOriginParam(req *api.Request, name string) (string, error) {
	out := "local"

	raw, present := req.Params[name]
	if !present {
		return out, nil
	}

	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	switch value {
	case "combined", "local", "remote":
		return value, nil
	}
	return "", apierr.NewInvalidParam()
}

// readAdminDriveHostnameParam reads the instance of the accounts of the files
// of a list.
//
// The rules are the ones of the upstream param definition of the
// admin/drive/files endpoint.
func readAdminDriveHostnameParam(req *api.Request) (*string, error) {
	raw, present := req.Params["hostname"]
	if !present || raw == nil {
		return nil, nil
	}

	value, ok := raw.(string)
	if !ok || value == "" {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// driveTypePattern reports whether the kind of a file is one that the upstream
// backend accepts.
//
// The rules are the ones of the upstream param definition of the
// admin/drive/files endpoint.
func driveTypePattern(kind string) bool {
	for _, r := range kind {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '/' || r == '-' || r == '*':
		default:
			return false
		}
	}
	return kind != ""
}

// driveJSON renders a document of the database.
func driveJSON(raw []byte) any {
	if len(raw) == 0 {
		return map[string]any{}
	}

	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

// driveRequestHeaders renders the request of the upload of a file.
//
// The rules are the ones of the upstream admin/drive/show-file endpoint: the
// request is only shown when the owner of the file is no moderator.
func driveRequestHeaders(file *sqlc.DriveFile, ownerIsModerator bool) any {
	if ownerIsModerator {
		return nil
	}
	return driveJSON(file.RequestHeaders)
}
