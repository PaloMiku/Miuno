/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/backup"
	"github.com/PaloMiku/miuno/internal/core/remoteuser"
	"github.com/PaloMiku/miuno/internal/core/webfinger"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the import endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchFileImportFollowing       = "b98644cf-a5ac-4277-a502-0b8054a709a3"
	errIDUnexpectedFileTypeImportFollow  = "660f3599-bce0-4f95-9dde-311fd841c183"
	errIDTooBigFileImportFollowing       = "dee9d4ed-ad07-43ed-8b34-b2856398bc60"
	errIDEmptyFileImportFollowing        = "31a1b42c-06f7-42ae-8a38-a661c5c9f691"
	errIDNoSuchFileImportBlocking        = "ebb53e5f-6574-9c0c-0b92-7ca6def56d7e"
	errIDUnexpectedFileTypeImportBlockin = "b6fab7d6-d945-d67c-dfdb-32da1cd12cfe"
	errIDTooBigFileImportBlocking        = "b7fbf0b1-aeef-3b21-29ef-fadd4cb72ccf"
	errIDEmptyFileImportBlocking         = "6f3a4dcc-f060-a707-4950-806fbdbe60d6"
	errIDNoSuchFileImportMuting          = "e674141e-bd2a-ba85-e616-aefb187c9c2a"
	errIDUnexpectedFileTypeImportMuting  = "568c6e42-c86c-ba09-c004-517f83f9f1a8"
	errIDTooBigFileImportMuting          = "9b4ada6d-d7f7-0472-0713-4f558bd1ec9c"
	errIDEmptyFileImportMuting           = "d2f12af1-e7b4-feac-86a3-519548f2728e"
	errIDNoSuchFileImportUserList        = "ea9cc34f-c415-4bc6-a6fe-28ac40357049"
	errIDUnexpectedFileTypeImportList    = "a3c9edda-dd9b-4596-be6a-150ef813745c"
	errIDTooBigFileImportUserList        = "ae6e7a22-971b-4b52-b2be-fc0b9b121fe9"
	errIDEmptyFileImportUserList         = "99efe367-ce6e-4d44-93f8-5fae7b040356"
)

// The limits of the size of the file of an import.
//
// The rules are the ones of the upstream import endpoints: the file of an
// import may not be bigger than sixty four kilobytes, and the file of an
// account that moved may be as big as thirty two megabytes.
const (
	importFileSizeLimit      = 64 * 1024
	importFileSizeLimitMoved = 32 * 1024 * 1024
)

// iExportBlocking writes the blocked accounts of the caller to a file of the
// drive.
//
// The rules are the ones of the upstream i/export-blocking endpoint.
func iExportBlocking(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityBlocking)
}

// iExportClips writes the clips of the caller to a file of the drive.
//
// The rules are the ones of the upstream i/export-clips endpoint.
func iExportClips(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityClip)
}

// iExportFavorites writes the favorites of the caller to a file of the drive.
//
// The rules are the ones of the upstream i/export-favorites endpoint.
func iExportFavorites(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityFavorite)
}

// iExportFollowing writes the accounts the caller follows to a file of the
// drive.
//
// The rules are the ones of the upstream i/export-following endpoint.
func iExportFollowing(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityFollowing)
}

// iExportMute writes the muted accounts of the caller to a file of the drive.
//
// The rules are the ones of the upstream i/export-mute endpoint.
func iExportMute(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityMuting)
}

// iExportNotes writes the notes of the caller to a file of the drive.
//
// The rules are the ones of the upstream i/export-notes endpoint.
func iExportNotes(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityNote)
}

// iExportUserLists writes the lists of accounts of the caller to a file of the
// drive.
//
// The rules are the ones of the upstream i/export-user-lists endpoint.
func iExportUserLists(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityUserList)
}

// iImportBlocking makes the blocked accounts of a file of the drive.
//
// The rules are the ones of the upstream i/import-blocking endpoint.
func iImportBlocking(ctx context.Context, req *api.Request) (any, error) {
	return importBackup(ctx, req, backup.ImportBlocking, importErrors{
		noSuchFile: errIDNoSuchFileImportBlocking,
		emptyFile:  errIDEmptyFileImportBlocking,
		tooBigFile: errIDTooBigFileImportBlocking,
	})
}

// iImportFollowing makes the accounts the caller follows out of a file of the
// drive.
//
// The rules are the ones of the upstream i/import-following endpoint.
func iImportFollowing(ctx context.Context, req *api.Request) (any, error) {
	return importBackup(ctx, req, backup.ImportFollowing, importErrors{
		noSuchFile: errIDNoSuchFileImportFollowing,
		emptyFile:  errIDEmptyFileImportFollowing,
		tooBigFile: errIDTooBigFileImportFollowing,
	})
}

// iImportMuting makes the muted accounts of a file of the drive.
//
// The rules are the ones of the upstream i/import-muting endpoint.
func iImportMuting(ctx context.Context, req *api.Request) (any, error) {
	return importBackup(ctx, req, backup.ImportMuting, importErrors{
		noSuchFile: errIDNoSuchFileImportMuting,
		emptyFile:  errIDEmptyFileImportMuting,
		tooBigFile: errIDTooBigFileImportMuting,
	})
}

// iImportUserLists makes the lists of accounts of a file of the drive.
//
// The rules are the ones of the upstream i/import-user-lists endpoint: the
// file has to belong to the caller, it may not be empty, and it may not be
// bigger than sixty four kilobytes.
func iImportUserLists(ctx context.Context, req *api.Request) (any, error) {
	return importBackup(ctx, req, backup.ImportUserList, importErrors{
		noSuchFile: errIDNoSuchFileImportUserList,
		emptyFile:  errIDEmptyFileImportUserList,
		tooBigFile: errIDTooBigFileImportUserList,
	})
}

// exportBackup writes the data of the caller to a file of the drive.
//
// The rules are the ones of the upstream export endpoints: the export is made
// at once, and the account is told about the file of it with a notification.
func exportBackup(ctx context.Context, req *api.Request, entity string) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts := backup.ExportOptions{User: me, Entity: entity}

	// The accounts the caller follows may leave the muted accounts and the
	// accounts that have been quiet for long out of the export.
	if entity == backup.EntityFollowing {
		excludeMuting, err := boolParam(req.Params, "excludeMuting")
		if err != nil {
			return nil, err
		}
		if excludeMuting != nil {
			opts.ExcludeMuting = *excludeMuting
		}

		excludeInactive, err := boolParam(req.Params, "excludeInactive")
		if err != nil {
			return nil, err
		}
		if excludeInactive != nil {
			opts.ExcludeInactive = *excludeInactive
		}
	}

	service := req.Deps.Backups
	if _, err := service.Export(ctx, opts); err != nil {
		return nil, err
	}

	return nil, nil
}

// importBackup reads the data of the caller out of a file of the drive.
//
// The rules are the ones of the upstream import endpoints: the file has to
// belong to the caller, it may not be empty, and it may not be too big.
func importBackup(ctx context.Context, req *api.Request, entity string, ids importErrors) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	content, err := importFile(ctx, req, me, fileID, ids)
	if err != nil {
		return nil, err
	}

	withReplies, err := boolParam(req.Params, "withReplies")
	if err != nil {
		return nil, err
	}

	policies, err := req.Deps.Users.PoliciesOf(ctx, &me.ID)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Backups
	prepareImport(ctx, req, service)

	if err := service.Import(ctx, backup.ImportOptions{
		User:        me,
		Entity:      entity,
		Content:     content,
		WithReplies: withReplies,
		ListLimit:   int(policyNumber(policies, "userListLimit")),
		MemberLimit: int(policyNumber(policies, "userEachUserListsLimit")),
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// prepareImport gives an import the resolver of the accounts of the other
// instances.
//
// The upstream backend resolves the accounts in the workers of the import, and
// it asks the other instance for an account it does not know.
func prepareImport(_ context.Context, req *api.Request, service *backup.Service) {
	service.Resolver = &remoteuser.Service{
		Pool:        req.Deps.Pool,
		Host:        hostOfConfig(req),
		InstanceURL: instanceURLOfConfig(req),
		WebFinger:   webfinger.NewClient(newFederationResolver(req).client, federationAllowHTTP(req)),
		Persons: &activitypub.PersonService{
			Host:        hostOfConfig(req),
			InstanceURL: instanceURLOfConfig(req),
			Accounts:    &activitypub.SQLPersonStore{Pool: req.Deps.Pool},
			Resolver:    newFederationResolver(req),
		},
	}
}

// importErrors holds the identifiers of the errors of an import endpoint.
type importErrors struct {
	// noSuchFile names the file that is not there.
	noSuchFile string
	// emptyFile names the file that holds nothing.
	emptyFile string
	// tooBigFile names the file that is too big.
	tooBigFile string
}

// importFile reads the file of an import.
//
// The rules are the ones of the upstream import endpoints: the file has to
// belong to the caller, it may not be empty, and it may not be too big.
func importFile(ctx context.Context, req *api.Request, me *sqlc.User, fileID string, ids importErrors) ([]byte, error) {
	service := driveService(req)

	file, err := service.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil || file.UserID == nil || *file.UserID != me.ID {
		return nil, newBackupError("No such file.", "NO_SUCH_FILE", ids.noSuchFile)
	}

	if file.Size == 0 {
		return nil, newBackupError("That file is empty.", "EMPTY_FILE", ids.emptyFile)
	}

	// The upstream backend limits the size of the file of an import. The file
	// of an account that moved may be bigger.
	//
	// The port has no account move yet, so the account itself tells whether
	// it moved.
	if ids.tooBigFile != "" {
		limit := int64(importFileSizeLimit)
		if sqlc.HasMoment(me.MovedAt) && time.Since(sqlc.Moment(me.MovedAt)) < 2*time.Hour {
			limit = importFileSizeLimitMoved
		}
		if int64(file.Size) > limit {
			return nil, newBackupError("That file is too big.", "TOO_BIG_FILE", ids.tooBigFile)
		}
	}

	if file.AccessKey == nil {
		return nil, newBackupError("No such file.", "NO_SUCH_FILE", ids.noSuchFile)
	}

	return service.ReadOriginal(ctx, file, int64(file.Size))
}

// policyNumber reads a number out of the policies of an account.
func policyNumber(policies map[string]any, name string) float64 {
	switch value := policies[name].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	default:
		return 0
	}
}

// newBackupError renders an error of the import endpoints.
func newBackupError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
