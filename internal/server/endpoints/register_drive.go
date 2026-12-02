/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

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
