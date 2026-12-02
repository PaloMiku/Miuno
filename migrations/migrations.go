/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package migrations holds the database migrations of the backend.
//
// The migrations are applied on top of the base schema and are embedded into
// the binary.
package migrations

import "embed"

// FS holds every migration of the backend.
//
//go:embed *.sql
var FS embed.FS
