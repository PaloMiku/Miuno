/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/avatardecoration"
	"github.com/PaloMiku/miuno/internal/core/export"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// miunoAvatarDecorationsImportZip imports the avatar decorations of an archive
// and answers with what the import did.
func miunoAvatarDecorationsImportZip(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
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
	if int64(file.Size) > avatardecoration.ImportArchiveSizeLimit {
		return nil, apierr.NewInvalidParamWithReason("The archive is bigger than the import accepts.")
	}

	content, err := files.ReadOriginal(ctx, file, avatardecoration.ImportArchiveSizeLimit)
	if err != nil {
		return nil, err
	}

	service := avatardecoration.New(req.Deps.Pool, req.Deps.Queries)
	result, err := service.Import(ctx, avatardecoration.ImportOptions{
		Content: content,
		Files:   files,
	})
	if err != nil {
		return nil, err
	}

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

	loggerOf(req).Info("the avatar decorations are imported",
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
		"total":    result.Imported + result.Skipped + result.Failed,
		"errors":   failures,
		"warnings": warnings,
	}, nil
}

// miunoAvatarDecorationsExport exports the avatar decorations into the drive
// of the caller and answers with the archive.
func miunoAvatarDecorationsExport(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	result, err := req.Deps.Exports.AvatarDecorations(ctx, export.AvatarDecorationsOptions{User: me})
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
