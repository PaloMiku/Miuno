/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	_ "embed"
	"time"

	"github.com/PaloMiku/miuno/internal/core/serverinfo"
	"github.com/PaloMiku/miuno/internal/server/api"
)

//go:embed sql/admin-index-stats.sql
var adminIndexStatsSQL string

//go:embed sql/admin-table-stats.sql
var adminTableStatsSQL string

// adminGetIndexStats lists the indexes of the database of the instance.
//
// The rules are the ones of the upstream admin/get-index-stats endpoint: the
// list holds every index of the database.
func adminGetIndexStats(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	rows, err := req.Deps.Pool.Query(ctx, adminIndexStatsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []any{}
	for rows.Next() {
		var (
			schema     string
			table      string
			index      string
			tablespace *string
			definition string
		)
		if err := rows.Scan(&schema, &table, &index, &tablespace, &definition); err != nil {
			return nil, err
		}

		out = append(out, map[string]any{
			"schemaname": schema,
			"tablename":  table,
			"indexname":  index,
			"tablespace": tablespace,
			"indexdef":   definition,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// adminGetTableStats tells how many rows the tables of the database hold and
// how much room they take.
//
// The rules are the ones of the upstream admin/get-table-stats endpoint: the
// answer holds one entry per table, with the number of the rows and the size
// of the table in bytes.
func adminGetTableStats(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	rows, err := req.Deps.Pool.Query(ctx, adminTableStatsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]any{}
	for rows.Next() {
		var (
			table string
			count float64
			size  int64
		)
		if err := rows.Scan(&table, &count, &size); err != nil {
			return nil, err
		}

		out[table] = map[string]any{
			"count": int64(count),
			"size":  size,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// adminGetUserIPs lists the addresses an account called the instance from.
//
// The rules are the ones of the upstream admin/get-user-ips endpoint: the list
// holds the newest addresses of the account.
func adminGetUserIPs(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	addresses, err := req.Deps.Users.IPs(ctx, userID, 30)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for _, address := range addresses {
		out = append(out, map[string]any{
			"ip":        address.IP,
			"createdAt": address.CreatedAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		})
	}
	return out, nil
}

// adminServerInfo tells the state of the machine the instance runs on.
//
// The rules are the ones of the upstream admin/server-info endpoint.
func adminServerInfo(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	version, err := serverinfo.DatabaseVersion(ctx, req.Deps.Queries)
	if err != nil {
		return nil, err
	}

	return serverinfo.Pack(serverinfo.Read(), version), nil
}
