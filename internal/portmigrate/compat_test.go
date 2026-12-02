/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/passwd"
)

func column(name, dataType, udt string, charMax int32) columnInfo {
	return columnInfo{Name: name, Type: dataType, UDT: udt, CharMax: charMax, Nullable: true}
}

func enumLabels(values ...string) map[string][]string {
	return map[string][]string{"note_visibility_enum": values}
}

func TestPlanComparesColumnTypes(t *testing.T) {
	base := enumLabels("public", "home", "followers", "specified")

	cases := []struct {
		name string
		src  columnInfo
		dst  columnInfo
		srcE map[string][]string
		dstE map[string][]string
		want compatLevel
	}{
		{
			name: "the same enum",
			src:  column("visibility", "USER-DEFINED", "note_visibility_enum", 0),
			dst:  column("visibility", "USER-DEFINED", "note_visibility_enum", 0),
			srcE: base, dstE: base, want: compatSame,
		},
		{
			name: "a label the target does not know",
			src:  column("visibility", "USER-DEFINED", "note_visibility_enum", 0),
			dst:  column("visibility", "USER-DEFINED", "note_visibility_enum", 0),
			srcE: enumLabels("public", "home", "limited"), dstE: base, want: compatFatal,
		},
		{
			name: "the old spelling of the name of an enum",
			src:  column("visibility", "USER-DEFINED", "note_Visibility_enum", 0),
			dst:  column("visibility", "USER-DEFINED", "note_visibility_enum", 0),
			srcE: base, dstE: base, want: compatWarn,
		},
		{
			name: "a varchar where the port holds an enum",
			src:  column("visibility", "character varying", "varchar", 32),
			dst:  column("visibility", "USER-DEFINED", "note_visibility_enum", 0),
			srcE: base, dstE: base, want: compatFatal,
		},
		{
			name: "a shorter varchar",
			src:  column("cw", "character varying", "varchar", 1024),
			dst:  column("cw", "character varying", "varchar", 512),
			want: compatWarn,
		},
		{
			name: "json against jsonb",
			src:  column("reactions", "json", "json", 0),
			dst:  column("reactions", "jsonb", "jsonb", 0),
			want: compatWarn,
		},
		{
			name: "a timestamp with a different time zone",
			src:  column("createdAt", "timestamp without time zone", "timestamp", 0),
			dst:  column("createdAt", "timestamp with time zone", "timestamptz", 0),
			want: compatWarn,
		},
		{
			name: "arrays of different elements",
			src:  column("fileIds", "ARRAY", "_varchar", 0),
			dst:  column("fileIds", "ARRAY", "_text", 0),
			want: compatFatal,
		},
		{
			name: "a value of another kind",
			src:  column("count", "integer", "int4", 0),
			dst:  column("count", "boolean", "bool", 0),
			want: compatFatal,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, why := classifyColumn(c.src, c.dst, c.srcE, c.dstE)
			if got != c.want {
				t.Fatalf("the column was classed as %d (%s), the test wants %d", got, why, c.want)
			}
		})
	}
}

func TestPlanRefusesIncompatibleColumn(t *testing.T) {
	source := []columnInfo{
		column("id", "character varying", "varchar", 32),
		column("visibility", "character varying", "varchar", 32),
	}
	target := []columnInfo{
		column("id", "character varying", "varchar", 32),
		column("visibility", "USER-DEFINED", "note_visibility_enum", 0),
	}
	compat := compatOptions{
		SourceEnums: enumLabels("public", "home"),
		TargetEnums: enumLabels("public", "home"),
	}

	plan := planTable("note", source, target, nil, compat)
	if plan.Copy {
		t.Fatal("the plan copies a table whose visibility is a varchar in the source and an enum here")
	}
	if len(plan.Incompatible) != 1 {
		t.Fatalf("the plan names %d incompatible columns, it wants one: %v", len(plan.Incompatible), plan.Incompatible)
	}

	compat.AllowDrift = true
	drifted := planTable("note", source, target, nil, compat)
	if !drifted.Copy {
		t.Fatal("the operator allowed the drift, so the table has to be copied")
	}
	if len(drifted.Warnings) != 1 || len(drifted.Incompatible) != 0 {
		t.Fatalf("the drift is not named: warnings %v, incompatible %v", drifted.Warnings, drifted.Incompatible)
	}
}

func TestPlanRefusesMissingRequiredColumn(t *testing.T) {
	source := []columnInfo{column("id", "character varying", "varchar", 32)}
	target := []columnInfo{
		column("id", "character varying", "varchar", 32),
		{Name: "noteId", Type: "character varying", UDT: "varchar", CharMax: 32},
	}
	plan := planTable("note_edit", source, target, nil, compatOptions{})
	if plan.Copy || len(plan.Missing) != 1 {
		t.Fatalf("the plan has to refuse the table and name the missing column: %+v", plan)
	}
}

func TestIceshrimpProfileNamesJavaScriptLineage(t *testing.T) {
	profile, ok := ProfileOf("iceshrimp")
	if !ok || profile.Name != "iceshrimp-js" {
		t.Fatalf("the old name has to resolve to the JavaScript profile: %+v, %v", profile, ok)
	}
	if _, ok := ProfileOf("iceshrimp-js"); !ok {
		t.Fatal("the new name does not resolve")
	}
	if _, ok := ProfileOf("iceshrimp-net"); ok {
		t.Fatal("a profile of a program with no schema in common must not resolve")
	}
	for _, name := range ProfileNames() {
		if name == "iceshrimp" {
			t.Fatal("the ambiguous old name is still offered as a profile")
		}
	}
}

func TestLatestSchemaVersionIsLastEmbeddedMigration(t *testing.T) {
	version, err := latestSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if version == "" || version <= "0000_upstream_schema" {
		t.Fatalf("the embedded migrations answer %q as their last version", version)
	}
}

func TestRefusalsAndSkippedTablesArePartOfTheAnswer(t *testing.T) {
	plan := &Plan{Tables: []TablePlan{
		{Table: "note", Copy: true},
		{Table: "note_edit", Copy: false},
	}}
	report := &Report{Rejected: 3}

	checks := verifyRefusals(plan, Options{}, report)
	if checks[0].OK || checks[1].OK {
		t.Fatalf("refused rows and a skipped table have to fail the run: %+v", checks)
	}
	if verifyRefusals(plan, Options{}, &Report{})[0].OK != true {
		t.Fatal("a run that refused nothing has to pass the check")
	}
	if !verifyRefusals(plan, Options{AllowSkippedTables: true}, report)[1].OK {
		t.Fatal("the operator allowed skipped tables, so that check has to pass")
	}
	if verifyEnumFindings(&Plan{EnumFindings: []string{"note.visibility holds 'limited'"}})[0].OK {
		t.Fatal("a value the enum does not know has to fail the run")
	}
}

func TestAForeignPasswordHashHasToBeVerifiable(t *testing.T) {
	hash, err := passwd.Hash("a password")
	if err != nil {
		t.Fatal(err)
	}
	if !passwd.Verifiable(hash) {
		t.Fatal("a hash this port wrote is not verifiable")
	}
	for _, broken := range []string{
		"$argon2id$v=19$m=999999999,t=3,p=4$c2FsdHNhbHRzYWx0$ZGlnZXN0ZGlnZXN0ZGlnZXN0",
		"$argon2id$v=16$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0$ZGlnZXN0ZGlnZXN0ZGlnZXN0",
		"$2b$not-a-bcrypt-hash",
		"plaintext",
	} {
		if passwd.Verifiable(broken) {
			t.Fatalf("%q was accepted as a verifiable hash", broken)
		}
	}
}
