/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package updater holds the local protocol and release verification shared by
// the core and the optional miuno-updater service.
package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ProtocolVersion is the version of the Unix socket protocol of the updater.
const ProtocolVersion = "miuno-updater/1"

// Default values of the local updater connection.
const (
	DefaultSocketPath = "/run/miuno-updater/updater.sock"
	DefaultTimeout    = 2 * time.Second
	MaxFrameBytes     = 1 << 20
)

// Action names accepted on the updater socket.
const (
	ActionStatus     = "status"
	ActionReleases   = "releases"
	ActionCheck      = "check"
	ActionCreateTask = "tasks/create"
)

// Capability names the updater advertises in its status answer.
const (
	CapabilityStatus   = "status"
	CapabilityReleases = "releases"
	CapabilityCheck    = "check"
	CapabilityTasks    = "tasks"
)

// Release channels accepted by the updater.
const (
	ChannelStable = "stable"
	ChannelBeta   = "beta"
	ChannelRC     = "rc"
)

// ValidChannel reports whether channel is one of the accepted release channels.
func ValidChannel(channel string) bool {
	switch channel {
	case ChannelStable, ChannelBeta, ChannelRC:
		return true
	default:
		return false
	}
}

// Request is one frame sent to the updater socket.
type Request struct {
	Protocol string          `json:"protocol"`
	ID       string          `json:"id"`
	Action   string          `json:"action"`
	Params   json.RawMessage `json:"params,omitempty"`
}

// Response is one frame answered by the updater socket.
type Response struct {
	Protocol string          `json:"protocol"`
	ID       string          `json:"id"`
	OK       bool            `json:"ok"`
	Result   json.RawMessage `json:"result,omitempty"`
	Error    *ResponseError  `json:"error,omitempty"`
}

// ResponseError is the structured error of a failed request.
type ResponseError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error makes ResponseError an error.
func (e *ResponseError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return fmt.Sprintf("updater: %s", e.Code)
	}
	return fmt.Sprintf("updater: %s: %s", e.Code, e.Message)
}

// Error codes of the updater protocol.
const (
	ErrorInvalidRequest       = "invalid_request"
	ErrorIncompatibleProtocol = "incompatible_protocol"
	ErrorUnsupportedAction    = "unsupported_action"
	ErrorInvalidParams        = "invalid_params"
	ErrorVerificationFailed   = "verification_failed"
	ErrorInternal             = "internal_error"
	ErrorTaskActive           = "task_active"
	ErrorBackupRequired       = "backup_required"
	ErrorNetwork              = "network_error"
	ErrorSourceMismatch       = "source_mismatch"
	ErrorCheckRequired        = "check_required"
	ErrorCheckFailed          = "check_failed"
)

// Task sources select whether the updater reads a local signed package or an
// online release from the configured HTTPS release source.
const (
	TaskSourceLocal  = "local"
	TaskSourceOnline = "online"
)

// MaxReleaseNotesBytes bounds the optional human-readable release notes.
const MaxReleaseNotesBytes = 16 << 10

// Task kinds and states persisted by the updater.
const (
	TaskKindUpgrade  = "upgrade"
	TaskKindRollback = "rollback"

	TaskStatePending         = "pending"
	TaskStatePreparing       = "preparing"
	TaskStateBackingUp       = "backing_up"
	TaskStateDownloading     = "downloading"
	TaskStateVerifying       = "verifying"
	TaskStateMigrating       = "migrating"
	TaskStateSwitching       = "switching"
	TaskStateVerifyingHealth = "verifying_health"
	TaskStateSucceeded       = "succeeded"
	TaskStateFailed          = "failed"
	TaskStateRolledBack      = "rolled_back"
)

// ErrUnavailable reports that the updater socket cannot be reached.
var ErrUnavailable = errors.New("updater: unavailable")

// ErrIncompatible reports that the peer does not speak protocol v1.
var ErrIncompatible = errors.New("updater: incompatible protocol")

// PublicKeyInfo is the public identity of one trusted release signing key.
type PublicKeyInfo struct {
	ID        string `json:"id"`
	Algorithm string `json:"algorithm"`
}

// TaskSummary is the brief state of one recent upgrade or rollback task.
type TaskSummary struct {
	ID                   string  `json:"id"`
	Kind                 string  `json:"kind"`
	State                string  `json:"state"`
	FromVersion          string  `json:"fromVersion"`
	ToVersion            string  `json:"toVersion"`
	ManifestSHA256       string  `json:"manifestSha256,omitempty"`
	PackageSHA256        string  `json:"packageSha256,omitempty"`
	CreatedAt            string  `json:"createdAt"`
	UpdatedAt            string  `json:"updatedAt"`
	ErrorCode            *string `json:"errorCode"`
	BackupPath           string  `json:"backupPath,omitempty"`
	RecoveryInstructions string  `json:"recoveryInstructions,omitempty"`
}

// Status is the answer of the status action.
type Status struct {
	UpdaterVersion string          `json:"updaterVersion"`
	Channel        string          `json:"channel"`
	ReleaseSource  string          `json:"releaseSource"`
	PublicKeys     []PublicKeyInfo `json:"publicKeys"`
	Capabilities   []string        `json:"capabilities"`
	Tasks          []TaskSummary   `json:"tasks"`
}

// CreateTaskParams asks the updater to start one explicit local upgrade or rollback.
type CreateTaskParams struct {
	// TaskID makes submission idempotent when the core retries a request after
	// losing the answer to an accepted call. The core supplies a 24-hex ID.
	TaskID       string `json:"taskId,omitempty"`
	Kind         string `json:"kind"`
	Source       string `json:"source,omitempty"`
	Version      string `json:"version"`
	Channel      string `json:"channel"`
	FromVersion  string `json:"fromVersion"`
	ManifestPath string `json:"manifestPath,omitempty"`
	PackagePath  string `json:"packagePath,omitempty"`
	BackupPath   string `json:"backupPath,omitempty"`
}

// CreateTaskResult is the summary of the newly persisted task.
type CreateTaskResult struct {
	Task TaskSummary `json:"task"`
}

// Release is one verified release manifest advertised by the updater.
type Release struct {
	Version                     string `json:"version"`
	Channel                     string `json:"channel"`
	PackageURL                  string `json:"packageUrl"`
	SHA256                      string `json:"sha256"`
	Size                        int64  `json:"size"`
	MinSupportedVersion         string `json:"minSupportedVersion"`
	MigrationRollbackCompatible bool   `json:"migrationRollbackCompatible"`
	ReleaseNotes                string `json:"releaseNotes,omitempty"`
}

// CheckParams selects the channel for one explicit release check.
type CheckParams struct {
	Channel string `json:"channel,omitempty"`
}

// CheckResult is the verified releases and the latest release for single-release clients.
type CheckResult struct {
	Channel        string    `json:"channel"`
	ReleaseSource  string    `json:"releaseSource"`
	CheckedAt      string    `json:"checkedAt"`
	SignatureValid bool      `json:"signatureValid"`
	Release        *Release  `json:"release,omitempty"`
	Releases       []Release `json:"releases"`
}

// ReleasesParams selects the channel whose verified releases are listed.
type ReleasesParams struct {
	Channel string `json:"channel,omitempty"`
}

// ReleasesResult is the answer of the releases action.
type ReleasesResult struct {
	Channel  string    `json:"channel"`
	Releases []Release `json:"releases"`
}
