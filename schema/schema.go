/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package schema embeds the Miuno installation snapshot.
package schema

import _ "embed"

// Snapshot installs a clean database and records exactly the migrations it covers.
//
//go:embed snapshot.sql
var Snapshot string
