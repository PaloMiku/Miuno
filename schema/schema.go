/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package schema embeds the Miuno installation baseline.
package schema

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
)

// SQL is the baseline applied before any release migrations.
//
//go:embed schema.sql
var SQL string

// Version distinguishes databases created from different development baselines.
var Version = fmt.Sprintf("0000_%x", sha256.Sum256([]byte(SQL)))
