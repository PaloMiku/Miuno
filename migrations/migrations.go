/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package migrations holds the database migrations of the backend.
//
// The migrations are applied on top of the base schema and are embedded into
// the binary.
package migrations

import "embed"

// FS includes the package files so embedding also works with zero SQL files.
// Readers select only top-level .sql files.
//
//go:embed *
var FS embed.FS
