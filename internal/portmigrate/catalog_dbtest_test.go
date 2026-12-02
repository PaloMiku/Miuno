//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	_ "embed"
	"reflect"
	"testing"

	"github.com/PaloMiku/miuno/internal/dbtest"
)

//go:embed testdata/catalog.sql
var catalogFixture string

func TestCatalogQueriesOnCustomSchema(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(ctx, catalogFixture); err != nil {
		t.Fatal(err)
	}
	tables, err := readTables(ctx, pool, "catalog_fixture")
	if err != nil || len(tables) != 2 || !tables["example"] || !tables["child"] {
		t.Fatalf("tables = %v, %v", tables, err)
	}
	columns, err := readColumns(ctx, pool, "catalog_fixture")
	if err != nil {
		t.Fatal(err)
	}
	want := []columnInfo{
		{Name: "id", Type: "character varying", UDT: "varchar", CharMax: 12},
		{Name: "optional", Type: "text", UDT: "text", Nullable: true},
		{Name: "amount", Type: "integer", UDT: "int4", HasDefault: true},
		{Name: "calculated", Type: "integer", UDT: "int4", Nullable: true, Generated: true},
		{Name: "happened_at", Type: "timestamp with time zone", UDT: "timestamptz", Precision: 3, Nullable: true},
	}
	got := columns["example"]
	if len(got) != len(want) {
		t.Fatalf("columns = %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("column %d = %#v, want %#v", i, got[i], want[i])
		}
	}
	keys, err := readPrimaryKeys(ctx, pool, "catalog_fixture")
	if err != nil || !reflect.DeepEqual(keys["child"], []string{"first", "second"}) || !reflect.DeepEqual(keys["example"], []string{"id"}) {
		t.Fatalf("primary keys = %v, %v", keys, err)
	}
	parents, err := readForeignKeys(ctx, pool, "catalog_fixture")
	if err != nil || !reflect.DeepEqual(parents["child"], []string{"example"}) {
		t.Fatalf("foreign keys = %v, %v", parents, err)
	}
	foreignColumns, err := readForeignKeyColumns(ctx, pool, "catalog_fixture")
	if err != nil || !reflect.DeepEqual(foreignColumns["child"], []foreignKey{{Column: "parent_id", Parent: "example"}}) {
		t.Fatalf("foreign key columns = %v, %v", foreignColumns, err)
	}
	enums, err := enumValues(ctx, pool, "catalog_fixture")
	if err != nil || !reflect.DeepEqual(enums["test_status"], []string{"draft", "published"}) {
		t.Fatalf("enum labels = %v, %v", enums, err)
	}
	estimate, err := estimateRows(ctx, pool, "catalog_fixture", "absent")
	if err != nil || estimate != 0 {
		t.Fatalf("estimate for absent table = %d, %v", estimate, err)
	}
	for _, tc := range []struct {
		schema, table, column string
		want                  bool
	}{
		{"catalog_fixture", "example", "amount", true},
		{"catalog_fixture", "example", "absent", false},
		{"public", "example", "amount", false},
	} {
		got, err := hasColumn(ctx, pool, tc.schema, tc.table, tc.column)
		if err != nil || got != tc.want {
			t.Errorf("hasColumn(%s, %s, %s) = %v, %v", tc.schema, tc.table, tc.column, got, err)
		}
	}
	version, err := detectSource(ctx, pool, "catalog_fixture")
	if err != nil || version.HasMigrations {
		t.Fatalf("source with no migrations = %#v, %v", version, err)
	}
}
