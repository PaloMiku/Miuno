/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	updatercore "github.com/PaloMiku/miuno/internal/core/updater"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/updater"
)

const (
	updaterStatusNotConfigured = "not_configured"
	updaterStatusNotInstalled  = "not_installed"
	updaterStatusReady         = "ready"
	updaterStatusIncompatible  = "incompatible"
	updaterStatusCheckFailed   = "check_failed"
	updaterRecentTaskLimit     = 20
)

// adminUpdaterStatus reports whether the optional local updater service is
// configured, installed and compatible, together with the durable task
// history of the instance. It never changes the installed release.
func adminUpdaterStatus(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	out := map[string]any{
		"currentVersion": appinfo.Version,
		"enabled":        false,
		"status":         updaterStatusNotConfigured,
		"channel":        "",
		"releaseSource":  "",
		"publicKeyCount": 0,
		"updater":        nil,
		"recentTasks":    []map[string]any{},
	}
	core := updaterCoreServiceOf(req)
	if core != nil {
		tasks, err := core.RecentTasks(ctx, updaterRecentTaskLimit)
		if err != nil {
			loggerOf(req).Warn("failed to read updater task history", "error", err)
		} else {
			out["recentTasks"] = updaterCoreTasksView(tasks)
		}
	}
	cfg := updaterConfigOf(req)
	if cfg == nil {
		return out, nil
	}
	out["enabled"] = cfg.Updater.Enabled
	out["channel"] = cfg.Updater.Channel
	out["releaseSource"] = cfg.Updater.ReleaseSource
	out["publicKeyCount"] = len(cfg.Updater.PublicKeys)
	if !cfg.Updater.Enabled {
		return out, nil
	}

	probeCtx, cancel := context.WithTimeout(ctx, updater.DefaultTimeout)
	defer cancel()
	status, err := updater.NewClient(cfg.Updater.Socket).Status(probeCtx)
	if err != nil {
		out["status"] = updaterFailureStatus(req, err)
		return out, nil
	}

	publicKeys := make([]map[string]any, 0, len(status.PublicKeys))
	for _, key := range status.PublicKeys {
		publicKeys = append(publicKeys, map[string]any{
			"id":        key.ID,
			"algorithm": key.Algorithm,
		})
	}
	capabilities := append([]string{}, status.Capabilities...)
	out["status"] = updaterStatusReady
	out["updater"] = map[string]any{
		"version":       status.UpdaterVersion,
		"protocol":      updater.ProtocolVersion,
		"channel":       status.Channel,
		"releaseSource": status.ReleaseSource,
		"publicKeys":    publicKeys,
		"capabilities":  capabilities,
	}
	if core == nil {
		out["recentTasks"] = updaterTasksView(status.Tasks)
		return out, nil
	}
	if err := core.ReconcileWithStatus(ctx, status.Tasks); err != nil {
		loggerOf(req).Warn("failed to reconcile updater task history", "error", err)
	} else if tasks, err := core.RecentTasks(ctx, updaterRecentTaskLimit); err != nil {
		loggerOf(req).Warn("failed to read reconciled updater task history", "error", err)
	} else {
		out["recentTasks"] = updaterCoreTasksView(tasks)
	}
	return out, nil
}

func updaterChannel(req *api.Request, defaultChannel string) (string, error) {
	channel, err := optionalStringParam(req.Params, "channel")
	if err != nil {
		return "", err
	}
	if channel == nil {
		return defaultChannel, nil
	}
	if !updater.ValidChannel(*channel) {
		return "", apierr.NewInvalidParamWithReason("invalid release channel")
	}
	return *channel, nil
}

// adminUpdaterReleases lists the signed releases the local updater verified.
// Reading it never downloads or applies a release.
func adminUpdaterReleases(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	out := map[string]any{
		"status":   updaterStatusNotConfigured,
		"channel":  "",
		"releases": []map[string]any{},
	}
	cfg := updaterConfigOf(req)
	if cfg == nil {
		return out, nil
	}
	channel, err := updaterChannel(req, cfg.Updater.Channel)
	if err != nil {
		return nil, err
	}
	out["channel"] = channel
	if !cfg.Updater.Enabled {
		return out, nil
	}

	probeCtx, cancel := context.WithTimeout(ctx, updater.DefaultTimeout)
	defer cancel()
	result, err := updater.NewClient(cfg.Updater.Socket).Releases(probeCtx, channel)
	if err != nil {
		out["status"] = updaterFailureStatus(req, err)
		return out, nil
	}
	releases := make([]map[string]any, 0, len(result.Releases))
	for _, release := range result.Releases {
		releases = append(releases, updaterReleaseView(release))
	}
	out["status"] = updaterStatusReady
	out["releases"] = releases
	return out, nil
}

// adminUpdaterCheck asks the local updater to verify the signed releases
// of the selected channel. It never downloads or applies a package.
func adminUpdaterCheck(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}
	out := map[string]any{
		"currentVersion":  appinfo.Version,
		"enabled":         false,
		"status":          updaterStatusNotConfigured,
		"channel":         "",
		"releaseSource":   "",
		"checkedAt":       nil,
		"signatureValid":  nil,
		"updateAvailable": false,
		"release":         nil,
		"releases":        []map[string]any{},
		"errorCode":       nil,
		"errorMessage":    nil,
	}
	cfg := updaterConfigOf(req)
	if cfg == nil {
		return out, nil
	}
	out["enabled"] = cfg.Updater.Enabled
	channel, err := updaterChannel(req, cfg.Updater.Channel)
	if err != nil {
		return nil, err
	}
	out["channel"] = channel
	out["releaseSource"] = cfg.Updater.ReleaseSource
	if !cfg.Updater.Enabled {
		return out, nil
	}
	core := updaterCoreServiceOf(req)
	if core == nil {
		out["status"] = updaterStatusNotInstalled
		return out, nil
	}
	checkCtx, cancel := context.WithTimeout(ctx, updater.OnlineCheckTimeout+5*time.Second)
	defer cancel()
	result, err := core.CheckUpdates(checkCtx, channel)
	if err != nil {
		code := updatercore.CodeOf(err)
		switch code {
		case updatercore.CodeNotConfigured:
			out["status"] = updaterStatusNotConfigured
			return out, nil
		case updatercore.CodeUpdaterUnavailable:
			loggerOf(req).Warn("updater service is not available for check", "error", err)
			out["status"] = updaterStatusNotInstalled
			return out, nil
		case updatercore.CodeUpdaterIncompatible:
			loggerOf(req).Warn("updater service is incompatible for check", "error", err)
			out["status"] = updaterStatusIncompatible
			return out, nil
		}
		if code == "" {
			code = "check_failed"
		}
		loggerOf(req).Warn("online updater check failed", "code", code, "error", err)
		out["status"] = updaterStatusCheckFailed
		out["errorCode"] = code
		out["errorMessage"] = updaterCheckErrorMessage(err)
		return out, nil
	}
	out["status"] = updaterStatusReady
	out["checkedAt"] = result.CheckedAt
	out["signatureValid"] = result.SignatureValid
	if result.Channel != "" {
		out["channel"] = result.Channel
	}
	if result.ReleaseSource != "" {
		out["releaseSource"] = result.ReleaseSource
	}
	releases := make([]map[string]any, 0, len(result.Releases))
	for _, release := range result.Releases {
		releases = append(releases, updaterReleaseView(release))
	}
	out["releases"] = releases
	if result.Release != nil {
		out["release"] = updaterReleaseView(*result.Release)
		comparison, err := updater.CompareVersions(result.Release.Version, appinfo.Version)
		if err != nil {
			loggerOf(req).Warn("failed to compare checked release version", "version", result.Release.Version, "error", err)
		} else if comparison > 0 {
			out["updateAvailable"] = true
		}
	}
	return out, nil
}

func updaterReleaseView(release updater.Release) map[string]any {
	return map[string]any{
		"version":                     release.Version,
		"channel":                     release.Channel,
		"packageUrl":                  release.PackageURL,
		"sha256":                      release.SHA256,
		"size":                        release.Size,
		"minSupportedVersion":         release.MinSupportedVersion,
		"migrationRollbackCompatible": release.MigrationRollbackCompatible,
		"releaseNotes":                release.ReleaseNotes,
	}
}

func updaterCheckErrorMessage(err error) string {
	var operationError *updatercore.Error
	if errors.As(err, &operationError) && strings.TrimSpace(operationError.Message) != "" {
		return operationError.Message
	}
	return "local updater check failed"
}

// adminUpdaterCreateTask records an explicit upgrade or rollback request and
// starts the bounded preparation in the core before submitting it to the
// local updater. Only administrators may call it.
func adminUpdaterCreateTask(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}
	kind, err := requiredStringParam(req.Params, "kind")
	if err != nil {
		return nil, err
	}
	version, err := requiredStringParam(req.Params, "version")
	if err != nil {
		return nil, err
	}
	manifestPath, err := optionalStringParam(req.Params, "manifestPath")
	if err != nil {
		return nil, err
	}
	packagePath, err := optionalStringParam(req.Params, "packagePath")
	if err != nil {
		return nil, err
	}
	source, err := optionalStringParam(req.Params, "source")
	if err != nil {
		return nil, err
	}
	channel, err := updaterChannel(req, "")
	if err != nil {
		return nil, err
	}
	input := updatercore.CreateTaskInput{Kind: kind, Version: version, Channel: channel}
	if manifestPath != nil {
		input.ManifestPath = *manifestPath
	}
	if packagePath != nil {
		input.PackagePath = *packagePath
	}
	if source != nil {
		input.Source = *source
	}
	core := updaterCoreServiceOf(req)
	if core == nil {
		return nil, apierr.NewUnavailable("Local updater")
	}
	task, err := core.CreateTask(ctx, me.ID, input)
	if err != nil {
		return nil, updaterOperationError(req, err)
	}
	return updaterCoreTaskView(task), nil
}

// adminUpdaterTask returns one durable updater task and its append-only audit
// records. History remains visible after the core restarts.
func adminUpdaterTask(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}
	taskID, err := requiredStringParam(req.Params, "taskId")
	if err != nil {
		return nil, err
	}
	core := updaterCoreServiceOf(req)
	if core == nil {
		return nil, apierr.NewUnavailable("Local updater")
	}
	task, audit, err := core.TaskDetail(ctx, taskID)
	if err != nil {
		return nil, updaterOperationError(req, err)
	}
	return map[string]any{
		"task":  updaterCoreTaskView(task),
		"audit": updaterAuditView(audit),
	}, nil
}

func updaterConfigOf(req *api.Request) *config.Config {
	if req.Deps == nil {
		return nil
	}
	return req.Deps.Config
}

func updaterCoreServiceOf(req *api.Request) *updatercore.Service {
	if req.Deps == nil {
		return nil
	}
	return req.Deps.Updater
}

func updaterOperationError(req *api.Request, err error) error {
	code := updatercore.CodeOf(err)
	logger := loggerOf(req)
	logger.Warn("updater operation refused", "code", code, "error", err)
	switch code {
	case updatercore.CodeInvalidParams, updatercore.CodeNotFound:
		return apierr.NewInvalidParamWithReason(err.Error())
	case updatercore.CodeNotConfigured, updatercore.CodeUpdaterUnavailable,
		updatercore.CodeUpdaterIncompatible, updatercore.CodeUpdaterFailed:
		return apierr.NewUnavailable("Local updater")
	case updatercore.CodeTaskActive:
		return &apierr.APIError{
			Message:        err.Error(),
			Code:           "UPDATER_TASK_ACTIVE",
			ID:             apierr.ErrIDVersionConflict,
			Kind:           apierr.KindClient,
			HTTPStatusCode: http.StatusConflict,
		}
	default:
		return err
	}
}

func updaterFailureStatus(req *api.Request, err error) string {
	logger := loggerOf(req)
	switch {
	case errors.Is(err, updater.ErrUnavailable):
		logger.Warn("updater service is not available", "error", err)
		return updaterStatusNotInstalled
	case errors.Is(err, updater.ErrIncompatible):
		logger.Warn("updater service is incompatible", "error", err)
		return updaterStatusIncompatible
	default:
		logger.Warn("updater request failed", "error", err)
		return updaterStatusIncompatible
	}
}

func updaterCoreTasksView(tasks []updatercore.Task) []map[string]any {
	out := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, updaterCoreTaskView(task))
	}
	return out
}

func updaterCoreTaskView(task updatercore.Task) map[string]any {
	view := map[string]any{
		"id":             task.ID,
		"kind":           task.Kind,
		"state":          task.State,
		"fromVersion":    task.FromVersion,
		"toVersion":      task.ToVersion,
		"channel":        task.Channel,
		"operatorId":     task.OperatorID,
		"manifestSha256": task.ManifestSHA256,
		"packageSha256":  task.PackageSHA256,
		"backupPath":     optionalStringValue(task.BackupPath),
		"errorCode":      optionalStringValue(task.ErrorCode),
		"createdAt":      task.CreatedAt,
		"updatedAt":      task.UpdatedAt,
		"startedAt":      optionalStringValue(task.StartedAt),
		"finishedAt":     optionalStringValue(task.FinishedAt),
	}
	if task.RecoveryInstructions != "" {
		view["recoveryInstructions"] = task.RecoveryInstructions
	}
	return view
}

func updaterAuditView(records []updatercore.Audit) []map[string]any {
	out := make([]map[string]any, 0, len(records))
	for _, record := range records {
		detail := any(record.Detail)
		if len(record.Detail) == 0 {
			detail = nil
		}
		out = append(out, map[string]any{
			"id":          record.ID,
			"taskId":      record.TaskID,
			"actorUserId": optionalStringValue(record.ActorUserID),
			"action":      record.Action,
			"fromState":   record.FromState,
			"toState":     record.ToState,
			"errorCode":   optionalStringValue(record.ErrorCode),
			"detail":      detail,
			"createdAt":   record.CreatedAt,
		})
	}
	return out
}

func optionalStringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func updaterTasksView(tasks []updater.TaskSummary) []map[string]any {
	out := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		var backupPath any
		if task.BackupPath != "" {
			backupPath = task.BackupPath
		}
		view := map[string]any{
			"id":             task.ID,
			"kind":           task.Kind,
			"state":          task.State,
			"fromVersion":    task.FromVersion,
			"toVersion":      task.ToVersion,
			"channel":        "",
			"operatorId":     "",
			"manifestSha256": task.ManifestSHA256,
			"packageSha256":  task.PackageSHA256,
			"backupPath":     backupPath,
			"errorCode":      optionalStringValue(task.ErrorCode),
			"createdAt":      task.CreatedAt,
			"updatedAt":      task.UpdatedAt,
			"startedAt":      nil,
			"finishedAt":     nil,
		}
		if task.RecoveryInstructions != "" {
			view["recoveryInstructions"] = task.RecoveryInstructions
		}
		out = append(out, view)
	}
	return out
}
