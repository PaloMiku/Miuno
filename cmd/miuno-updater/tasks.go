/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/PaloMiku/miuno/internal/updater"
)

// HelperStatus is the JSON answer printed by the privileged helper's status action.
type HelperStatus struct {
	ServiceActive  bool   `json:"serviceActive"`
	Healthy        bool   `json:"healthy"`
	CurrentRelease string `json:"currentRelease"`
	RunningVersion string `json:"runningVersion"`
	Detail         string `json:"detail,omitempty"`
}

type storedTask struct {
	Summary                     updater.TaskSummary
	Channel                     string
	Source                      string
	ReleaseSource               string
	ManifestPath                string
	PackagePath                 string
	BackupPath                  string
	ManifestSHA256              string
	PackageSHA256               string
	MigrationRollbackCompatible bool
	// PreviousRelease is the release directory that was active before an
	// upgrade switched releases. It may be a timestamped deploy directory or
	// an adopted legacy directory rather than the version string.
	PreviousRelease string
	// RollbackRelease is the release directory to activate for a rollback task.
	RollbackRelease string
}

type taskDiskState struct {
	Tasks []*storedTask `json:"tasks"`
}

func (s *service) loadTasks() error {
	path := filepath.Join(s.stateDir, "tasks.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.tasks = map[string]*storedTask{}
		return nil
	}
	if err != nil {
		return fmt.Errorf("read persisted updater tasks: %w", err)
	}
	var disk taskDiskState
	if err := json.Unmarshal(data, &disk); err != nil {
		return fmt.Errorf("parse persisted updater tasks: %w", err)
	}
	s.tasks = make(map[string]*storedTask, len(disk.Tasks))
	for _, task := range disk.Tasks {
		if task == nil || task.Summary.ID == "" {
			continue
		}
		wasTerminal := taskTerminal(task.Summary.State)
		if !wasTerminal {
			now := time.Now().UTC().Format(time.RFC3339)
			task.Summary.State = updater.TaskStateFailed
			task.Summary.ErrorCode = stringPointer("manual_recovery_required")
			task.Summary.UpdatedAt = now
			task.Summary.RecoveryInstructions = recoveryInstructions(s.taskBackupPath(task), "updater restarted while a task was active")
		}
		s.tasks[task.Summary.ID] = task
		if wasTerminal {
			// A non-terminal task may still have an orphaned privileged helper
			// reading its staged release. Keep that directory until a later restart.
			s.cleanupStaged(task.Summary.ID)
			s.cleanupTaskInput(task.Summary.ID)
		}
	}
	return s.saveTasksLocked()
}

func taskTerminal(state string) bool {
	return state == updater.TaskStateSucceeded || state == updater.TaskStateFailed || state == updater.TaskStateRolledBack
}

func stringPointer(value string) *string {
	return &value
}

func (s *service) taskBackupPath(task *storedTask) string {
	if task == nil {
		return ""
	}
	if task.BackupPath != "" {
		return task.BackupPath
	}
	return task.Summary.BackupPath
}

func (s *service) saveTasksLocked() error {
	ids := sortedTaskIDs(s.tasks)
	tasks := make([]*storedTask, 0, len(ids))
	for _, id := range ids {
		tasks = append(tasks, s.tasks[id])
	}
	data, err := json.Marshal(taskDiskState{Tasks: tasks})
	if err != nil {
		return err
	}
	return updater.AtomicWriteFile(filepath.Join(s.stateDir, "tasks.json"), data, 0o600)
}

func sortedTaskIDs(tasks map[string]*storedTask) []string {
	ids := make([]string, 0, len(tasks))
	for id := range tasks {
		ids = append(ids, id)
	}
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			left, right := tasks[ids[i]].Summary, tasks[ids[j]].Summary
			if left.CreatedAt < right.CreatedAt || (left.CreatedAt == right.CreatedAt && left.ID < right.ID) {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	return ids
}

func (s *service) taskSummaries() []updater.TaskSummary {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	ids := sortedTaskIDs(s.tasks)
	if len(ids) > 20 {
		ids = ids[:20]
	}
	out := make([]updater.TaskSummary, 0, len(ids))
	for _, id := range ids {
		stored := s.tasks[id]
		summary := stored.Summary
		summary.ManifestSHA256 = stored.ManifestSHA256
		summary.PackageSHA256 = stored.PackageSHA256
		out = append(out, summary)
	}
	return out
}

func (s *service) createTask(ctx context.Context, params updater.CreateTaskParams) (updater.TaskSummary, *updater.ResponseError) {
	params.Kind = strings.TrimSpace(params.Kind)
	params.Source = strings.TrimSpace(params.Source)
	params.Version = strings.TrimSpace(params.Version)
	params.FromVersion = strings.TrimSpace(params.FromVersion)
	params.Channel = strings.TrimSpace(params.Channel)
	if params.Channel == "" {
		params.Channel = s.channel
	}
	if params.Kind != updater.TaskKindUpgrade && params.Kind != updater.TaskKindRollback {
		return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "kind must be upgrade or rollback"}
	}
	if !updater.ValidVersion(params.Version) || !updater.ValidVersion(params.FromVersion) {
		return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "version and fromVersion must be valid versions"}
	}
	if params.Channel != s.channel {
		return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "channel is not configured on this updater"}
	}
	if strings.TrimSpace(params.BackupPath) == "" || !filepath.IsAbs(params.BackupPath) {
		return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorBackupRequired, Message: "an absolute database backup path is required"}
	}
	comparison, err := updater.CompareVersions(params.Version, params.FromVersion)
	if err != nil {
		return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: err.Error()}
	}
	if params.Kind == updater.TaskKindUpgrade {
		switch params.Source {
		case "":
			if strings.TrimSpace(params.ManifestPath) == "" && strings.TrimSpace(params.PackagePath) == "" {
				params.Source = updater.TaskSourceOnline
			} else {
				params.Source = updater.TaskSourceLocal
			}
		case updater.TaskSourceLocal, updater.TaskSourceOnline:
		default:
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "source must be local or online"}
		}
		if comparison <= 0 {
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "upgrade target must be newer than the installed version"}
		}
		if params.Source == updater.TaskSourceLocal {
			if strings.TrimSpace(params.ManifestPath) == "" || strings.TrimSpace(params.PackagePath) == "" || !filepath.IsAbs(params.ManifestPath) || !filepath.IsAbs(params.PackagePath) {
				return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "absolute manifestPath and packagePath are required for a local upgrade"}
			}
		} else if strings.TrimSpace(params.ManifestPath) != "" || strings.TrimSpace(params.PackagePath) != "" {
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "an online upgrade must not take manifestPath or packagePath"}
		}
	} else {
		if params.Source != "" {
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "rollback does not take a source"}
		}
		if comparison >= 0 {
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "rollback target must be older than the installed version"}
		} else if strings.TrimSpace(params.ManifestPath) != "" || strings.TrimSpace(params.PackagePath) != "" {
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "rollback does not take a manifest or package"}
		}
	}

	s.tasksMu.Lock()
	id := strings.TrimSpace(params.TaskID)
	if id != "" {
		if !validTaskID(id) {
			s.tasksMu.Unlock()
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "taskId must be 24 lowercase hexadecimal characters"}
		}
		if existing, ok := s.tasks[id]; ok {
			existingSource := existing.Source
			if existingSource == "" && existing.Summary.Kind == updater.TaskKindUpgrade {
				if strings.TrimSpace(existing.ManifestPath) == "" && strings.TrimSpace(existing.PackagePath) == "" {
					existingSource = updater.TaskSourceOnline
				} else {
					existingSource = updater.TaskSourceLocal
				}
			}
			pathsDiffer := params.Source == updater.TaskSourceLocal &&
				(existing.ManifestPath != params.ManifestPath || existing.PackagePath != params.PackagePath)
			if existing.Summary.Kind != params.Kind || existingSource != params.Source || existing.Summary.FromVersion != params.FromVersion ||
				existing.Summary.ToVersion != params.Version || existing.Channel != params.Channel ||
				pathsDiffer || existing.BackupPath != params.BackupPath {
				s.tasksMu.Unlock()
				return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "taskId is already used by a different task"}
			}
			summary := existing.Summary
			summary.ManifestSHA256 = existing.ManifestSHA256
			summary.PackageSHA256 = existing.PackageSHA256
			s.tasksMu.Unlock()
			return summary, nil
		}
	}
	if s.activeID != "" {
		s.tasksMu.Unlock()
		return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorTaskActive, Message: "another upgrade or rollback task is active"}
	}
	rollbackRelease := ""
	if params.Kind == updater.TaskKindRollback {
		var ok bool
		rollbackRelease, ok = s.rollbackTargetLocked(params.FromVersion, params.Version)
		if !ok {
			s.tasksMu.Unlock()
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "rollback is only allowed to the immediately preceding successful compatible upgrade"}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if id == "" {
		var err error
		id, err = taskID()
		if err != nil {
			s.tasksMu.Unlock()
			return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to allocate task identifier"}
		}
	}
	manifestPath := params.ManifestPath
	packagePath := params.PackagePath
	releaseSource := ""
	pinDir := ""
	if params.Source == updater.TaskSourceOnline {
		releaseSource = s.releaseSource
		variant, apiErr := s.pinOnlineManifestLocked(id, params.Version)
		if apiErr != nil {
			s.tasksMu.Unlock()
			return updater.TaskSummary{}, apiErr
		}
		pinDir = filepath.Dir(variant)
		manifestPath = variant
		packagePath = ""
	}
	task := &storedTask{
		Summary: updater.TaskSummary{
			ID:          id,
			Kind:        params.Kind,
			State:       updater.TaskStatePending,
			FromVersion: params.FromVersion,
			ToVersion:   params.Version,
			CreatedAt:   now,
			UpdatedAt:   now,
			BackupPath:  params.BackupPath,
		},
		Channel:         params.Channel,
		Source:          params.Source,
		ReleaseSource:   releaseSource,
		ManifestPath:    manifestPath,
		PackagePath:     packagePath,
		BackupPath:      params.BackupPath,
		RollbackRelease: rollbackRelease,
	}
	s.tasks[id] = task
	s.activeID = id
	if err := s.saveTasksLocked(); err != nil {
		delete(s.tasks, id)
		s.activeID = ""
		if pinDir != "" {
			_ = os.RemoveAll(pinDir)
		}
		s.tasksMu.Unlock()
		return updater.TaskSummary{}, &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to persist task"}
	}
	summary := task.Summary
	s.tasksMu.Unlock()

	baseCtx := s.taskCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	taskCtx, cancel := context.WithTimeout(baseCtx, 30*time.Minute)
	s.taskWG.Add(1)
	go func() {
		defer s.taskWG.Done()
		defer cancel()
		s.runTask(taskCtx, task)
	}()
	return summary, nil
}

// startTaskLifecycle gives background tasks an owner whose lifetime ends with
// the updater service rather than with the client connection that submitted
// them.
func (s *service) startTaskLifecycle() {
	s.taskCtx, s.cancelTasks = context.WithCancel(context.Background())
}

// stopTasks waits for running tasks to finish before canceling their contexts
// at the end of the shutdown grace period.
func (s *service) stopTasks(grace time.Duration) {
	done := make(chan struct{})
	go func() {
		s.taskWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		if s.cancelTasks != nil {
			s.cancelTasks()
		}
		return
	case <-time.After(grace):
		if s.cancelTasks != nil {
			s.cancelTasks()
		}
		<-done
	}
}

func validTaskID(value string) bool {
	if len(value) != 24 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func (s *service) rollbackTargetLocked(fromVersion, targetVersion string) (string, bool) {
	previous := s.lastSucceededUpgradeLocked()
	if previous == nil || previous.Summary.ToVersion != fromVersion ||
		previous.Summary.FromVersion != targetVersion || !previous.MigrationRollbackCompatible {
		return "", false
	}
	releaseID := previous.PreviousRelease
	if releaseID == "" {
		releaseID = targetVersion
	}
	return releaseID, true
}

func (s *service) lastSucceededUpgradeLocked() *storedTask {
	var result *storedTask
	for _, task := range s.tasks {
		if task.Summary.Kind != updater.TaskKindUpgrade || task.Summary.State != updater.TaskStateSucceeded {
			continue
		}
		if result == nil || result.Summary.UpdatedAt < task.Summary.UpdatedAt ||
			(result.Summary.UpdatedAt == task.Summary.UpdatedAt && result.Summary.ID < task.Summary.ID) {
			result = task
		}
	}
	return result
}

func taskID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func (s *service) updateTask(task *storedTask, state string, code *string) {
	s.tasksMu.Lock()
	task.Summary.State = state
	task.Summary.ErrorCode = code
	task.Summary.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if terminal := taskTerminal(state); terminal && s.activeID == task.Summary.ID {
		s.activeID = ""
	}
	if err := s.saveTasksLocked(); err != nil {
		s.logger.Error("failed to persist updater task", "taskId", task.Summary.ID, "state", state, "error", err)
	}
	s.tasksMu.Unlock()
}

func (s *service) runTask(ctx context.Context, task *storedTask) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.logger.Error("updater task panicked", "taskId", task.Summary.ID, "panic", recovered)
			s.failTask(task, "internal_error", nil)
		}
		s.tasksMu.Lock()
		if taskTerminal(task.Summary.State) && s.activeID == task.Summary.ID {
			s.activeID = ""
		}
		s.tasksMu.Unlock()
		s.cleanupStaged(task.Summary.ID)
		s.cleanupTaskInput(task.Summary.ID)
	}()
	if err := s.executeTask(ctx, task); err != nil {
		code := "internal_error"
		var taskErr *taskError
		if errors.As(err, &taskErr) {
			code = taskErr.code
		}
		s.failTask(task, code, nil)
	}
}

type taskError struct {
	code string
	err  error
}

func (e *taskError) Error() string { return e.err.Error() }
func (e *taskError) Unwrap() error { return e.err }

func fail(code string, format string, args ...any) error {
	return &taskError{code: code, err: fmt.Errorf(format, args...)}
}

func (s *service) executeTask(ctx context.Context, task *storedTask) error {
	s.updateTask(task, updater.TaskStatePreparing, nil)
	status, err := s.runHelper(ctx, updater.ActionStatus, "")
	if err != nil {
		return fail("helper_failed", "read current release: %v", err)
	}
	if status.RunningVersion != task.Summary.FromVersion {
		return fail("source_mismatch", "running version %q does not match task source %q", status.RunningVersion, task.Summary.FromVersion)
	}
	if !status.ServiceActive || !status.Healthy {
		return fail("health_check_failed", "installed release is not healthy before the task")
	}

	if task.Summary.Kind == updater.TaskKindUpgrade {
		if err := s.recordPreviousRelease(task, status.CurrentRelease); err != nil {
			return fail("internal_error", "persist previous release: %v", err)
		}
		if err := s.prepareUpgrade(ctx, task); err != nil {
			return err
		}
	}

	s.updateTask(task, updater.TaskStateBackingUp, nil)
	if info, err := os.Lstat(task.BackupPath); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fail("backup_failed", "database backup is missing or empty")
	}
	s.updateTask(task, updater.TaskStateMigrating, nil)
	s.updateTask(task, updater.TaskStateSwitching, nil)

	if task.Summary.Kind == updater.TaskKindUpgrade {
		_, callErr := s.runHelper(ctx, "activate", task.Summary.ToVersion, task.Summary.ID)
		if callErr != nil {
			code := helperErrorCode(callErr)
			if code == "service_start_failed" {
				return s.handlePostSwitchFailure(ctx, task, true)
			}
			return fail(code, "activate release failed: %v", callErr)
		}
	} else {
		releaseID := task.RollbackRelease
		if releaseID == "" {
			releaseID = task.Summary.ToVersion
		}
		if _, callErr := s.runHelper(ctx, "rollback", releaseID); callErr != nil {
			code := helperErrorCode(callErr)
			if code == "service_start_failed" {
				return s.handlePostSwitchFailure(ctx, task, false)
			}
			return fail(code, "rollback release failed: %v", callErr)
		}
	}

	s.updateTask(task, updater.TaskStateVerifyingHealth, nil)
	if err := s.waitHealthy(ctx, task.Summary.ToVersion); err != nil {
		return s.handlePostSwitchFailure(ctx, task, task.Summary.Kind == updater.TaskKindUpgrade)
	}
	s.updateTask(task, updater.TaskStateSucceeded, nil)
	return nil
}

func (s *service) prepareUpgrade(ctx context.Context, task *storedTask) error {
	manifest, data, err := updater.VerifySignedManifest(s.keys, task.ManifestPath)
	if err != nil {
		return fail("signature_invalid", "verify manifest: %v", err)
	}
	if manifest.Version != task.Summary.ToVersion {
		return fail("source_mismatch", "manifest version %q does not match requested version", manifest.Version)
	}
	if manifest.Channel != task.Channel {
		return fail("source_mismatch", "manifest channel %q does not match %q", manifest.Channel, task.Channel)
	}
	comparison, err := updater.CompareVersions(task.Summary.FromVersion, manifest.MinSupportedVersion)
	if err != nil || comparison < 0 {
		return fail("min_version_unsupported", "release requires at least %s", manifest.MinSupportedVersion)
	}
	signature, err := os.ReadFile(task.ManifestPath + ".minisig")
	if err != nil {
		return fail("signature_invalid", "read signature: %v", err)
	}

	s.updateTask(task, updater.TaskStateDownloading, nil)
	packagePath := task.PackagePath
	if task.Source == updater.TaskSourceOnline {
		if err := updater.ValidateReleaseURL(task.ReleaseSource, manifest.PackageURL); err != nil {
			return fail("source_mismatch", "release package URL is outside the configured source: %v", err)
		}
		packagePath = filepath.Join(filepath.Dir(task.ManifestPath), "package.tar.gz")
		err := updater.DownloadReleaseFile(ctx, task.ReleaseSource, manifest.PackageURL, packagePath, manifest.Size, manifest.SHA256, updater.OnlineFetchTimeout)
		switch {
		case err == nil:
		case errors.Is(err, updater.ErrReleaseSource):
			return fail("source_mismatch", "release package URL is outside the configured source: %v", err)
		case errors.Is(err, updater.ErrReleaseNetwork):
			return fail("network_error", "download release package: %v", err)
		case errors.Is(err, updater.ErrReleaseVerification):
			return fail("hash_mismatch", "verify downloaded package: %v", err)
		default:
			return fail("download_failed", "download release package: %v", err)
		}
	}
	if err := updater.VerifyManifestPackage(manifest, packagePath); err != nil {
		return fail("hash_mismatch", "verify package: %v", err)
	}
	s.updateTask(task, updater.TaskStateVerifying, nil)
	staged := filepath.Join(s.stateDir, "staged", task.Summary.ID)
	_ = os.RemoveAll(staged)
	if err := os.MkdirAll(staged, 0o750); err != nil {
		return fail("internal_error", "create staging directory: %v", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staged)
		}
	}()
	if err := os.WriteFile(filepath.Join(staged, "manifest.json"), data, 0o640); err != nil {
		return fail("internal_error", "write staged manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staged, "manifest.json.minisig"), signature, 0o640); err != nil {
		return fail("internal_error", "write staged signature: %v", err)
	}
	if err := copyRegularFile(packagePath, filepath.Join(staged, "package.tar.gz")); err != nil {
		return fail("hash_mismatch", "stage package: %v", err)
	}
	if err := updater.VerifyManifestPackage(manifest, filepath.Join(staged, "package.tar.gz")); err != nil {
		return fail("hash_mismatch", "verify staged package: %v", err)
	}
	manifestDigest := sha256Hex(data)
	packageDigest := strings.ToLower(manifest.SHA256)
	s.tasksMu.Lock()
	if task.Source == updater.TaskSourceOnline {
		task.PackagePath = packagePath
	}
	task.ManifestSHA256 = manifestDigest
	task.PackageSHA256 = packageDigest
	task.MigrationRollbackCompatible = manifest.MigrationRollbackCompatible
	if !manifest.MigrationRollbackCompatible {
		task.Summary.RecoveryInstructions = recoveryInstructions(task.BackupPath, "this release did not declare automatic migration rollback compatibility")
	}
	if err := s.saveTasksLocked(); err != nil {
		s.logger.Error("failed to persist prepared updater task", "taskId", task.Summary.ID, "error", err)
	}
	s.tasksMu.Unlock()
	cleanup = false
	return nil
}

func (s *service) recordPreviousRelease(task *storedTask, releaseID string) error {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	task.PreviousRelease = releaseID
	return s.saveTasksLocked()
}

func (s *service) handlePostSwitchFailure(ctx context.Context, task *storedTask, allowAutoRollback bool) error {
	backup := task.BackupPath
	if allowAutoRollback && task.MigrationRollbackCompatible {
		rollbackRelease := task.PreviousRelease
		if rollbackRelease == "" {
			rollbackRelease = task.Summary.FromVersion
		}
		if _, err := s.runHelper(ctx, "rollback", rollbackRelease); err == nil &&
			s.waitHealthy(ctx, task.Summary.FromVersion) == nil {
			s.tasksMu.Lock()
			task.Summary.State = updater.TaskStateRolledBack
			task.Summary.ErrorCode = stringPointer("health_check_failed")
			task.Summary.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			task.Summary.RecoveryInstructions = recoveryInstructions(backup, "automatic rollback restored the previous release and verified its health")
			if s.activeID == task.Summary.ID {
				s.activeID = ""
			}
			if err := s.saveTasksLocked(); err != nil {
				s.logger.Error("failed to persist rolled back updater task", "taskId", task.Summary.ID, "error", err)
			}
			s.tasksMu.Unlock()
			return nil
		}
		s.setRecoveryInstructions(task, recoveryInstructions(backup, "automatic rollback failed; manual recovery is required"))
		return fail("rollback_failed", "health check failed and automatic rollback did not restore a healthy release")
	}
	s.setRecoveryInstructions(task, recoveryInstructions(backup, "migration rollback is not declared compatible; manual recovery is required"))
	return fail("manual_recovery_required", "health check failed and automatic rollback is not authorized")
}

func (s *service) setRecoveryInstructions(task *storedTask, instructions string) {
	s.tasksMu.Lock()
	task.Summary.RecoveryInstructions = instructions
	if err := s.saveTasksLocked(); err != nil {
		s.logger.Error("failed to persist updater recovery instructions", "taskId", task.Summary.ID, "error", err)
	}
	s.tasksMu.Unlock()
}

func (s *service) failTask(task *storedTask, code string, _ error) {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	if taskTerminal(task.Summary.State) {
		return
	}
	backup := task.BackupPath
	if backup == "" {
		backup = task.Summary.BackupPath
	}
	state := task.Summary.State
	switch state {
	case updater.TaskStateSwitching:
		if task.Summary.RecoveryInstructions == "" {
			task.Summary.RecoveryInstructions = recoveryInstructions(backup, "switching the release failed; verify which release is active and follow the manual recovery steps")
		}
	case updater.TaskStateVerifyingHealth:
		if task.Summary.RecoveryInstructions == "" {
			task.Summary.RecoveryInstructions = recoveryInstructions(backup, "the new release did not become healthy and automatic rollback was not available; manual recovery is required")
		}
	default:
		task.Summary.RecoveryInstructions = recoveryInstructions(backup, fmt.Sprintf("the task failed during %s before switching the running release; the running release was not changed. Resolve %s and retry", state, code))
	}
	task.Summary.State = updater.TaskStateFailed
	task.Summary.ErrorCode = stringPointer(code)
	task.Summary.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if s.activeID == task.Summary.ID {
		s.activeID = ""
	}
	if err := s.saveTasksLocked(); err != nil {
		s.logger.Error("failed to persist failed updater task", "taskId", task.Summary.ID, "code", code, "error", err)
	}
}

func (s *service) waitHealthy(ctx context.Context, expected string) error {
	deadline := time.Now().Add(s.healthTimeout)
	if s.healthTimeout <= 0 {
		deadline = time.Now().Add(45 * time.Second)
	}
	var lastErr error
	for {
		status, err := s.runHelper(ctx, updater.ActionStatus, "")
		if err == nil && status.ServiceActive && status.Healthy && status.RunningVersion == expected {
			return nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("release=%q expected=%q active=%v healthy=%v", status.RunningVersion, expected, status.ServiceActive, status.Healthy)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("health verification timed out: %v", lastErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (s *service) pinOnlineManifestLocked(taskID, version string) (string, *updater.ResponseError) {
	if _, err := updater.ValidateReleaseSource(s.releaseSource); err != nil {
		return "", &updater.ResponseError{Code: updater.ErrorSourceMismatch, Message: "release source is not configured as a valid HTTPS URL"}
	}
	cacheDir := filepath.Join(s.stateDir, "online", s.channel)
	s.onlineMu.Lock()
	manifestData, manifestErr := os.ReadFile(filepath.Join(cacheDir, updater.ReleaseManifestName))
	signatureData, signatureErr := os.ReadFile(filepath.Join(cacheDir, updater.ReleaseManifestName+".minisig"))
	s.onlineMu.Unlock()
	if errors.Is(manifestErr, os.ErrNotExist) || errors.Is(signatureErr, os.ErrNotExist) {
		return "", &updater.ResponseError{Code: updater.ErrorCheckRequired, Message: "check for updates before creating an online upgrade task"}
	}
	if manifestErr != nil || signatureErr != nil {
		return "", &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to read the verified release manifest cache"}
	}
	manifest, err := updater.VerifyManifest(s.keys, manifestData, signatureData)
	if err != nil {
		return "", &updater.ResponseError{Code: updater.ErrorVerificationFailed, Message: "cached release manifest is not valid; check for updates again"}
	}
	if manifest.Channel != s.channel || manifest.Version != version {
		return "", &updater.ResponseError{Code: updater.ErrorSourceMismatch, Message: "requested version does not match the latest verified release; check for updates again"}
	}
	if err := updater.ValidateReleaseURL(s.releaseSource, manifest.PackageURL); err != nil {
		return "", &updater.ResponseError{Code: updater.ErrorSourceMismatch, Message: "release package URL is outside the configured HTTPS source"}
	}
	pinDir := filepath.Join(s.stateDir, "tasks", taskID)
	if err := os.RemoveAll(pinDir); err != nil {
		return "", &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to prepare the task manifest directory"}
	}
	if err := os.MkdirAll(pinDir, 0o750); err != nil {
		return "", &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to create the task manifest directory"}
	}
	manifestPath := filepath.Join(pinDir, updater.ReleaseManifestName)
	if err := updater.AtomicWriteFile(manifestPath, manifestData, 0o640); err != nil {
		_ = os.RemoveAll(pinDir)
		return "", &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to persist the task manifest"}
	}
	if err := updater.AtomicWriteFile(manifestPath+".minisig", signatureData, 0o640); err != nil {
		_ = os.RemoveAll(pinDir)
		return "", &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to persist the task manifest signature"}
	}
	return manifestPath, nil
}

func (s *service) cleanupStaged(taskID string) {
	if !validTaskID(taskID) {
		return
	}
	if err := os.RemoveAll(filepath.Join(s.stateDir, "staged", taskID)); err != nil {
		s.logger.Warn("failed to clean staged updater task", "taskId", taskID, "error", err)
	}
}

func (s *service) cleanupTaskInput(taskID string) {
	if !validTaskID(taskID) {
		return
	}
	if err := os.RemoveAll(filepath.Join(s.stateDir, "tasks", taskID)); err != nil {
		s.logger.Warn("failed to clean updater task input", "taskId", taskID, "error", err)
	}
}

func (s *service) runHelper(ctx context.Context, action string, args ...string) (HelperStatus, error) {
	if strings.TrimSpace(s.helperPath) == "" {
		return HelperStatus{}, &helperInvocationError{code: "helper_not_configured", message: "updater helper is not configured"}
	}
	commandArgs := []string{"-n", s.helperPath, action}
	commandArgs = append(commandArgs, args...)
	commandCtx := ctx
	cancelCommand := func() {}
	if action != updater.ActionStatus {
		// A privileged switch or restart must finish or restore its links even
		// when the task context is canceled during updater shutdown.
		commandCtx, cancelCommand = context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	}
	defer cancelCommand()
	cmd := exec.CommandContext(commandCtx, s.sudoPath, commandArgs...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		code := "helper_failed"
		message := strings.TrimSpace(stderr.String())
		if strings.HasPrefix(message, "service_start_failed:") {
			code = "service_start_failed"
		} else if strings.HasPrefix(message, "signature_invalid:") {
			code = "signature_invalid"
		} else if strings.HasPrefix(message, "hash_mismatch:") {
			code = "hash_mismatch"
		} else if strings.HasPrefix(message, "invalid_request:") {
			code = "invalid_request"
		}
		if message == "" {
			message = err.Error()
		}
		return HelperStatus{}, &helperInvocationError{code: code, message: message}
	}
	var status HelperStatus
	if trimmed := bytes.TrimSpace(stdout.Bytes()); len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &status); err != nil {
			return HelperStatus{}, &helperInvocationError{code: "helper_failed", message: "helper returned malformed status"}
		}
	}
	return status, nil
}

type helperInvocationError struct {
	code    string
	message string
}

func (e *helperInvocationError) Error() string { return e.code + ": " + e.message }

func helperErrorCode(err error) string {
	var invocation *helperInvocationError
	if errors.As(err, &invocation) {
		return invocation.code
	}
	return "helper_failed"
}

func copyRegularFile(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("source is not a regular file")
	}
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, io.LimitReader(src, info.Size()+1)); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

func recoveryInstructions(backupPath, reason string) string {
	return fmt.Sprintf("%s. Database backup: %s. Restore with pg_restore into the Miuno database after stopping the service, then activate the previous release through the updater helper and verify /healthz before restarting the core.", reason, backupPath)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
