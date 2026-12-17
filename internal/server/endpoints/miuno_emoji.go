/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/export"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// miunoEmojiImportZip imports the custom emojis of an archive and answers with
// what the import did.
//
// The endpoint of the upstream namespace (admin/emoji/import-zip) answers with
// no body: the upstream backend hands the archive to a background work, and the
// caller cannot learn whether an entry of it came in. The port does the work
// while the request runs, so the result is there to be answered; this endpoint
// answers it rather than change the answer of the compatible endpoint.
func miunoEmojiImportZip(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	files := req.Deps.Drives

	file, err := files.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil || file.AccessKey == nil {
		return nil, apierr.NewInvalidParamWithReason("The archive is not there.")
	}
	if int64(file.Size) > emoji.ImportArchiveSizeLimit {
		return nil, apierr.NewInvalidParamWithReason("The archive is bigger than the import accepts.")
	}

	content, err := files.ReadOriginal(ctx, file, emoji.ImportArchiveSizeLimit)
	if err != nil {
		return nil, err
	}

	result, err := req.Deps.Emojis.Import(ctx, emoji.ImportOptions{
		Content: content,
		Files:   files,
	})
	if err != nil {
		return nil, err
	}

	// The reasons of the entries that did not come in travel with the counts:
	// a caller that only reads the counts cannot tell a name that already
	// exists from an image the archive does not hold.
	failures := make([]any, 0, len(result.Errors))
	for _, failure := range result.Errors {
		failures = append(failures, map[string]any{
			"fileName": failure.FileName,
			"name":     failure.Name,
			"reason":   failure.Reason,
		})
	}
	warnings := make([]any, 0, len(result.Warnings))
	for _, warning := range result.Warnings {
		warnings = append(warnings, map[string]any{
			"fileName": warning.FileName,
			"name":     warning.Name,
			"reason":   warning.Reason,
		})
	}

	loggerOf(req).Info("the custom emojis are imported",
		"imported", result.Imported,
		"replaced", result.Replaced,
		"skipped", result.Skipped,
		"failed", result.Failed,
		"userId", me.ID)

	return map[string]any{
		"imported": result.Imported,
		"replaced": result.Replaced,
		"skipped":  result.Skipped,
		"failed":   result.Failed,
		// Replaced is a part of Imported, so it is not added again.
		"total":    result.Imported + result.Skipped + result.Failed,
		"errors":   failures,
		"warnings": warnings,
	}, nil
}

// miunoEmojiExport exports the custom emojis into the drive of the caller and
// answers with the archive.
//
// The endpoint of the upstream namespace (export-custom-emojis) answers with no
// body and tells the account with a notification. The archive is written while
// the request runs in the port, so this endpoint names the file the caller may
// download rather than leave the caller to find it in the drive.
func miunoEmojiExport(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	result, err := req.Deps.Exports.CustomEmojis(ctx, export.CustomEmojisOptions{User: me})
	if err != nil {
		return nil, err
	}
	if result.File == nil {
		return nil, apierr.NewInternalError()
	}

	failures := make([]any, 0, len(result.Failures))
	for _, failure := range result.Failures {
		failures = append(failures, map[string]any{
			"fileName": failure.FileName,
			"name":     failure.Name,
			"reason":   failure.Reason,
		})
	}

	return map[string]any{
		"fileId":   result.File.ID,
		"url":      result.File.URL,
		"name":     result.File.Name,
		"exported": result.Exported,
		"missing":  result.Missing,
		"failures": failures,
	}, nil
}
