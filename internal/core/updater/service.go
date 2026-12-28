/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package updater coordinates the optional local upgrade service with the
// core: database backups, durable task summaries and append-only audit records.
package updater

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	updaterproto "github.com/PaloMiku/miuno/internal/updater"
)

const (
	preparationTimeout = 15 * time.Minute
	stateWriteTimeout  = 10 * time.Second
	backupPrefix       = "miuno-updater-"
	recentTaskLimit    = 20
	maxRecentTaskLimit = 100
)

// Error codes returned for updater operations refused by the core.
const (
	CodeNotConfigured       = "updater_not_configured"
	CodeTaskActive          = "task_active"
	CodeInvalidParams       = "invalid_params"
	CodeUpdaterUnavailable  = "updater_unavailable"
	CodeUpdaterIncompatible = "updater_incompatible"
	CodeUpdaterFailed       = "updater_failed"
	CodeBackupFailed        = "backup_failed"
	CodeNotFound            = "not_found"
)

// Error describes a refused or failed updater operation.
type Error struct {
	Code    string
	Message string
	Err     error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Err }

// CodeOf returns the machine-readable code of an updater Error, or an empty string.
func CodeOf(err error) string {
	var operationError *Error
	if errors.As(err, &operationError) {
		return operationError.Code
	}
	return ""
}

// Task is a durable upgrade or rollback summary.
type Task struct {
	ID                   string  `json:"id"`
	Kind                 string  `json:"kind"`
	State                string  `json:"state"`
	FromVersion          string  `json:"fromVersion"`
	ToVersion            string  `json:"toVersion"`
	Channel              string  `json:"channel"`
	OperatorID           string  `json:"operatorId"`
	ManifestSHA256       string  `json:"manifestSha256,omitempty"`
	PackageSHA256        string  `json:"packageSha256,omitempty"`
	BackupPath           *string `json:"backupPath"`
	ErrorCode            *string `json:"errorCode"`
	CreatedAt            string  `json:"createdAt"`
	UpdatedAt            string  `json:"updatedAt"`
	StartedAt            *string `json:"startedAt"`
	FinishedAt           *string `json:"finishedAt"`
	RecoveryInstructions string  `json:"recoveryInstructions,omitempty"`
}

// Audit is one append-only record of a task.
type Audit struct {
	ID          int64           `json:"id"`
	TaskID      string          `json:"taskId"`
	ActorUserID *string         `json:"actorUserId"`
	Action      string          `json:"action"`
	FromState   string          `json:"fromState"`
	ToState     string          `json:"toState"`
	ErrorCode   *string         `json:"errorCode"`
	Detail      json.RawMessage `json:"detail"`
	CreatedAt   string          `json:"createdAt"`
}

// CreateTaskInput is the administrator's explicit upgrade or rollback request.
type CreateTaskInput struct {
	Channel      string
	Kind         string
	Source       string
	Version      string
	ManifestPath string
	PackagePath  string
}

// Service owns the core side of upgrade tasks.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	logger  *slog.Logger

	createMu  sync.Mutex
	stateMu   sync.Mutex
	preparing map[string]struct{}
}

// NewService builds the updater service for the composition root.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		pool:      pool,
		queries:   queries,
		cfg:       cfg,
		logger:    logger,
		preparing: map[string]struct{}{},
	}
}

// CreateTask validates an explicit upgrade or rollback, persists a pending task
// and starts its bounded background preparation.
func (s *Service) CreateTask(ctx context.Context, actorID string, input CreateTaskInput) (Task, error) {
	if s == nil || s.cfg == nil || !s.cfg.Updater.Enabled {
		return Task{}, &Error{Code: CodeNotConfigured, Message: "local updater service is not configured"}
	}
	normalized, err := s.validateInput(input)
	if err != nil {
		return Task{}, err
	}

	s.createMu.Lock()
	defer s.createMu.Unlock()

	if err := s.reconcileBeforeCreate(ctx); err != nil {
		return Task{}, err
	}

	now := time.Now().UTC()
	id, err := newTaskID()
	if err != nil {
		return Task{}, fmt.Errorf("updater: allocate task identifier: %w", err)
	}
	backupPath := filepath.Join(s.cfg.Updater.BackupDir, backupPrefix+now.Format("20060102T150405Z")+"-"+id+".dump")
	createdAt := now.Format(time.RFC3339)
	detail, err := json.Marshal(map[string]any{
		"kind":        normalized.Kind,
		"source":      normalized.Source,
		"fromVersion": appinfo.Version,
		"toVersion":   normalized.Version,
		"channel":     normalized.Channel,
	})
	if err != nil {
		return Task{}, fmt.Errorf("updater: encode task detail: %w", err)
	}

	s.stateMu.Lock()
	s.preparing[id] = struct{}{}
	s.stateMu.Unlock()

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.UpdaterTaskCreate(ctx, sqlc.UpdaterTaskCreateParams{
			ID:          id,
			Kind:        normalized.Kind,
			State:       updaterproto.TaskStatePending,
			FromVersion: appinfo.Version,
			ToVersion:   normalized.Version,
			Channel:     normalized.Channel,
			OperatorID:  actorID,
			CreatedAt:   pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:   pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			if isUniqueViolation(err) {
				return &Error{Code: CodeTaskActive, Message: "another upgrade or rollback task is active"}
			}
			return fmt.Errorf("updater: create task: %w", err)
		}
		actor := actorID
		if err := q.UpdaterTaskAuditCreate(ctx, sqlc.UpdaterTaskAuditCreateParams{
			TaskID:      id,
			ActorUserID: &actor,
			Action:      "created",
			FromState:   "",
			ToState:     updaterproto.TaskStatePending,
			Detail:      detail,
		}); err != nil {
			return fmt.Errorf("updater: audit task creation: %w", err)
		}
		return nil
	})
	if err != nil {
		s.stateMu.Lock()
		delete(s.preparing, id)
		s.stateMu.Unlock()
		return Task{}, err
	}

	task := Task{
		ID:          id,
		Kind:        normalized.Kind,
		State:       updaterproto.TaskStatePending,
		FromVersion: appinfo.Version,
		ToVersion:   normalized.Version,
		Channel:     normalized.Channel,
		OperatorID:  actorID,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}
	taskCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), preparationTimeout)
	go func() {
		defer cancel()
		s.prepareAndSubmit(taskCtx, task, actorID, normalized, backupPath)
	}()
	return task, nil
}

func (s *Service) validateInput(input CreateTaskInput) (CreateTaskInput, error) {
	input.Kind = strings.TrimSpace(input.Kind)
	input.Source = strings.TrimSpace(input.Source)
	input.Version = strings.TrimSpace(input.Version)
	input.ManifestPath = strings.TrimSpace(input.ManifestPath)
	input.PackagePath = strings.TrimSpace(input.PackagePath)
	if input.Channel == "" {
		input.Channel = s.cfg.Updater.Channel
	}
	if !updaterproto.ValidChannel(input.Channel) {
		return input, &Error{Code: CodeInvalidParams, Message: "invalid release channel"}
	}
	if input.Kind != updaterproto.TaskKindUpgrade && input.Kind != updaterproto.TaskKindRollback {
		return input, &Error{Code: CodeInvalidParams, Message: "kind must be upgrade or rollback"}
	}
	if !updaterproto.ValidVersion(input.Version) {
		return input, &Error{Code: CodeInvalidParams, Message: "version must be a valid release version"}
	}
	comparison, err := updaterproto.CompareVersions(input.Version, appinfo.Version)
	if err != nil {
		return input, &Error{Code: CodeInvalidParams, Message: err.Error()}
	}
	if input.Kind == updaterproto.TaskKindUpgrade {
		switch input.Source {
		case "":
			if input.ManifestPath == "" && input.PackagePath == "" {
				input.Source = updaterproto.TaskSourceOnline
			} else {
				input.Source = updaterproto.TaskSourceLocal
			}
		case updaterproto.TaskSourceLocal, updaterproto.TaskSourceOnline:
		default:
			return input, &Error{Code: CodeInvalidParams, Message: "source must be local or online"}
		}
		if comparison <= 0 {
			return input, &Error{Code: CodeInvalidParams, Message: "upgrade target must be newer than the installed version"}
		}
		if input.Source == updaterproto.TaskSourceLocal {
			if input.ManifestPath == "" || input.PackagePath == "" {
				return input, &Error{Code: CodeInvalidParams, Message: "manifestPath and packagePath are required for a local upgrade"}
			}
			if !filepath.IsAbs(input.ManifestPath) || !filepath.IsAbs(input.PackagePath) {
				return input, &Error{Code: CodeInvalidParams, Message: "manifestPath and packagePath must be absolute paths"}
			}
		} else if input.ManifestPath != "" || input.PackagePath != "" {
			return input, &Error{Code: CodeInvalidParams, Message: "an online upgrade does not take manifestPath or packagePath"}
		}
	} else {
		switch input.Source {
		case "":
			input.Source = updaterproto.TaskSourceOnline
		case updaterproto.TaskSourceOnline:
		default:
			return input, &Error{Code: CodeInvalidParams, Message: "rollback source must be online"}
		}
		if comparison >= 0 {
			return input, &Error{Code: CodeInvalidParams, Message: "rollback target must be older than the installed version"}
		}
		if input.ManifestPath != "" || input.PackagePath != "" {
			return input, &Error{Code: CodeInvalidParams, Message: "rollback does not take a manifest or package"}
		}
	}
	return input, nil
}

// reconcileBeforeCreate resolves an interrupted or terminal active task before
// a new task is inserted. The updater remains the authority on submitted tasks.
func (s *Service) reconcileBeforeCreate(ctx context.Context) error {
	probeCtx, cancel := context.WithTimeout(ctx, updaterproto.DefaultTimeout)
	status, err := updaterproto.NewClient(s.cfg.Updater.Socket).Status(probeCtx)
	cancel()
	if err != nil {
		return updaterProbeError(err)
	}
	if err := s.ReconcileWithStatus(ctx, status.Tasks); err != nil {
		return err
	}
	for _, summary := range status.Tasks {
		if !terminalState(summary.State) {
			return &Error{Code: CodeTaskActive, Message: "another upgrade or rollback task is active"}
		}
	}
	rows, err := s.queries.UpdaterTaskListRecent(ctx, maxRecentTaskLimit)
	if err != nil {
		return fmt.Errorf("updater: list recent tasks: %w", err)
	}
	for _, row := range rows {
		if !terminalState(row.State) {
			return &Error{Code: CodeTaskActive, Message: "another upgrade or rollback task is active"}
		}
	}
	return nil
}

func updaterProbeError(err error) error {
	switch {
	case errors.Is(err, updaterproto.ErrUnavailable):
		return &Error{Code: CodeUpdaterUnavailable, Message: "local updater service is not available", Err: err}
	case errors.Is(err, updaterproto.ErrIncompatible):
		return &Error{Code: CodeUpdaterIncompatible, Message: "local updater service is incompatible", Err: err}
	default:
		return &Error{Code: CodeUpdaterFailed, Message: "local updater service request failed", Err: err}
	}
}

func (s *Service) prepareAndSubmit(ctx context.Context, task Task, actorID string, input CreateTaskInput, backupPath string) {
	accepted := false
	defer func() {
		if recovered := recover(); recovered != nil {
			s.logger.Error("updater task preparation panicked", "taskId", task.ID, "panic", recovered)
			stateCtx, cancel := stateWriteContext()
			_ = s.failTask(stateCtx, task.ID, actorID, "internal_error", "The task could not be prepared and the running release was not changed. Retry after checking the core logs.", map[string]any{"message": fmt.Sprint(recovered)})
			cancel()
		}
		s.stateMu.Lock()
		delete(s.preparing, task.ID)
		s.stateMu.Unlock()
	}()

	finalBackup, err := s.createBackup(ctx, backupPath)
	if err != nil {
		s.logger.Warn("updater database backup failed", "taskId", task.ID, "error", err)
		stateCtx, cancel := stateWriteContext()
		defer cancel()
		recovery := "The upgrade was not submitted and the running release was not changed. Check the local updater deployment and retry after the database backup succeeds."
		_ = s.failTask(stateCtx, task.ID, actorID, CodeBackupFailed, recovery, map[string]any{"message": err.Error()})
		return
	}
	if err := s.recordBackup(ctx, task.ID, actorID, finalBackup); err != nil {
		s.logger.Error("failed to record updater backup", "taskId", task.ID, "error", err)
		// Without a durable backup record the updater must not be started.
		stateCtx, cancel := stateWriteContext()
		defer cancel()
		_ = s.failTask(stateCtx, task.ID, actorID, "internal_error", "The upgrade was not submitted. Repair the core database and retry.", map[string]any{"message": err.Error()})
		return
	}
	s.pruneBackups(finalBackup)

	callCtx, cancel := context.WithTimeout(ctx, updaterproto.OnlineCheckTimeout)
	summary, err := updaterproto.NewClient(s.cfg.Updater.Socket).CreateTask(callCtx, updaterproto.CreateTaskParams{
		TaskID:       task.ID,
		Kind:         input.Kind,
		Source:       input.Source,
		Version:      input.Version,
		Channel:      task.Channel,
		FromVersion:  appinfo.Version,
		ManifestPath: input.ManifestPath,
		PackagePath:  input.PackagePath,
		BackupPath:   finalBackup,
	})
	cancel()
	if err != nil {
		code := CodeUpdaterFailed
		message := "local updater rejected the task"
		var responseError *updaterproto.ResponseError
		if errors.As(err, &responseError) {
			code = responseError.Code
			message = responseError.Message
		} else {
			probeCtx, probeCancel := context.WithTimeout(ctx, updaterproto.DefaultTimeout)
			status, probeErr := updaterproto.NewClient(s.cfg.Updater.Socket).Status(probeCtx)
			probeCancel()
			if probeErr != nil {
				s.logger.Warn("updater task submission outcome is unresolved; keeping the durable task pending", "taskId", task.ID, "error", err, "probeError", probeErr)
				return
			}
			for _, candidate := range status.Tasks {
				if candidate.ID == task.ID {
					accepted = true
					if syncErr := s.syncTaskSummary(ctx, candidate); syncErr != nil {
						s.logger.Error("failed to synchronize accepted updater task", "taskId", task.ID, "error", syncErr)
					}
					break
				}
			}
			if accepted {
				return
			}
			if errors.Is(err, updaterproto.ErrUnavailable) {
				code = CodeUpdaterUnavailable
				message = "local updater service is not available"
			} else if errors.Is(err, updaterproto.ErrIncompatible) {
				code = CodeUpdaterIncompatible
				message = "local updater service is incompatible"
			}
		}
		s.logger.Warn("updater task submission failed", "taskId", task.ID, "error", err)
		stateCtx, stateCancel := stateWriteContext()
		defer stateCancel()
		recovery := "The upgrade was not submitted and the running release was not changed. Verify the local updater service and retry."
		_ = s.failTask(stateCtx, task.ID, actorID, code, recovery, map[string]any{
			"message":    message,
			"backupPath": finalBackup,
		})
		return
	}
	accepted = true
	if syncErr := s.syncTaskSummary(ctx, summary); syncErr != nil {
		s.logger.Error("failed to synchronize accepted updater task", "taskId", task.ID, "error", syncErr)
	}
}

func (s *Service) createBackup(ctx context.Context, destination string) (string, error) {
	directory := filepath.Dir(destination)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}
	if err := os.Chmod(directory, 0o750); err != nil {
		return "", fmt.Errorf("prepare backup directory: %w", err)
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return "", fmt.Errorf("inspect backup directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("backup directory is not a real directory")
	}
	pgDump, err := exec.LookPath("pg_dump")
	if err != nil {
		return "", errors.New("pg_dump is not installed")
	}
	temp, err := os.CreateTemp(directory, ".partial-*")
	if err != nil {
		return "", fmt.Errorf("create backup file: %w", err)
	}
	tempPath := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()

	command := exec.CommandContext(ctx, pgDump, "--format=custom", "--no-password")
	command.Env = append(os.Environ(),
		"PGHOST="+s.cfg.DB.Host,
		fmt.Sprintf("PGPORT=%d", s.cfg.DB.Port),
		"PGDATABASE="+s.cfg.DB.DB,
		"PGUSER="+s.cfg.DB.User,
		"PGPASSWORD="+s.cfg.DB.Pass,
		"PGSSLMODE=disable",
	)
	var stderr limitedBuffer
	command.Stdout = temp
	command.Stderr = &stderr
	runErr := command.Run()
	closeErr := temp.Close()
	if runErr != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = runErr.Error()
		}
		return "", fmt.Errorf("pg_dump failed: %s", message)
	}
	if closeErr != nil {
		return "", fmt.Errorf("close backup file: %w", closeErr)
	}
	stat, err := os.Stat(tempPath)
	if err != nil {
		return "", fmt.Errorf("inspect backup file: %w", err)
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 {
		return "", errors.New("pg_dump produced an empty backup")
	}
	if err := os.Rename(tempPath, destination); err != nil {
		return "", fmt.Errorf("store backup file: %w", err)
	}
	cleanup = false
	if err := os.Chmod(destination, 0o600); err != nil {
		return "", fmt.Errorf("protect backup file: %w", err)
	}
	return destination, nil
}

type limitedBuffer struct {
	buffer bytes.Buffer
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	const limit = 4096
	remaining := limit - b.buffer.Len()
	if remaining > 0 {
		if len(p) > remaining {
			b.buffer.Write(p[:remaining])
		} else {
			b.buffer.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string { return b.buffer.String() }

func (s *Service) recordBackup(ctx context.Context, taskID, actorID, backupPath string) error {
	writeCtx, cancel := context.WithTimeout(ctx, stateWriteTimeout)
	defer cancel()
	now := time.Now().UTC()
	detail, _ := json.Marshal(map[string]any{"backupPath": backupPath})
	return db.Transaction(writeCtx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.UpdaterTaskSync(writeCtx, sqlc.UpdaterTaskSyncParams{
			State:      updaterproto.TaskStatePending,
			BackupPath: &backupPath,
			UpdatedAt:  pgtype.Timestamptz{Time: now, Valid: true},
			ID:         taskID,
		}); err != nil {
			return err
		}
		actor := actorID
		return q.UpdaterTaskAuditCreate(writeCtx, sqlc.UpdaterTaskAuditCreateParams{
			TaskID:      taskID,
			ActorUserID: &actor,
			Action:      "backup_created",
			FromState:   updaterproto.TaskStatePending,
			ToState:     updaterproto.TaskStatePending,
			Detail:      detail,
		})
	})
}

func (s *Service) pruneBackups(keepPath string) {
	keep := s.cfg.Updater.BackupKeep
	if keep < 1 {
		keep = 5
	}
	entries, err := os.ReadDir(s.cfg.Updater.BackupDir)
	if err != nil {
		s.logger.Warn("failed to list updater backups", "error", err)
		return
	}
	type backupEntry struct {
		path    string
		modTime time.Time
	}
	backups := make([]backupEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), backupPrefix) || !strings.HasSuffix(entry.Name(), ".dump") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		backups = append(backups, backupEntry{path: filepath.Join(s.cfg.Updater.BackupDir, entry.Name()), modTime: info.ModTime()})
	}
	sort.Slice(backups, func(i, j int) bool {
		if backups[i].modTime.Equal(backups[j].modTime) {
			return backups[i].path > backups[j].path
		}
		return backups[i].modTime.After(backups[j].modTime)
	})
	kept := 0
	for _, backup := range backups {
		if backup.path == keepPath {
			kept = 1
			break
		}
	}
	for _, backup := range backups {
		if backup.path == keepPath {
			continue
		}
		if kept < keep {
			kept++
			continue
		}
		if err := os.Remove(backup.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.logger.Warn("failed to remove old updater backup", "path", backup.path, "error", err)
		}
	}
}

// SyncUpdaterTasks records the state of tasks reported by the updater.
func (s *Service) SyncUpdaterTasks(ctx context.Context, summaries []updaterproto.TaskSummary) error {
	var joined error
	for _, summary := range summaries {
		if err := s.syncTaskSummary(ctx, summary); err != nil {
			joined = errors.Join(joined, err)
		}
	}
	return joined
}

func (s *Service) syncTaskSummary(ctx context.Context, summary updaterproto.TaskSummary) error {
	if summary.ID == "" || !validTaskState(summary.State) {
		return nil
	}
	writeCtx, cancel := context.WithTimeout(ctx, stateWriteTimeout)
	defer cancel()
	return db.Transaction(writeCtx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		row, err := q.UpdaterTaskGetForUpdate(writeCtx, summary.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("updater: read task for synchronization: %w", err)
		}
		if terminalState(row.State) || !updaterTransitionAllowed(row.State, summary.State) {
			return nil
		}
		backupChanged := summary.BackupPath != "" && (row.BackupPath == nil || *row.BackupPath != summary.BackupPath)
		errorChanged := !sameOptionalString(row.ErrorCode, summary.ErrorCode)
		hashChanged := summary.ManifestSHA256 != "" && row.ManifestSHA256 != summary.ManifestSHA256 ||
			summary.PackageSHA256 != "" && row.PackageSHA256 != summary.PackageSHA256
		if row.State == summary.State && !backupChanged && !errorChanged && !hashChanged {
			return nil
		}
		updatedAt := parseUpdaterTime(summary.UpdatedAt)
		if row.UpdatedAt.Valid && updatedAt.Before(row.UpdatedAt.Time) {
			updatedAt = row.UpdatedAt.Time
		}
		detail, err := json.Marshal(map[string]any{
			"source":               "updater",
			"backupPath":           summary.BackupPath,
			"recoveryInstructions": summary.RecoveryInstructions,
		})
		if err != nil {
			return fmt.Errorf("updater: encode synchronization detail: %w", err)
		}
		params := sqlc.UpdaterTaskSyncParams{
			State:          summary.State,
			ManifestSHA256: summary.ManifestSHA256,
			PackageSHA256:  summary.PackageSHA256,
			ErrorCode:      summary.ErrorCode,
			UpdatedAt:      pgtype.Timestamptz{Time: updatedAt, Valid: true},
			ID:             summary.ID,
		}
		if summary.BackupPath != "" {
			backup := summary.BackupPath
			params.BackupPath = &backup
		}
		if err := q.UpdaterTaskSync(writeCtx, params); err != nil {
			return fmt.Errorf("updater: synchronize task %s: %w", summary.ID, err)
		}
		return q.UpdaterTaskAuditCreate(writeCtx, sqlc.UpdaterTaskAuditCreateParams{
			TaskID:    summary.ID,
			Action:    "state_synced",
			FromState: row.State,
			ToState:   summary.State,
			ErrorCode: summary.ErrorCode,
			Detail:    detail,
		})
	})
}

// ReconcileWithStatus marks durable active tasks that the updater no longer
// knows as interrupted, after synchronizing the reported task summaries.
func (s *Service) ReconcileWithStatus(ctx context.Context, summaries []updaterproto.TaskSummary) error {
	if err := s.SyncUpdaterTasks(ctx, summaries); err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(ctx, stateWriteTimeout)
	defer cancel()
	rows, err := s.queries.UpdaterTaskListRecent(writeCtx, maxRecentTaskLimit)
	if err != nil {
		return fmt.Errorf("updater: list recent tasks: %w", err)
	}
	reported := make(map[string]struct{}, len(summaries))
	for _, summary := range summaries {
		reported[summary.ID] = struct{}{}
	}
	for _, row := range rows {
		if terminalState(row.State) || s.isPreparing(row.ID) {
			continue
		}
		if _, ok := reported[row.ID]; ok {
			continue
		}
		err := db.Transaction(writeCtx, s.pool, func(tx pgx.Tx) error {
			q := s.queries.WithTx(tx)
			current, err := q.UpdaterTaskGetForUpdate(writeCtx, row.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			if terminalState(current.State) || s.isPreparing(current.ID) {
				return nil
			}
			backup := ""
			if current.BackupPath != nil {
				backup = *current.BackupPath
			}
			recovery := recoveryText(backup, "the local updater service did not report this unfinished task after a restart; verify the running release and database backup before retrying")
			detail, _ := json.Marshal(map[string]any{"source": "core", "recoveryInstructions": recovery})
			now := time.Now().UTC()
			if current.UpdatedAt.Valid && now.Before(current.UpdatedAt.Time) {
				now = current.UpdatedAt.Time
			}
			code := "interrupted"
			if err := q.UpdaterTaskSync(writeCtx, sqlc.UpdaterTaskSyncParams{
				State:     updaterproto.TaskStateFailed,
				ErrorCode: &code,
				UpdatedAt: pgtype.Timestamptz{Time: now, Valid: true},
				ID:        current.ID,
			}); err != nil {
				return err
			}
			return q.UpdaterTaskAuditCreate(writeCtx, sqlc.UpdaterTaskAuditCreateParams{
				TaskID:    current.ID,
				Action:    "interrupted",
				FromState: current.State,
				ToState:   updaterproto.TaskStateFailed,
				ErrorCode: &code,
				Detail:    detail,
			})
		})
		if err != nil {
			return fmt.Errorf("updater: mark interrupted task %s: %w", row.ID, err)
		}
	}
	return nil
}

func (s *Service) failTask(ctx context.Context, taskID, actorID, code, recovery string, extra map[string]any) error {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stateWriteTimeout)
	defer cancel()
	detailMap := map[string]any{"recoveryInstructions": recovery}
	for key, value := range extra {
		detailMap[key] = value
	}
	detail, err := json.Marshal(detailMap)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return db.Transaction(writeCtx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		row, err := q.UpdaterTaskGet(writeCtx, taskID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if terminalState(row.State) {
			return nil
		}
		errorCode := code
		if len(errorCode) > 128 {
			errorCode = errorCode[:128]
		}
		if err := q.UpdaterTaskSync(writeCtx, sqlc.UpdaterTaskSyncParams{
			State:     updaterproto.TaskStateFailed,
			ErrorCode: &errorCode,
			UpdatedAt: pgtype.Timestamptz{Time: now, Valid: true},
			ID:        taskID,
		}); err != nil {
			return err
		}
		var actor *string
		if actorID != "" {
			actor = &actorID
		}
		return q.UpdaterTaskAuditCreate(writeCtx, sqlc.UpdaterTaskAuditCreateParams{
			TaskID:      taskID,
			ActorUserID: actor,
			Action:      "failed",
			FromState:   row.State,
			ToState:     updaterproto.TaskStateFailed,
			ErrorCode:   &errorCode,
			Detail:      detail,
		})
	})
}

// RecentTasks returns the newest durable task summaries.
func (s *Service) RecentTasks(ctx context.Context, limit int) ([]Task, error) {
	if limit < 1 {
		limit = recentTaskLimit
	}
	if limit > maxRecentTaskLimit {
		limit = maxRecentTaskLimit
	}
	rows, err := s.queries.UpdaterTaskListRecent(ctx, int32(limit))
	if err != nil {
		return nil, fmt.Errorf("updater: list tasks: %w", err)
	}
	tasks := make([]Task, 0, len(rows))
	for _, row := range rows {
		task := taskFromRow(row)
		if task.State == updaterproto.TaskStateFailed || task.State == updaterproto.TaskStateRolledBack {
			task.RecoveryInstructions = s.latestRecovery(ctx, row.ID)
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}

// TaskDetail returns one task and its append-only audit records.
func (s *Service) TaskDetail(ctx context.Context, taskID string) (Task, []Audit, error) {
	row, err := s.queries.UpdaterTaskGet(ctx, taskID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, nil, &Error{Code: CodeNotFound, Message: "no such upgrade or rollback task"}
	}
	if err != nil {
		return Task{}, nil, fmt.Errorf("updater: read task: %w", err)
	}
	auditRows, err := s.queries.UpdaterTaskAuditListByTask(ctx, taskID)
	if err != nil {
		return Task{}, nil, fmt.Errorf("updater: list task audit: %w", err)
	}
	task := taskFromRow(row)
	audits := make([]Audit, 0, len(auditRows))
	for _, record := range auditRows {
		detail := json.RawMessage(record.Detail)
		if len(detail) == 0 {
			detail = json.RawMessage("null")
		}
		audits = append(audits, Audit{
			ID:          record.ID,
			TaskID:      record.TaskID,
			ActorUserID: record.ActorUserID,
			Action:      record.Action,
			FromState:   record.FromState,
			ToState:     record.ToState,
			ErrorCode:   record.ErrorCode,
			Detail:      detail,
			CreatedAt:   formatTime(record.CreatedAt),
		})
		if recovery := recoveryFromDetail(record.Detail); recovery != "" {
			task.RecoveryInstructions = recovery
		}
	}
	return task, audits, nil
}

func (s *Service) latestRecovery(ctx context.Context, taskID string) string {
	audits, err := s.queries.UpdaterTaskAuditListByTask(ctx, taskID)
	if err != nil {
		return ""
	}
	recovery := ""
	for _, record := range audits {
		if value := recoveryFromDetail(record.Detail); value != "" {
			recovery = value
		}
	}
	return recovery
}

func recoveryFromDetail(data []byte) string {
	var detail map[string]any
	if len(data) == 0 || json.Unmarshal(data, &detail) != nil {
		return ""
	}
	value, _ := detail["recoveryInstructions"].(string)
	return value
}

func taskFromRow(row sqlc.UpdaterTask) Task {
	return Task{
		ID:             row.ID,
		Kind:           row.Kind,
		State:          row.State,
		FromVersion:    row.FromVersion,
		ToVersion:      row.ToVersion,
		Channel:        row.Channel,
		OperatorID:     row.OperatorID,
		ManifestSHA256: row.ManifestSHA256,
		PackageSHA256:  row.PackageSHA256,
		BackupPath:     row.BackupPath,
		ErrorCode:      row.ErrorCode,
		CreatedAt:      formatTime(row.CreatedAt),
		UpdatedAt:      formatTime(row.UpdatedAt),
		StartedAt:      formatOptionalTime(row.StartedAt),
		FinishedAt:     formatOptionalTime(row.FinishedAt),
	}
}

func formatTime(value pgtype.Timestamptz) string {
	if !value.Valid {
		return ""
	}
	return value.Time.UTC().Format(time.RFC3339)
}

func formatOptionalTime(value pgtype.Timestamptz) *string {
	if !value.Valid {
		return nil
	}
	formatted := value.Time.UTC().Format(time.RFC3339)
	return &formatted
}

func parseUpdaterTime(value string) time.Time {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}

func terminalState(state string) bool {
	return state == updaterproto.TaskStateSucceeded || state == updaterproto.TaskStateFailed || state == updaterproto.TaskStateRolledBack
}

func updaterTransitionAllowed(from, to string) bool {
	if terminalState(to) {
		return true
	}
	return updaterStateRank(to) >= updaterStateRank(from)
}

func updaterStateRank(state string) int {
	switch state {
	case updaterproto.TaskStatePending:
		return 1
	case updaterproto.TaskStatePreparing:
		return 2
	case updaterproto.TaskStateBackingUp:
		return 3
	case updaterproto.TaskStateDownloading:
		return 4
	case updaterproto.TaskStateVerifying:
		return 5
	case updaterproto.TaskStateMigrating:
		return 6
	case updaterproto.TaskStateSwitching:
		return 7
	case updaterproto.TaskStateVerifyingHealth:
		return 8
	default:
		return 100
	}
}

func validTaskState(state string) bool {
	switch state {
	case updaterproto.TaskStatePending, updaterproto.TaskStatePreparing, updaterproto.TaskStateBackingUp,
		updaterproto.TaskStateDownloading, updaterproto.TaskStateVerifying, updaterproto.TaskStateMigrating,
		updaterproto.TaskStateSwitching, updaterproto.TaskStateVerifyingHealth,
		updaterproto.TaskStateSucceeded, updaterproto.TaskStateFailed, updaterproto.TaskStateRolledBack:
		return true
	default:
		return false
	}
}

func sameOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func newTaskID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func recoveryText(backupPath, reason string) string {
	backup := backupPath
	if backup == "" {
		backup = "(no backup path recorded)"
	}
	return fmt.Sprintf("%s. Database backup: %s. Restore the dump after stopping the service, then validate the release and /healthz before restarting.", reason, backup)
}

func stateWriteContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), stateWriteTimeout)
}

func (s *Service) isPreparing(taskID string) bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	_, ok := s.preparing[taskID]
	return ok
}
