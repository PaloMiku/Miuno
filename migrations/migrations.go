/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package migrations holds the database migrations of the backend.
//
// The migrations are applied on top of the base schema and are embedded into
// the binary.
package migrations

import (
	"embed"
	"strings"
)

// FS includes the package files so embedding also works with zero SQL files.
// Readers select only top-level .sql files.
//
//go:embed *
var FS embed.FS

//go:embed minimum_version
var minimumSupportedVersion string

// MinimumSupportedVersion returns the oldest migration record a database may
// keep and still be upgraded by this build.
func MinimumSupportedVersion() string {
	return strings.TrimSpace(minimumSupportedVersion)
}
