/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/migrations"
	"github.com/PaloMiku/miuno/schema"
)

// upstreamTipTimestamp is the timestamp of the last migration of the upstream
// backend in the checkout the port was built against
// (packages/backend/migration/1791109435844-FollowApprovalByAccountAge.js).
//
// It is written here rather than read from the checkout because a released
// binary carries no checkout. Raise it when the upstream is upgraded.
const upstreamTipTimestamp = 1791109435844

// SourceVersion is what the copy could learn about the program of the source
// out of the table where it records its own migrations.
type SourceVersion struct {
	// HasMigrations tells whether the source holds a TypeORM migrations
	// table at all. A fork with a lineage of its own may not.
	HasMigrations bool
	// Applied is the number of migrations the source records.
	Applied int64
	// LastTimestamp and LastName name the last one of them.
	LastTimestamp int64
	LastName      string
	// BehindUpstream says the source stopped before the tip of the upstream
	// chain the port was built against, so it is missing columns and tables.
	BehindUpstream bool
}

// latestSchemaVersion answers with the last version the migrator of this
// binary applies. The target database has to hold it before a copy starts:
// a database that is one migration behind is missing columns that the plan
// reads, and a database that was never migrated holds none of them.
func latestSchemaVersion() (string, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return "", fmt.Errorf("portmigrate: read the embedded migrations: %w", err)
	}
	latest := schema.Version
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, _, _ := strings.Cut(entry.Name(), "_")
		if version > latest {
			latest = version
		}
	}
	return latest, nil
}

// detectSource reads the bookkeeping of the migrations of the source.
//
// The port used to take the name of the profile at face value: an operator
// could ask for `misskey` and hand it a database that stopped two years
// earlier. The plan then copied the columns both held and said nothing about
// the ones the source never grew. Naming the last migration makes the gap
// visible before a row is written.
func detectSource(ctx context.Context, conn querier, schema string) (SourceVersion, error) {
	found, err := sqlc.New(conn).PortMigrateCatalogHasTable(ctx, sqlc.PortMigrateCatalogHasTableParams{
		SchemaName: schema, TableName: "migrations",
	})
	if err != nil {
		return SourceVersion{}, fmt.Errorf("portmigrate: look for the migrations of the source: %w", err)
	}
	if !found {
		return SourceVersion{}, nil
	}

	var version SourceVersion
	query := `SELECT count(*), COALESCE(max(` + quote("timestamp") + `), 0),
	                 COALESCE((array_agg(name ORDER BY ` + quote("timestamp") + ` DESC))[1], '')
	          FROM ` + quote(schema) + `.migrations`
	if err := conn.QueryRow(ctx, query).Scan(&version.Applied, &version.LastTimestamp, &version.LastName); err != nil {
		return SourceVersion{}, fmt.Errorf("portmigrate: read the migrations of the source: %w", err)
	}
	version.HasMigrations = true
	version.BehindUpstream = version.LastTimestamp > 0 && version.LastTimestamp < upstreamTipTimestamp
	return version, nil
}
