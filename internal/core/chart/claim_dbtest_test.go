//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	"testing"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestChartDefinitionsMatchDatabaseColumns(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	columns, err := sqlc.New(pool).PortMigrateCatalogColumns(ctx, "public")
	if err != nil {
		t.Fatal(err)
	}
	byTable := map[string]map[string]string{}
	for _, column := range columns {
		if byTable[column.TableName] == nil {
			byTable[column.TableName] = map[string]string{}
		}
		byTable[column.TableName][column.ColumnName] = column.DataType
	}
	for _, def := range All() {
		for _, span := range []Span{SpanHour, SpanDay} {
			table := span.Table(def.Name)
			for _, name := range []string{"id", "date"} {
				if got := byTable[table][name]; got != "integer" {
					t.Errorf("%s.%s has type %q, want integer", table, name, got)
				}
			}
			if _, exists := byTable[table]["group"]; exists != def.Grouped {
				t.Errorf("%s group presence = %v, definition grouped = %v", table, exists, def.Grouped)
			}
			for _, column := range def.Columns {
				name := columnName(column.Name)
				switch got := byTable[table][name]; got {
				case "smallint", "integer", "bigint":
				default:
					t.Errorf("%s.%s has unexpected type %q", table, name, got)
				}
				if column.UniqueIncrement && byTable[table][itemsName(column.Name)] != "ARRAY" {
					t.Errorf("%s.%s is not an array", table, itemsName(column.Name))
				}
			}
		}
	}
}

func TestClaimAllCharts(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	for _, def := range All() {
		for _, span := range []Span{SpanHour, SpanDay, "other"} {
			t.Run(def.Name+"/"+string(span), func(t *testing.T) {
				counter := NewCounter(pool, def)
				date := 123456
				if span == "other" {
					date++
				}
				first, fresh, err := counter.claim(ctx, tx, span, date, nil)
				if err != nil || !fresh {
					t.Fatalf("first claim = %d, %v, %v", first, fresh, err)
				}
				again, fresh, err := counter.claim(ctx, tx, span, date, nil)
				if err != nil || fresh || again != first {
					t.Fatalf("repeat claim = %d, %v, %v; want %d, false, nil", again, fresh, err, first)
				}
				if def.Grouped {
					group := "alice"
					other, fresh, err := counter.claim(ctx, tx, span, date, &group)
					if err != nil || !fresh || other == first {
						t.Fatalf("group claim = %d, %v, %v; first ID %d", other, fresh, err, first)
					}
					again, fresh, err = counter.claim(ctx, tx, span, date, &group)
					if err != nil || fresh || again != other {
						t.Fatalf("repeat group claim = %d, %v, %v; want %d, false, nil", again, fresh, err, other)
					}
				}
			})
		}
	}
}

func TestClaimRejectsDateOutsideIntegerRange(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	for _, date := range []int64{-2147483649, 2147483648} {
		if int64(int(date)) != date {
			t.Skip("int cannot represent a date outside the database integer range")
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = NewCounter(pool, Notes).claim(ctx, tx, SpanHour, int(date), nil)
		_ = tx.Rollback(ctx)
		if err == nil {
			t.Errorf("date %d was accepted", date)
		}
	}
}
