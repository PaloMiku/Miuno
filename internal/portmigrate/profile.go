/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package portmigrate moves the database of another instance into this one.
//
// The port reads the same tables as the upstream backend, so an instance of
// Misskey moves in with a dump and a restore. The forks do not: Sharkey adds
// its own tables and columns to the schema of Misskey, and Iceshrimp-JS
// carries two years of drift from Firefish. This package copies the part of
// their schema that the port holds, column by column, and tells the operator
// what it could not carry.
//
// The package is not the migrator of the schema. That one lives in
// `internal/db` and moves a database of this port from one version of the
// schema to the next; this one moves the data of another
// program into a database that is already migrated.
package portmigrate

import (
	"fmt"
	"sort"
)

// Profile is what the package knows of the program the data comes from.
//
// The programs that the port takes data from are the ones the documentation
// of the migration names: Misskey, Sharkey, Iceshrimp-JS and Firefish. The
// first three are the schema of Misskey with tables and columns on top, so the
// copy of them is the intersection of the columns. Firefish stops at 2024-07
// and its notes keep their reactions in a table of their own rather than in
// the cache of the note, so the copy of it rebuilds that cache afterwards
// (`RebuildReactions`). Iceshrimp-JS is a fork of Firefish that took the cache
// of the counts back and left the cache of the pairs to note_reaction, so the
// copy of it fills the pairs and keeps the counts (`RebuildPairCache`).
type Profile struct {
	// Name is the name the operator asks for.
	Name string

	// Aliases are the older names the operator may still pass. The name of
	// the Iceshrimp profile used to be ambiguous: Iceshrimp.NET is a program
	// with no schema in common with Misskey, so the profile now names the
	// JavaScript lineage it was written for.
	Aliases []string

	// SkipTables are the tables that both schemas hold and that the port
	// must not copy.
	//
	// The table of the bookkeeping of the migrations of the source is the
	// case: the port keeps its own record of the migrations it applied, and
	// a row of the source that says a migration ran is a lie about this
	// database.
	SkipTables []string

	// Synth names the columns that the port holds, the source does not, and
	// that the port can fill with a value it knows.
	//
	// The map is read as the table, then the column, then the expression of
	// the source that stands for the column. The expression is written in
	// the language of the database of the source, so it may name nothing of
	// the source and still be a literal.
	Synth map[string]map[string]string

	// RebuildReactions tells that the source keeps the reactions of a note in
	// `note_reaction` only, and that the cache of the note has to be built
	// from the rows of that table after the copy.
	//
	// Firefish dropped the cache of the reactions of a note and kept the
	// table of the rows, which is the direction the port reads both ways: the
	// port writes a row of `note_reaction` and counts the cache in the same
	// transaction (internal/core/reaction), so a source that holds the rows
	// holds everything the cache is made of.
	RebuildReactions bool

	// RebuildPairCache tells that the source keeps the counts of the
	// reactions of a note in the note and drops the cache of the pairs of the
	// account and the reaction, so that only the rows of `note_reaction` hold
	// the pair.
	//
	// The counts are the truth of the source and the copy leaves them alone:
	// Iceshrimp-JS holds `note.reactions` as Misskey does
	// (docs/migration-compatibility.md, the row of Iceshrimp-JS), and a rebuild
	// of the counts from
	// rows that the fork may have pruned would change what the clients of the
	// source see. The pairs are not the truth of anything, they are a cache:
	// the port answers the reaction of a caller out of them only while they
	// are complete, and asks `note_reaction` otherwise
	// (internal/core/note/stream.go:populateMyReaction). A copy that leaves
	// the column empty therefore answers the same and asks the database once
	// per note of a timeline, which is why the pairs are filled.
	RebuildPairCache bool

	// Scheduled names the table and the column of the source that hold the
	// time a note is to be published at.
	//
	// The port keeps the time of a scheduled note in `note_draft`, not in the
	// note, so a source that holds the time in the note hands the copy a note
	// that is published already. The plan counts the rows that wait for a
	// time, so that the operator knows what has to be put into the queue of
	// the scheduled notes again (`postScheduledNote`).
	Scheduled *Scheduled

	// Changes are what the operator has to do by hand after the copy.
	//
	// The copy cannot do them: they reach the queue of the instance, or a
	// table that the port does not hold, and a plan that stays silent about
	// them leaves an instance that looks moved and is not.
	Changes []string
}

// Scheduled is where a source keeps the time of a note that is not published
// yet.
type Scheduled struct {
	Table  string
	Column string
}

// noteEditSynth fills the columns of `note_edit` that a source may not hold.
//
// The port keeps the six columns that the upstream backend held before it
// dropped note editing. A source that held note editing before the revert
// has the same six; a source that holds the table of the newer time may hold
// more (a version that also keeps the mentions, or the poll), and the port
// copies the columns it knows and leaves the rest behind.
var noteEditSynth = map[string]string{
	"cw":      "NULL::varchar(512)",
	"fileIds": "'{}'::varchar[]",
	"text":    "NULL::text",
}

// profiles holds the programs the package takes data from.
var profiles = []Profile{
	{
		Name: "misskey",
		SkipTables: []string{
			"migrations",
			"misskey_go_migrations",
		},
		Synth: map[string]map[string]string{
			"note_edit": noteEditSynth,
		},
	},
	{
		Name: "sharkey",
		SkipTables: []string{
			"migrations",
			"misskey_go_migrations",
		},
		Synth: map[string]map[string]string{
			"note_edit": noteEditSynth,
		},
	},
	{
		Name:    "iceshrimp-js",
		Aliases: []string{"iceshrimp"},
		SkipTables: []string{
			"migrations",
			"misskey_go_migrations",
		},
		Synth: map[string]map[string]string{
			"note_edit": noteEditSynth,
			"antenna": {
				"lastUsedAt": `"createdAt"`,
			},
			"instance": {
				"firstRetrievedAt": `"caughtAt"`,
			},
			"meta": {
				"rootUserId": `(SELECT u.id FROM "user" AS u WHERE u."isAdmin" = TRUE ORDER BY u.id LIMIT 1)`,
			},
		},
		// Iceshrimp-JS inherited the counts of the reactions in the note from
		// Misskey and the rows of note_reaction from Firefish, and dropped the
		// cache of the pairs (docs/migration-compatibility.md, the row of
		// Iceshrimp-JS).
		RebuildPairCache: true,
		Changes: []string{
			"the cache of the pairs of the account and the reaction is filled from note_reaction after the copy, because an Iceshrimp-JS source drops it; the counts of the reactions in the note are the source's and are not recomputed",
		},
	},
	{
		// Firefish is the fork that moved the reactions of a note out of the
		// note and into `note_reaction`, and the only one of the four that
		// needs a step after the copy (docs/migration-compatibility.md, the row
		// of Firefish).
		Name: "firefish",
		SkipTables: []string{
			"migrations",
			"misskey_go_migrations",
		},
		Synth: map[string]map[string]string{
			"note_edit": noteEditSynth,
		},
		RebuildReactions: true,
		Scheduled:        &Scheduled{Table: "note", Column: "scheduledAt"},
		Changes: []string{
			"the reactions of the notes are rebuilt from note_reaction after the copy, because a Firefish source counts none of them in the note",
			"the notes whose note.scheduledAt waits for a time arrive published: -move-scheduled writes them into note_draft and names the drafts, but the queue postScheduledNote still has to be filled by the operator, or they are never sent",
			"the table attestation_challenge and the other tables of Firefish that this instance does not hold are left behind with the rows they carry",
		},
	},
}

// ProfileOf answers with the profile of a program.
func ProfileOf(name string) (Profile, bool) {
	for _, profile := range profiles {
		if profile.Name == name {
			return profile, true
		}
		for _, alias := range profile.Aliases {
			if alias == name {
				return profile, true
			}
		}
	}
	return Profile{}, false
}

// ProfileNames names the programs the package takes data from.
func ProfileNames() []string {
	names := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		names = append(names, profile.Name)
	}
	sort.Strings(names)
	return names
}

// ValidateProfile refuses a profile the package does not hold.
func ValidateProfile(name string) (Profile, error) {
	profile, ok := ProfileOf(name)
	if !ok {
		return Profile{}, fmt.Errorf("portmigrate: no profile %q (the profiles are %v)", name, ProfileNames())
	}
	return profile, nil
}
