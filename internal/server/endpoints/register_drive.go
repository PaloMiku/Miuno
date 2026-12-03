/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerDrive adds the endpoints of the files of the drive of an account.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerDrive(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "drive",
		Tags:              []string{"drive", "account"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Show the capacity and the usage of the drive of the authenticated user.",
		Handler:           driveEndpoint,
	})

	r.Register(api.Spec{
		Name:              "drive/files",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "List the files of the drive of the authenticated user.",
		Handler:           driveFiles,
	})

	r.Register(api.Spec{
		Name:              "drive/files/create",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		ProhibitMoved:     true,
		RequireFile:       true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 120},
		Description:       "Upload a new drive file.",
		Handler:           driveFilesCreate,
	})

	r.Register(api.Spec{
		Name:              "drive/files/show",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Show the properties of a drive file.",
		Handler:           driveFilesShow,
	})

	r.Register(api.Spec{
		Name:              "drive/files/delete",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		Description:       "Delete an existing drive file.",
		Handler:           driveFilesDelete,
	})

	r.Register(api.Spec{
		Name:              "drive/files/update",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		Description:       "Update the properties of a drive file.",
		Handler:           driveFilesUpdate,
	})

	r.Register(api.Spec{
		Name:              "drive/files/find",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Search for a drive file by the given parameters.",
		Handler:           driveFilesFind,
	})

	r.Register(api.Spec{
		Name:              "drive/files/find-by-hash",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Search for a drive file by a hash of the contents.",
		Handler:           driveFilesFindByHash,
	})

	r.Register(api.Spec{
		Name:              "drive/files/check-existence",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Check if a given file exists.",
		Handler:           driveFilesCheckExistence,
	})

	r.Register(api.Spec{
		Name:              "drive/files/move-bulk",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		Description:       "Move drive files into a folder.",
		Handler:           driveFilesMoveBulk,
	})

	r.Register(api.Spec{
		Name:              "drive/files/upload-from-url",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 60},
		Description:       "Request the server to download a new drive file from the specified URL.",
		Handler:           driveFilesUploadFromURL,
	})

	r.Register(api.Spec{
		Name: "drive/uploads/create", Tags: []string{"drive"},
		Native:        api.NativeRoute{Method: "POST", Path: "/drive/uploads/create"},
		AppPermission: "write:drive", RequireCredential: true, ProhibitMoved: true,
		Limit:       &api.Limit{Duration: time.Hour, Max: 60},
		Description: "Create a resumable Drive upload session.",
		Response:    api.JSON(uploadSessionSchema()), Handler: driveUploadsCreate,
	})
	r.Register(api.Spec{
		Name: "drive/uploads/status", Tags: []string{"drive"},
		Native:        api.NativeRoute{Method: "GET", Path: "/drive/uploads/{uploadId}"},
		AppPermission: "read:drive", RequireCredential: true, AllowGet: true,
		Description: "Read the resumable upload progress owned by the authenticated user.",
		Response:    api.JSON(uploadSessionSchema()), Handler: driveUploadsStatus,
	})
	r.Register(api.Spec{
		Name: "drive/uploads/part", Tags: []string{"drive"},
		Native:        api.NativeRoute{Method: "POST", Path: "/drive/uploads/{uploadId}/parts/{partNumber}"},
		AppPermission: "write:drive", RequireCredential: true, ProhibitMoved: true,
		RequireFile: true, MaxFileSize: drive.UploadPartSizeBytes,
		Limit:       &api.Limit{Duration: time.Hour, Max: 2048},
		Description: "Upload one bounded part of a resumable Drive upload.",
		Response: api.JSON(api.Object(map[string]api.Schema{
			"number": api.Integer(), "size": api.Integer(), "sha256": api.String(),
		})), Handler: driveUploadsPart,
	})
	r.Register(api.Spec{
		Name: "drive/uploads/complete", Tags: []string{"drive"},
		Native:        api.NativeRoute{Method: "POST", Path: "/drive/uploads/{uploadId}/complete"},
		AppPermission: "write:drive", RequireCredential: true, ProhibitMoved: true,
		Limit:       &api.Limit{Duration: time.Hour, Max: 60},
		Description: "Verify and finish a resumable Drive upload.",
		Response:    api.JSON(api.Any()), Handler: driveUploadsComplete,
	})
	r.Register(api.Spec{
		Name: "drive/uploads/cancel", Tags: []string{"drive"},
		Native:        api.NativeRoute{Method: "POST", Path: "/drive/uploads/{uploadId}/cancel"},
		AppPermission: "write:drive", RequireCredential: true,
		Limit:       &api.Limit{Duration: time.Hour, Max: 60},
		Description: "Cancel a resumable Drive upload owned by the authenticated user.",
		Response:    api.JSON(api.Object(map[string]api.Schema{"canceled": api.Boolean()})), Handler: driveUploadsCancel,
	})

	r.Register(api.Spec{
		Name:              "drive/files/attached-notes",
		Tags:              []string{"drive", "notes"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Find the notes to which the given file is attached.",
		Handler:           driveFilesAttachedNotes,
	})

	r.Register(api.Spec{
		Name:              "drive/folders",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "List the folders of the drive of the authenticated user.",
		Handler:           driveFolders,
	})

	r.Register(api.Spec{
		Name:              "drive/folders/create",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 10},
		Description:       "Create a new drive folder.",
		Handler:           driveFoldersCreate,
	})

	r.Register(api.Spec{
		Name:              "drive/folders/show",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Show the properties of a drive folder.",
		Handler:           driveFoldersShow,
	})

	r.Register(api.Spec{
		Name:              "drive/folders/delete",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		Description:       "Delete an existing drive folder.",
		Handler:           driveFoldersDelete,
	})

	r.Register(api.Spec{
		Name:              "drive/folders/find",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "Search for a drive folder by the given parameters.",
		Handler:           driveFoldersFind,
	})

	r.Register(api.Spec{
		Name:              "drive/folders/update",
		Tags:              []string{"drive"},
		AppPermission:     "write:drive",
		RequireCredential: true,
		Description:       "Update the properties of a drive folder.",
		Handler:           driveFoldersUpdate,
	})

	r.Register(api.Spec{
		Name:              "drive/stream",
		Tags:              []string{"drive"},
		AppPermission:     "read:drive",
		RequireCredential: true,
		Description:       "List every file of the drive of the authenticated user.",
		Handler:           driveStream,
	})
}

func uploadSessionSchema() api.Schema {
	return api.Object(map[string]api.Schema{
		"uploadId": api.String(), "state": api.String(), "size": api.Integer(),
		"partSize": api.Integer(), "totalParts": api.Integer(), "fileId": api.String(),
		"expiresAt": api.String(),
		"parts": api.ArrayOf(api.Object(map[string]api.Schema{
			"number": api.Integer(), "size": api.Integer(), "sha256": api.String(),
		})),
	})
}
