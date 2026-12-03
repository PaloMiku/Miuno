/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"crypto/md5" //nolint:gosec // The Drive API keeps the legacy hash beside SHA-256.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/netguard"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The identifiers of the errors of the drive endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDInvalidFileNameCreate  = "f449b209-0c60-4e51-84d5-29486263bfd4"
	errIDInappropriate          = "bec5bd69-fba3-43c9-b4fb-2894b66ad5d2"
	errIDNoFreeSpace            = "d08dbc37-a6a9-463a-8c47-96c32ab5f064"
	errIDMaxFileSizeExceeded    = "b9d8c348-33f0-4673-b9a9-5d4da058977a"
	errIDUnallowedFileType      = "4becd248-7f2c-48c4-a9f0-75edc4f9a1ea"
	errIDInvalidFileNameUpdate  = "395e7156-f9f0-475e-af89-53c3c23080c2"
	errIDNoSuchFileUpdate       = "e7778c7e-3af9-49cd-9690-6dbc3e6c972d"
	errIDAccessDeniedUpdate     = "01a53b27-82fc-445b-a0c1-b558465a8ed2"
	errIDNoSuchFolderFileUpdate = "ea8fb7a5-af77-4a08-b608-c0218176cd73"
	errIDRestrictedByRoleUpdate = "7f59dccb-f465-75ab-5cf4-3ce44e3282f7"
	errIDNoSuchFileShow         = "067bc436-2718-4795-b0fb-ecbe43949e31"
	errIDDriveInvalidParam      = "d91a5e69-4e39-4a0a-9c2f-9a7d3a3e0c1b"
	errIDAccessDeniedShow       = "25b73c73-68b1-41d0-bad1-381cfdf6579f"
	errIDNoSuchFileDelete       = "908939ec-e52b-4458-b395-1025195cea58"
	errIDAccessDeniedFileDelete = "5eb8d909-2540-4970-90b8-dd6f86088121"
	errIDNoSuchFileAttached     = "c118ece3-2e4b-4296-99d1-51756e32d232"
	errIDNoSuchFolderCreate     = "53326628-a00d-40a6-a3cd-8975105c0f95"
	errIDNoSuchFolderDelete     = "1069098f-c281-440f-b085-f9932edbe091"
	errIDHasChildFilesOrFolders = "b0fc8a17-963c-405d-bfbc-859a487295e1"
	errIDNoSuchFolderShow       = "d74ab9eb-bb09-4bba-bf24-fb58f761e1e9"
	errIDNoSuchFolderUpdate     = "f7974dac-2c0d-4a27-926e-23583b28e98e"
	errIDNoSuchParentFolder     = "ce104e3a-faaf-49d5-b459-10ff0cbbcaa1"
	errIDRecursiveNesting       = "dbeb024837894013aed44279f9199740"
)

// driveEndpoint answers with the capacity and the usage of the drive of the
// caller.
//
// The rules are the ones of the upstream drive endpoint.
func driveEndpoint(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	usage, err := service.Usage(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	capacity, err := service.Capacity(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"capacity": capacity,
		"usage":    usage,
	}, nil
}

// driveFiles lists the files of the drive of the caller.
//
// The rules are the ones of the upstream drive/files endpoint.
func driveFiles(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := driveListOptions(req)
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	files, err := service.ListFiles(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}
	return packDriveFiles(ctx, req, files, drive.PackOptions{Self: true})
}

// driveStream lists every file of the drive of the caller.
//
// The rules are the ones of the upstream drive/stream endpoint, which lists
// the files of every folder.
func driveStream(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := driveListOptions(req)
	if err != nil {
		return nil, err
	}
	opts.EveryFolder = true

	service := driveService(req)

	files, err := service.ListFiles(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}
	return packDriveFiles(ctx, req, files, drive.PackOptions{Self: true})
}

// driveFilesCreate adds a file to the drive of the caller.
//
// The rules are the ones of the upstream drive/files/create endpoint.
func driveFilesCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if req.File == nil {
		return nil, apierr.NewFileRequired()
	}

	name, err := driveFileName(req)
	if err != nil {
		return nil, err
	}

	folderID, err := driveFolderParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}

	comment, err := driveCommentParam(req.Params)
	if err != nil {
		return nil, err
	}
	storagePurpose, err := optionalStringParam(req.Params, "storagePurpose")
	if err != nil || storagePurpose != nil && len(*storagePurpose) > 200 {
		return nil, apierr.NewInvalidParam()
	}

	sensitive, err := boolParam(req.Params, "isSensitive")
	if err != nil {
		return nil, err
	}

	force, err := boolParam(req.Params, "force")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	storagePurposeValue := ""
	if storagePurpose != nil {
		storagePurposeValue = *storagePurpose
	}
	file, err := service.Create(ctx, drive.CreateOptions{
		User:           me,
		Path:           req.File.Path,
		Name:           name,
		Comment:        comment,
		FolderID:       folderID,
		Force:          force != nil && *force,
		Sensitive:      sensitive != nil && *sensitive,
		StoragePurpose: storagePurposeValue,
		Digests:        &drive.ContentDigests{Size: req.File.Size, MD5: req.File.MD5, SHA256: req.File.SHA256},
	})
	if err != nil {
		return nil, driveCreateError(err)
	}

	return packDriveFile(ctx, req, file, drive.PackOptions{Self: true})
}

// driveFilesShow shows a file of the drive.
//
// The rules are the ones of the upstream drive/files/show endpoint: the file
// is looked up by its identifier or by its address, and only its owner and a
// moderator may see it.
func driveFilesShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	var file *sqlc.DriveFile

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
		return nil, newDriveError("No such file.", "NO_SUCH_FILE", errIDNoSuchFileShow, http.StatusBadRequest)
	}

	allowed, err := driveMayTouch(ctx, req, me, file)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, newDriveError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedShow, http.StatusBadRequest)
	}

	return packDriveFile(ctx, req, file, drive.PackOptions{
		Detail:   true,
		WithUser: true,
		Self:     true,
	})
}

// driveFilesDelete throws a file of the drive away.
//
// The rules are the ones of the upstream drive/files/delete endpoint.
func driveFilesDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	file, err := service.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, newDriveError("No such file.", "NO_SUCH_FILE", errIDNoSuchFileDelete, http.StatusBadRequest)
	}

	allowed, err := driveMayTouch(ctx, req, me, file)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, newDriveError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedFileDelete, http.StatusBadRequest)
	}

	if err := service.DeleteFile(ctx, file); err != nil {
		return nil, err
	}
	return nil, nil
}

// driveFilesUpdate changes a file of the drive.
//
// The rules are the ones of the upstream drive/files/update endpoint.
func driveFilesUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	file, err := service.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, newDriveError("No such file.", "NO_SUCH_FILE", errIDNoSuchFileUpdate, http.StatusBadRequest)
	}

	allowed, err := driveMayTouch(ctx, req, me, file)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, newDriveError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedUpdate, http.StatusBadRequest)
	}

	opts := drive.UpdateOptions{}

	if raw, present := req.Params["folderId"]; present {
		opts.SetFolder = true
		if value, ok := raw.(string); ok && value != "" {
			if !idPattern.MatchString(value) {
				return nil, apierr.NewInvalidParam()
			}
			opts.FolderID = &value
		}
	}

	if raw, present := req.Params["name"]; present {
		name, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.Name = &name
	}

	if raw, present := req.Params["isSensitive"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.IsSensitive = &value
	}

	if raw, present := req.Params["comment"]; present {
		if value, ok := raw.(string); ok {
			if len(value) > 512 {
				return nil, apierr.NewInvalidParam()
			}
			opts.Comment = &value
		} else {
			opts.ClearComment = true
		}
	}

	if err := service.UpdateFile(ctx, file, opts); err != nil {
		switch {
		case errors.Is(err, drive.ErrInvalidFileName):
			return nil, newDriveError("Invalid file name.", "INVALID_FILE_NAME", errIDInvalidFileNameUpdate, http.StatusBadRequest)
		case errors.Is(err, drive.ErrNoSuchFolder):
			return nil, newDriveError("No such folder.", "NO_SUCH_FOLDER", errIDNoSuchFolderFileUpdate, http.StatusBadRequest)
		case errors.Is(err, drive.ErrCannotUnmarkSensitive):
			return nil, newDriveError("This feature is restricted by your role.", "RESTRICTED_BY_ROLE", errIDRestrictedByRoleUpdate, http.StatusBadRequest)
		default:
			return nil, err
		}
	}

	return packDriveFile(ctx, req, file, drive.PackOptions{Self: true})
}

// driveFilesFind looks the files of the caller up by their name.
//
// The rules are the ones of the upstream drive/files/find endpoint.
func driveFilesFind(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, ok := req.Params["name"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	folderID, err := driveFolderParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	files, err := service.FindFilesByName(ctx, name, me.ID, folderID)
	if err != nil {
		return nil, err
	}
	return packDriveFiles(ctx, req, files, drive.PackOptions{Self: true})
}

// driveFilesFindByHash returns the files of the caller whose contents hash to
// the given value.
//
// The rules are the ones of the upstream drive/files/find-by-hash endpoint: the
// search is confined to the files of the caller, and the answer is the array of
// the matches rather than the first one.
func driveFilesFindByHash(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	hash, ok := req.Params["md5"].(string)
	if !ok || hash == "" {
		return nil, apierr.NewInvalidParam()
	}

	service := driveService(req)

	files, err := service.FindFilesByHash(ctx, hash, me.ID)
	if err != nil {
		return nil, err
	}
	return packDriveFiles(ctx, req, files, drive.PackOptions{Self: true})
}

// driveFilesCheckExistence tells whether the caller has a file with the given
// hash.
//
// The rules are the ones of the upstream drive/files/check-existence endpoint.
func driveFilesCheckExistence(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	hash, ok := req.Params["md5"].(string)
	if !ok || hash == "" {
		return nil, apierr.NewInvalidParam()
	}

	service := driveService(req)

	exists, err := service.Exists(ctx, hash, me.ID)
	if err != nil {
		return nil, err
	}
	return exists, nil
}

// driveFilesMoveBulk moves files of the caller into a folder.
//
// The rules are the ones of the upstream drive/files/move-bulk endpoint.
func driveFilesMoveBulk(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	raw, present := req.Params["fileIds"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}

	ids, err := driveIDList(raw)
	if err != nil {
		return nil, err
	}
	if len(ids) < 1 || len(ids) > 100 {
		return nil, apierr.NewInvalidParam()
	}

	folderID, err := driveFolderParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	if err := service.MoveFiles(ctx, ids, folderID, me.ID); err != nil {
		if errors.Is(err, drive.ErrNoSuchFolder) {
			// The upstream backend looks the folder up with a query that
			// fails when there is no such folder, so it answers with an
			// internal error.
			return nil, apierr.NewInternalError()
		}
		return nil, err
	}

	return nil, nil
}

// driveFilesAttachedNotes lists the notes the file of the caller is attached
// to.
//
// The rules are the ones of the upstream drive/files/attached-notes endpoint.
func driveFilesAttachedNotes(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	page, err := drivePageParamsOf(req)
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	file, err := service.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, newDriveError("No such file.", "NO_SUCH_FILE", errIDNoSuchFileAttached, http.StatusBadRequest)
	}

	allowed, err := driveMayTouch(ctx, req, me, file)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, newDriveError("No such file.", "NO_SUCH_FILE", errIDNoSuchFileAttached, http.StatusBadRequest)
	}

	none, local := false, false
	if me == nil {
		var err error
		none, local, err = notequery.VisitorFlags(ctx, req.Deps.Pool)
		if err != nil {
			return nil, err
		}
	}

	since, until, ascending := notequery.Page(page.sinceID(), page.untilID(), nil, nil)

	rows, err := req.Deps.Queries.DriveFileNotes(ctx, sqlc.DriveFileNotesParams{
		FileID:       file.ID,
		MeID:         notequery.MeID(me),
		VisitorNone:  none,
		VisitorLocal: local,
		SinceID:      since,
		UntilID:      until,
		Ascending:    ascending,
		Limit:        notequery.Limit(page.Limit),
	})
	if err != nil {
		return nil, err
	}

	notes := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		notes = append(notes, &rows[i])
	}

	return packNotes(ctx, req, notes, me)
}

// driveFilesUploadFromURL downloads a file and adds it to the drive of the
// caller.
//
// The upstream backend downloads the file in the background and tells the
// caller of it when it is done. The port downloads it right away, so that the
// client knows at once whether the file was added.
func driveFilesUploadFromURL(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	address, ok := req.Params["url"].(string)
	if !ok || address == "" {
		return nil, apierr.NewInvalidParam()
	}

	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, apierr.NewInvalidParam()
	}

	folderID, err := driveFolderParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}

	comment, err := driveCommentParam(req.Params)
	if err != nil {
		return nil, err
	}

	sensitive, err := boolParam(req.Params, "isSensitive")
	if err != nil {
		return nil, err
	}

	force, err := boolParam(req.Params, "force")
	if err != nil {
		return nil, err
	}

	name, path, digests, cleanup, err := driveDownload(ctx, req, address)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	service := driveService(req)

	file, err := service.Create(ctx, drive.CreateOptions{
		User:      me,
		Path:      path,
		Name:      name,
		Comment:   comment,
		FolderID:  folderID,
		Force:     force != nil && *force,
		Sensitive: sensitive != nil && *sensitive,
		Digests:   &digests,
	})
	if err != nil {
		return nil, driveCreateError(err)
	}

	packed, err := packDriveFile(ctx, req, file, drive.PackOptions{Self: true})
	if err != nil {
		return nil, err
	}

	// The upstream backend tells the caller of the account that the file is
	// ready, on the main channel of the account.
	marker, _ := req.Params["marker"].(string)
	publishDriveUploadFinished(me.ID, marker, packed)

	return nil, nil
}

func driveUploadsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	size, ok := req.Params.Int("size")
	if !ok || size < 0 {
		return nil, apierr.NewInvalidParam()
	}
	name, err := driveFileName(req)
	if err != nil {
		return nil, err
	}
	folderID, err := driveFolderParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}
	comment, err := driveCommentParam(req.Params)
	if err != nil {
		return nil, err
	}
	storagePurpose, err := optionalStringParam(req.Params, "storagePurpose")
	if err != nil || storagePurpose != nil && len(*storagePurpose) > 200 {
		return nil, apierr.NewInvalidParam()
	}
	sensitive, err := boolParam(req.Params, "isSensitive")
	if err != nil {
		return nil, err
	}
	sha256Digest := ""
	if value, present := req.Params["sha256"]; present {
		sha256Digest, ok = value.(string)
		if !ok || len(sha256Digest) != 64 {
			return nil, apierr.NewInvalidParam()
		}
	}
	storagePurposeValue := ""
	if storagePurpose != nil {
		storagePurposeValue = *storagePurpose
	}
	status, err := driveService(req).StartUploadSession(ctx, drive.StartUploadSessionOptions{
		UserID: me.ID, Size: int64(size), Name: name, StoragePurpose: storagePurposeValue, SHA256: sha256Digest,
		FolderID: folderID, Comment: comment, Sensitive: sensitive != nil && *sensitive,
	})
	if err != nil {
		return nil, driveUploadSessionError(err)
	}
	return status, nil
}

func driveUploadsStatus(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	id, err := requiredIDParam(req.Params, "uploadId")
	if err != nil {
		return nil, err
	}
	status, err := driveService(req).UploadSessionStatus(ctx, me.ID, id)
	if err != nil {
		return nil, driveUploadSessionError(err)
	}
	return status, nil
}

func driveUploadsPart(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	id, err := requiredIDParam(req.Params, "uploadId")
	if err != nil {
		return nil, err
	}
	partNumber, ok := req.Params.Int("partNumber")
	if !ok || partNumber < 0 || partNumber > 255 || req.File == nil {
		return nil, apierr.NewInvalidParam()
	}
	part, err := driveService(req).AddUploadSessionPart(ctx, me.ID, id, int32(partNumber), req.File.Path)
	if err != nil {
		return nil, driveUploadSessionError(err)
	}
	return part, nil
}

func driveUploadsComplete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	id, err := requiredIDParam(req.Params, "uploadId")
	if err != nil {
		return nil, err
	}
	file, err := driveService(req).CompleteUploadSession(ctx, me.ID, id)
	if err != nil {
		return nil, driveUploadSessionError(err)
	}
	return packDriveFile(ctx, req, file, drive.PackOptions{Self: true})
}

func driveUploadsCancel(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}
	id, err := requiredIDParam(req.Params, "uploadId")
	if err != nil {
		return nil, err
	}
	if err := driveService(req).CancelUploadSession(ctx, me.ID, id); err != nil {
		return nil, driveUploadSessionError(err)
	}
	return map[string]bool{"canceled": true}, nil
}

func driveUploadSessionError(err error) error {
	switch {
	case errors.Is(err, drive.ErrUploadSessionNotFound):
		return apierr.NewInvalidParam()
	case errors.Is(err, drive.ErrUploadSessionFull), errors.Is(err, drive.ErrUploadSessionBusy), errors.Is(err, drive.ErrUploadPartBusy):
		return apierr.NewRateLimitExceeded()
	case errors.Is(err, drive.ErrUploadSessionParts), errors.Is(err, drive.ErrUploadPartConflict), errors.Is(err, drive.ErrUploadDigestMismatch):
		return apierr.NewInvalidParam()
	case errors.Is(err, drive.ErrStorageInstanceChanged), errors.Is(err, drive.ErrStorageInstanceNotFound):
		return apierr.NewInvalidParamWithReason("the storage instance selected for this upload is no longer available")
	default:
		return driveCreateError(err)
	}
}

// driveFolders lists the folders of the drive of the caller.
//
// The rules are the ones of the upstream drive/folders endpoint.
func driveFolders(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := driveListOptions(req)
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	folders, err := service.ListFolders(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(folders))
	for _, folder := range folders {
		packed, err := service.PackFolder(ctx, folder, false)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// driveFoldersCreate adds a folder to the drive of the caller.
//
// The rules are the ones of the upstream drive/folders/create endpoint.
func driveFoldersCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name := "Untitled"
	if raw, present := req.Params["name"]; present {
		value, ok := raw.(string)
		if !ok || len(value) > 200 {
			return nil, apierr.NewInvalidParam()
		}
		name = value
	}

	parentID, err := driveFolderParam(req.Params, "parentId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	folder, err := service.CreateFolder(ctx, me.ID, name, parentID)
	if err != nil {
		if errors.Is(err, drive.ErrNoSuchFolder) {
			return nil, newDriveError("No such folder.", "NO_SUCH_FOLDER", errIDNoSuchFolderCreate, http.StatusBadRequest)
		}
		return nil, err
	}

	return service.PackFolder(ctx, folder, false)
}

// driveFoldersShow shows a folder of the drive of the caller.
//
// The rules are the ones of the upstream drive/folders/show endpoint.
func driveFoldersShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	folderID, err := requiredIDParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	folder, err := service.FindFolder(ctx, folderID, me.ID)
	if err != nil {
		return nil, err
	}
	if folder == nil {
		return nil, newDriveError("No such folder.", "NO_SUCH_FOLDER", errIDNoSuchFolderShow, http.StatusBadRequest)
	}

	return service.PackFolder(ctx, folder, true)
}

// driveFoldersDelete throws a folder of the drive of the caller away.
//
// The rules are the ones of the upstream drive/folders/delete endpoint: a
// folder that holds files or folders may not be thrown away.
func driveFoldersDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	folderID, err := requiredIDParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	folder, err := service.FindFolder(ctx, folderID, me.ID)
	if err != nil {
		return nil, err
	}
	if folder == nil {
		return nil, newDriveError("No such folder.", "NO_SUCH_FOLDER", errIDNoSuchFolderDelete, http.StatusBadRequest)
	}

	if err := service.DeleteFolder(ctx, folder); err != nil {
		if errors.Is(err, drive.ErrHasChildFilesOrFolders) {
			return nil, newDriveError(
				"This folder has child files or folders.",
				"HAS_CHILD_FILES_OR_FOLDERS", errIDHasChildFilesOrFolders, http.StatusBadRequest)
		}
		return nil, err
	}

	return nil, nil
}

// driveFoldersFind looks the folders of the caller up by their name.
//
// The rules are the ones of the upstream drive/folders/find endpoint.
func driveFoldersFind(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, ok := req.Params["name"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	parentID, err := driveFolderParam(req.Params, "parentId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	folders, err := service.FindFolders(ctx, name, me.ID, parentID)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(folders))
	for _, folder := range folders {
		packed, err := service.PackFolder(ctx, folder, false)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// driveFoldersUpdate changes a folder of the drive of the caller.
//
// The rules are the ones of the upstream drive/folders/update endpoint: the
// folders may not be nested in a circle.
func driveFoldersUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	folderID, err := requiredIDParam(req.Params, "folderId")
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	folder, err := service.FindFolder(ctx, folderID, me.ID)
	if err != nil {
		return nil, err
	}
	if folder == nil {
		return nil, newDriveError("No such folder.", "NO_SUCH_FOLDER", errIDNoSuchFolderUpdate, http.StatusBadRequest)
	}

	var name *string
	if raw, present := req.Params["name"]; present {
		value, ok := raw.(string)
		if !ok || len(value) > 200 {
			return nil, apierr.NewInvalidParam()
		}
		name = &value
	}

	var parentID *string
	setParent := false
	if raw, present := req.Params["parentId"]; present {
		setParent = true
		if value, ok := raw.(string); ok && value != "" {
			if !idPattern.MatchString(value) {
				return nil, apierr.NewInvalidParam()
			}
			parentID = &value
		}
	}

	if err := service.UpdateFolder(ctx, folder, name, parentID, setParent); err != nil {
		switch {
		case errors.Is(err, drive.ErrRecursiveNesting):
			return nil, newDriveError(
				"It can not be structured like nesting folders recursively.",
				"RECURSIVE_NESTING", errIDRecursiveNesting, http.StatusBadRequest)
		case errors.Is(err, drive.ErrNoSuchFolder):
			return nil, newDriveError(
				"No such parent folder.", "NO_SUCH_PARENT_FOLDER", errIDNoSuchParentFolder, http.StatusBadRequest)
		default:
			return nil, err
		}
	}

	return service.PackFolder(ctx, folder, false)
}

// driveService returns the drive domain.
func driveService(req *api.Request) *drive.Service {
	return req.Deps.Drives
}

// driveMayTouch reports whether the caller may change the file.
//
// The rules are the ones of the upstream drive endpoints: the owner of the
// file and a moderator may change it.
func driveMayTouch(ctx context.Context, req *api.Request, me *sqlc.User, file *sqlc.DriveFile) (bool, error) {
	if file.UserID != nil && *file.UserID == me.ID {
		return true, nil
	}

	return req.Deps.Users.IsModerator(ctx, me.ID)
}

// drivePageParams holds the pagination of the lists of the drive.
type drivePageParams struct {
	// Limit is the number of rows the list holds.
	Limit int
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
	// SinceDate is the moment of the newest row of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest row of the list.
	UntilDate *time.Time
}

// sinceID returns the identifier of the newest row of the list.
//
// The upstream backend turns a moment into an identifier, so that the order of
// the rows does not change.
func (p drivePageParams) sinceID() *string {
	if p.SinceID != nil {
		return p.SinceID
	}
	if p.SinceDate != nil {
		id := mid.AID(*p.SinceDate)
		return &id
	}
	return nil
}

// untilID returns the identifier of the oldest row of the list.
func (p drivePageParams) untilID() *string {
	if p.UntilID != nil {
		return p.UntilID
	}
	if p.UntilDate != nil {
		id := mid.AID(*p.UntilDate)
		return &id
	}
	return nil
}

// drivePageParamsOf reads the pagination of the lists of the drive.
func drivePageParamsOf(req *api.Request) (drivePageParams, error) {
	page := drivePageParams{Limit: 10}

	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return page, apierr.NewInvalidParam()
		}
		page.Limit = int(value)
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return page, err
	}
	page.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return page, err
	}
	page.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return page, err
	}
	page.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return page, err
	}
	page.UntilDate = untilDate

	return page, nil
}

// driveListOptions reads the parameters of the lists of the drive.
//
// The rules are the ones of the upstream drive/files endpoint and of the
// upstream drive/folders endpoint.
func driveListOptions(req *api.Request) (drive.ListOptions, error) {
	page, err := drivePageParamsOf(req)
	if err != nil {
		return drive.ListOptions{}, err
	}

	opts := drive.ListOptions{
		Limit:     page.Limit,
		SinceID:   page.SinceID,
		UntilID:   page.UntilID,
		SinceDate: page.SinceDate,
		UntilDate: page.UntilDate,
	}

	folderID, err := driveFolderParam(req.Params, "folderId")
	if err != nil {
		return drive.ListOptions{}, err
	}
	opts.FolderID = folderID

	// The client sends null for the type and the sort that it does not name,
	// and the upstream endpoint takes them as absent rather than as a wrong
	// kind of a value.
	//
	// The kind of the files is a kind of a picture, so it holds the letters,
	// the slashes and the stars of it.
	if raw, present := req.Params["type"]; present && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return drive.ListOptions{}, newDriveParamError(
				"The kind of the files is not a kind the instance knows.",
				"INVALID_FILE_TYPE",
			)
		}
		if value != "" && !driveTypePattern(value) {
			return drive.ListOptions{}, newDriveParamError(
				"The kind of the files is not a kind the instance knows. "+
					"A kind holds the letters, the slashes and the stars of it.",
				"INVALID_FILE_TYPE",
			)
		}
		opts.Type = value
	}

	if raw, present := req.Params["sort"]; present && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return drive.ListOptions{}, newDriveParamError(
				"The order of the list is not an order the instance knows.",
				"INVALID_FILE_SORT",
			)
		}
		switch value {
		case "+createdAt", "-createdAt", "+name", "-name", "+size", "-size":
			opts.Sort = value
		default:
			return drive.ListOptions{}, newDriveParamError(
				"The order of the list is not an order the instance knows. "+
					"An order is one of +createdAt, -createdAt, +name, -name, +size and -size.",
				"INVALID_FILE_SORT",
			)
		}
	}

	return opts, nil
}

// newDriveParamError renders the refusal of a parameter of the drive that the
// instance does not accept.
//
// The upstream backend refuses such a parameter with the error of an invalid
// parameter. The port names what is wrong with it, so that the caller does
// not have to guess it.
func newDriveParamError(message, code string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             errIDDriveInvalidParam,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// driveFolderParam reads the folder parameter of an endpoint.
//
// The rules are the ones of the upstream drive endpoints: a folder that is
// not there is the root of the drive.
func driveFolderParam(params api.Params, name string) (*string, error) {
	raw, present := params[name]
	if !present {
		return nil, nil
	}

	value, ok := raw.(string)
	if !ok {
		if raw == nil {
			return nil, nil
		}
		return nil, apierr.NewInvalidParam()
	}
	if value == "" {
		return nil, nil
	}
	if !idPattern.MatchString(value) {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// driveCommentParam reads the comment parameter of an endpoint.
func driveCommentParam(params api.Params) (*string, error) {
	raw, present := params["comment"]
	if !present {
		return nil, nil
	}

	value, ok := raw.(string)
	if !ok {
		return nil, nil
	}
	if len(value) > 512 {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// driveIDList reads a list of identifiers.
func driveIDList(raw any) ([]string, error) {
	switch value := raw.(type) {
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			id, ok := item.(string)
			if !ok || !idPattern.MatchString(id) {
				return nil, apierr.NewInvalidParam()
			}
			out = append(out, id)
		}
		return out, nil
	case []string:
		out := make([]string, 0, len(value))
		for _, id := range value {
			if !idPattern.MatchString(id) {
				return nil, apierr.NewInvalidParam()
			}
			out = append(out, id)
		}
		return out, nil
	default:
		return nil, apierr.NewInvalidParam()
	}
}

// driveFileName reads the name of the file of a request.
//
// The rules are the ones of the upstream drive/files/create endpoint: the name
// of the caller is used, or the name of the file of the request, and a name
// that holds nothing is the name of the kind of the contents.
func driveFileName(req *api.Request) (string, error) {
	name := ""
	if raw, present := req.Params["name"]; present {
		value, ok := raw.(string)
		if !ok && raw != nil {
			return "", apierr.NewInvalidParam()
		}
		// The schema gives the name the default of null, so a request that
		// leaves it out reaches the handler with a nil rather than without
		// the parameter; the name of the file is the one to use then.
		if ok {
			name = value
		}
	} else if req.File != nil {
		name = req.File.Name
	}

	name = strings.TrimSpace(name)
	if name == "" || name == "blob" {
		return "", nil
	}
	if !drive.ValidateFileName(name) {
		return "", newDriveError("Invalid file name.", "INVALID_FILE_NAME", errIDInvalidFileNameCreate, http.StatusBadRequest)
	}
	return name, nil
}

// driveCreateError renders the error of the drive that stops a file from being
// added.
//
// The rules are the ones of the upstream drive/files/create endpoint, which
// turns the errors of the drive into the errors of its own.
func driveCreateError(err error) error {
	switch {
	case errors.Is(err, drive.ErrUnallowedFileType):
		return newDriveError(
			"Cannot upload the file because it is an unallowed file type.",
			"UNALLOWED_FILE_TYPE", errIDUnallowedFileType, http.StatusBadRequest)
	case errors.Is(err, drive.ErrMaxFileSizeExceeded):
		return newDriveError(
			"Cannot upload the file because it exceeds the maximum file size.",
			"MAX_FILE_SIZE_EXCEEDED", errIDMaxFileSizeExceeded, http.StatusRequestEntityTooLarge)
	case errors.Is(err, drive.ErrNoFreeSpace):
		return newDriveError(
			"Cannot upload the file because you have no free space of drive.",
			"NO_FREE_SPACE", errIDNoFreeSpace, http.StatusBadRequest)
	case errors.Is(err, drive.ErrInvalidFileName):
		return newDriveError("Invalid file name.", "INVALID_FILE_NAME", errIDInvalidFileNameCreate, http.StatusBadRequest)
	case errors.Is(err, drive.ErrNoSuchFolder):
		// The upstream backend looks the folder up with a query that fails
		// when there is no such folder, so it answers with an internal error.
		return apierr.NewInternalError()
	case errors.Is(err, drive.ErrStoragePurposeNotFound), errors.Is(err, drive.ErrStoragePurposeAmbiguous):
		return apierr.NewInvalidParamWithReason("no unique enabled storage instance matches this purpose")
	case errors.Is(err, drive.ErrStorageInstanceChanged), errors.Is(err, drive.ErrStorageInstanceNotFound):
		return apierr.NewInvalidParamWithReason("the selected storage instance is no longer available")
	default:
		return err
	}
}

// driveDownload downloads a file into a temporary file.
//
// The rules are the ones of the upstream DownloadService, which stops at the
// size of the file and at the time of the request.
//
// The address is read with the guard of the private networks: an account that
// names the address of a service of the machine, or of the network of it, is
// an account that reads the service, because the answer of the fetch is stored
// as a file of the drive.
func driveDownload(ctx context.Context, req *api.Request, address string) (string, string, drive.ContentDigests, func(), error) {
	limit := req.Deps.Config.MaxFileSize
	if limit <= 0 {
		limit = 50 * 1024 * 1024
	}

	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext: netguard.New(req.Deps.Config.AllowedPrivateNetworks).DialContext,
		},
		// The address of the fetch is the address the caller named, and a
		// redirect is another address the caller did not name.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", "", drive.ContentDigests{}, nil, apierr.NewInvalidParam()
	}

	response, err := client.Do(request)
	if err != nil {
		return "", "", drive.ContentDigests{}, nil, apierr.NewInvalidParam()
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		// A redirect is answered as it is: the fetch reads the address the
		// caller named, and it does not follow the request to another one.
		return "", "", drive.ContentDigests{}, nil, apierr.NewInvalidParam()
	}

	out, err := os.CreateTemp("", "miuno-download-*")
	if err != nil {
		return "", "", drive.ContentDigests{}, nil, fmt.Errorf("drive: create the temporary file: %w", err)
	}

	md5Hash := md5.New()
	sha256Hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(out, md5Hash, sha256Hash), io.LimitReader(response.Body, limit+1))
	if err != nil {
		out.Close()
		_ = os.Remove(out.Name())
		return "", "", drive.ContentDigests{}, nil, fmt.Errorf("drive: download the file: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(out.Name())
		return "", "", drive.ContentDigests{}, nil, fmt.Errorf("drive: download the file: %w", err)
	}
	if written > limit {
		_ = os.Remove(out.Name())
		return "", "", drive.ContentDigests{}, nil, newDriveError(
			"Cannot upload the file because it exceeds the maximum file size.",
			"MAX_FILE_SIZE_EXCEEDED", errIDMaxFileSizeExceeded, http.StatusRequestEntityTooLarge)
	}

	name := driveNameOfURL(address)
	if disposition := response.Header.Get("Content-Disposition"); disposition != "" {
		if from, ok := driveNameOfDisposition(disposition); ok {
			name = from
		}
	}

	cleanup := func() { _ = os.Remove(out.Name()) }
	digests := drive.ContentDigests{Size: written, MD5: hex.EncodeToString(md5Hash.Sum(nil)), SHA256: hex.EncodeToString(sha256Hash.Sum(nil))}
	return name, out.Name(), digests, cleanup, nil
}

// driveNameOfURL returns the name of the file of an address.
//
// The rules are the ones of the upstream DownloadService, which takes the last
// part of the address of the file.
func driveNameOfURL(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}

	name := filepath.Base(parsed.Path)
	if name == "." || name == "/" {
		return ""
	}
	return name
}

// driveNameOfDisposition returns the name of the file of a header.
func driveNameOfDisposition(disposition string) (string, bool) {
	for _, part := range strings.Split(disposition, ";") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "filename=") {
			continue
		}

		name := strings.Trim(strings.TrimPrefix(part, "filename="), `"`)
		if name == "" {
			return "", false
		}
		return name, true
	}
	return "", false
}

// drivePackOptions completes the options of the packing of a file with the
// settings of the instance.
//
// The proxy of the media and the setting that sends the remote files through
// it live in the settings of the instance, and the video thumbnail generator
// lives in the configuration.
func drivePackOptions(ctx context.Context, req *api.Request, opts drive.PackOptions) drive.PackOptions {
	if req == nil || req.Deps == nil {
		return opts
	}
	if req.Deps.Config != nil {
		opts.VideoThumbnailGenerator = req.Deps.Config.VideoThumbnailGenerator
		opts.InstanceURL = strings.TrimSuffix(req.Deps.Config.URL, "/")
		opts.MediaProxy = req.Deps.Config.MediaProxy
	}
	if req.Deps.Meta != nil {
		if instance, err := req.Deps.Meta.Instance(ctx); err == nil {
			opts.ProxyRemoteFiles = instance.ProxyRemoteFiles
		}
	}
	return opts
}

// packDriveFiles renders the files of the drive in the packed form that the
// API returns.
func packDriveFiles(ctx context.Context, req *api.Request, files []*sqlc.DriveFile, opts drive.PackOptions) (any, error) {
	opts = drivePackOptions(ctx, req, opts)

	out := make([]any, 0, len(files))
	for _, file := range files {
		packed, err := drive.Pack(file, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// packDriveFile renders a file of the drive in the packed form that the API
// returns.
//
// The rules are the ones of the upstream DriveFileEntityService: the folder of
// the file is in the detailed form, and the user of the file is in the light
// form.
func packDriveFile(ctx context.Context, req *api.Request, file *sqlc.DriveFile, opts drive.PackOptions) (map[string]any, error) {
	opts = drivePackOptions(ctx, req, opts)

	packed, err := drive.Pack(file, opts)
	if err != nil {
		return nil, err
	}

	service := driveService(req)

	if opts.Detail && file.FolderID != nil {
		folder, err := service.FindFolderByID(ctx, *file.FolderID)
		if err != nil {
			return nil, err
		}
		if folder != nil {
			packedFolder, err := service.PackFolder(ctx, folder, true)
			if err != nil {
				return nil, err
			}
			packed["folder"] = packedFolder
		}
	}

	if opts.WithUser && file.UserID != nil {
		users := req.Deps.Users

		owner, err := users.FindByID(ctx, *file.UserID)
		if err != nil {
			return nil, err
		}
		if owner != nil {
			packedUser, err := users.Pack(ctx, owner, user.PackOptions{Schema: user.SchemaLite})
			if err != nil {
				return nil, err
			}
			packed["user"] = packedUser
		}
	}

	return packed, nil
}

// publishDriveUploadFinished tells the account that a file of an address is
// ready.
//
// The rules are the ones of the upstream drive/files/upload-from-url endpoint.
func publishDriveUploadFinished(userID, marker string, packed map[string]any) {
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   "urlUploadFinished",
			Body: map[string]any{
				"marker": marker,
				"file":   packed,
			},
		},
	})
}

// newDriveError renders an error of the drive endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newDriveError(message, code, id string, status int) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: status,
	}
}
