/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	_ "embed"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// querier is the read side of a connection and of a transaction alike.
//
// The copy reads the source inside one repeatable-read transaction, so the
// functions that read it cannot ask for a *pgx.Conn: they have to accept the
// transaction too. Everything that writes keeps a connection of its own.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

//go:embed sql/enum-values.sql
var enumValuesSQL string

// compatLevel is how a column of the source relates to the column of the same
// name in this instance.
type compatLevel int

const (
	compatSame compatLevel = iota
	// compatWarn is a difference that PostgreSQL or the driver converts
	// without losing the value: a shorter varchar, json against jsonb, a
	// timestamp with a different time zone. It is worth naming, not worth
	// refusing a table for.
	compatWarn
	// compatFatal is a difference that makes an INSERT fail for every row
	// that carries such a value, or silently changes the value.
	compatFatal
)

// compatOptions is what the plan needs in order to compare two columns.
type compatOptions struct {
	// SourceEnums and TargetEnums hold the labels of every enum type of the
	// two schemas, keyed by information_schema.columns.udt_name.
	SourceEnums map[string][]string
	TargetEnums map[string][]string
	// AllowDrift lets the operator copy a table whose columns are fatally
	// different. The plan keeps naming them.
	AllowDrift bool
}

// enumValues answers with the labels of every enum type of a schema.
//
// Two databases may hold an enum of the same name with a different set of
// labels: the upstream chain rebuilds its enums by renaming the old type,
// creating the new one and casting the column, so a fork that stopped earlier
// in the chain holds a different set. A label that the target does not know
// makes every row that carries it fail.
func enumValues(ctx context.Context, conn querier, schema string) (map[string][]string, error) {
	rows, err := conn.Query(ctx, enumValuesSQL, schema)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the enums of %s: %w", schema, err)
	}
	defer rows.Close()

	out := map[string][]string{}
	for rows.Next() {
		var name string
		var labels []string
		if err := rows.Scan(&name, &labels); err != nil {
			return nil, err
		}
		out[name] = labels
	}
	return out, rows.Err()
}

// classifyColumn answers with how a value of a column of the source fits the
// column of the same name in this instance.
//
// The plan used to ask only whether the name was there. Two schemas of the
// same lineage can hold the same name with a different type: a fork may keep
// a visibility as varchar while the port holds an enum, or hold an enum whose
// labels the port does not know. A copy that takes the name at face value
// hands every one of those rows to the INSERT and refuses them one by one,
// which looks like a successful copy with a long list of rejects.
func classifyColumn(src, dst columnInfo, srcEnums, dstEnums map[string][]string) (compatLevel, string) {
	if src.Type == dst.Type {
		switch src.Type {
		case "USER-DEFINED":
			return classifyEnum(src, dst, srcEnums, dstEnums)
		case "ARRAY":
			if src.UDT != dst.UDT {
				return compatFatal, fmt.Sprintf("array elements %s -> %s", src.UDT, dst.UDT)
			}
		case "character varying", "character":
			if dst.CharMax > 0 && (src.CharMax == 0 || src.CharMax > dst.CharMax) {
				return compatWarn, fmt.Sprintf("length %d -> %d", src.CharMax, dst.CharMax)
			}
		}
		return compatSame, ""
	}

	// A few pairs of different types are conversions that the driver or the
	// database performs without losing the value. Everything else would
	// arrive as a different kind of value or not arrive at all.
	switch {
	case isTextual(src.Type) && isTextual(dst.Type):
		return compatWarn, fmt.Sprintf("%s -> %s", src.Type, dst.Type)
	case (src.Type == "json" && dst.Type == "jsonb") || (src.Type == "jsonb" && dst.Type == "json"):
		return compatWarn, fmt.Sprintf("%s -> %s", src.Type, dst.Type)
	case isTimestamp(src.Type) && isTimestamp(dst.Type):
		return compatWarn, fmt.Sprintf("%s -> %s", src.Type, dst.Type)
	case isIntegerWidening(src.Type, dst.Type):
		return compatWarn, fmt.Sprintf("%s -> %s", src.Type, dst.Type)
	default:
		return compatFatal, fmt.Sprintf("%s -> %s", src.Type, dst.Type)
	}
}

// classifyEnum compares two columns that the database calls USER-DEFINED.
func classifyEnum(src, dst columnInfo, srcEnums, dstEnums map[string][]string) (compatLevel, string) {
	if src.UDT != dst.UDT {
		// The upstream chain once renamed an enum only to change the case of
		// its name. A fork may hold the old spelling with the same labels.
		return compatWarn, fmt.Sprintf("enum type %s -> %s", src.UDT, dst.UDT)
	}

	srcLabels, dstLabels := srcEnums[src.UDT], dstEnums[dst.UDT]
	if len(srcLabels) == 0 || len(dstLabels) == 0 {
		return compatWarn, "the labels of the enum could not be read"
	}

	known := make(map[string]bool, len(dstLabels))
	for _, label := range dstLabels {
		known[label] = true
	}
	missing := make([]string, 0)
	for _, label := range srcLabels {
		if !known[label] {
			missing = append(missing, label)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return compatWarn, "the target enum lacks labels: " + strings.Join(missing, ", ")
	}
	return compatSame, ""
}

func isTextual(dataType string) bool {
	switch dataType {
	case "text", "character varying", "character":
		return true
	default:
		return false
	}
}

func isTimestamp(dataType string) bool {
	switch dataType {
	case "timestamp with time zone", "timestamp without time zone":
		return true
	default:
		return false
	}
}

// isIntegerWidening tells whether a value of the source integer type fits the
// wider integer type of this instance without loss.
func isIntegerWidening(src, dst string) bool {
	switch src {
	case "smallint":
		return dst == "integer" || dst == "bigint"
	case "integer":
		return dst == "bigint"
	default:
		return false
	}
}
