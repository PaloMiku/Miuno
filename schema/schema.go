/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package schema holds the database schema of the backend.
//
// The schema is a frozen compatibility snapshot owned by this repository.
// It is embedded into the binary so an installation does not need any file
// beside it or any external source checkout.
//
// It is the base rather than the schema of a running instance: the migrator
// applies it first under the stable migration identifier
// `0000_upstream_schema`, then applies the migrations in this repository.
// The identifier is retained because installations already record it.
package schema

import _ "embed"

// SQL is the base schema of the backend.
//
//go:embed schema.sql
var SQL string
