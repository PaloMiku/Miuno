/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package schema holds the database schema of the backend.
//
// The schema is the upstream Misskey schema, reproduced from the upstream
// migrations with `go run ./tools/schemadump`. It is embedded into the
// binary so that an installation does not need any file beside it.
//
// It is the base of the port rather than the schema of a running instance:
// the migrator applies it first, as `0000_upstream_schema`, and the
// migrations of the migrations package are applied on top of it. The schema
// an instance holds is the one `internal/db` records in its baseline.
// The three files and the generators they come from are described in
// `docs/database-schema.md`.
package schema

import _ "embed"

// SQL is the base schema of the backend.
//
//go:embed schema.sql
var SQL string
