/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// All returns every chart that the instance counts.
//
// The list is the one of the upstream `ChartManagementService`: a chart that is
// declared in this package is a chart whose tables the maintenance of the
// instance walks, so a definition that is missing here is a definition whose
// rows nothing ever cleans.
func All() []*Definition {
	return []*Definition{
		ActiveUsers, Drive, Notes, Users,
		PerUserNotes, PerUserDrive, PerUserFollowing, PerUserPv,
		PerUserReactions, ApRequest, Federation, Instance,
	}
}

// TemporaryColumns returns the columns that hold the distinct values of the
// counters of the chart.
func (d *Definition) TemporaryColumns() []string {
	out := make([]string, 0, len(d.Columns))
	for _, column := range d.Columns {
		if column.UniqueIncrement {
			out = append(out, quoteIdentifier(itemsName(column.Name)))
		}
	}
	return out
}

// Clean empties the columns that hold the distinct values of the rows that are
// past their use.
//
// A counter that counts distinct values keeps every value it saw in a column of
// an array, so that the counters that share the values of other counters can
// intersect them. The upstream backend keeps the values for three days and
// empties the rows that are older than one day, and the rows that are older
// than that are the ones that a request of the API reads from a total rather
// than from the values.
//
// The rows themselves stay. A day of the history of the instance is a row of
// the table of the days, and the answer of the API of a chart is built from
// them.
func Clean(ctx context.Context, pool *db.Pool) (int64, error) {
	current := SpanDay.Bucket(time.Now().UTC())
	// The rows of the last day are the ones that the counters of the values
	// are still needed for, and the rows older than three days were emptied
	// by a run before this one.
	gt := current.Add(-3 * 24 * time.Hour).Unix()
	lt := current.Add(-24 * time.Hour).Unix()
	if int64(int32(gt)) != gt || int64(int32(lt)) != lt {
		return 0, fmt.Errorf("chart: cleanup date exceeds the range of the chart date")
	}

	var total int64
	queries := sqlc.New(pool)
	params := sqlc.ChartActiveUsersCleanHourParams{AfterDate: int32(gt), BeforeDate: int32(lt)}

	for _, def := range All() {
		columns := def.TemporaryColumns()
		if len(columns) == 0 {
			// No counter of the chart holds a distinct value, so there is
			// nothing in it to empty.
			continue
		}

		for _, span := range []Span{SpanHour, SpanDay} {
			var count int64
			var err error
			switch def.Name {
			case "active_users":
				if span == SpanHour {
					count, err = queries.ChartActiveUsersCleanHour(ctx, params)
				} else {
					count, err = queries.ChartActiveUsersCleanDay(ctx, sqlc.ChartActiveUsersCleanDayParams(params))
				}
			case "per_user_pv":
				if span == SpanHour {
					count, err = queries.ChartPerUserPvCleanHour(ctx, sqlc.ChartPerUserPvCleanHourParams(params))
				} else {
					count, err = queries.ChartPerUserPvCleanDay(ctx, sqlc.ChartPerUserPvCleanDayParams(params))
				}
			case "federation":
				if span == SpanHour {
					count, err = queries.ChartFederationCleanHour(ctx, sqlc.ChartFederationCleanHourParams(params))
				} else {
					count, err = queries.ChartFederationCleanDay(ctx, sqlc.ChartFederationCleanDayParams(params))
				}
			default:
				return total, fmt.Errorf("chart: no cleanup query for %s", def.Name)
			}
			if err != nil {
				return total, err
			}
			total += count
		}
	}

	return total, nil
}

// Resync recounts the totals of the charts of the instance.
//
// The totals of a chart are the counters that carry over from a row to the next
// one, and they are raised by the writes of the instance rather than counted
// from the tables. A write that was lost - a commit that did not reach the
// table of the chart, a row of a chart that was emptied - leaves a total that
// nothing corrects, and this is what corrects it.
//
// The charts that are counted here are the ones whose upstream `tickMajor` is a
// count of the tables of the instance: the notes and the users. The charts of
// an instance and of the other instances are counted per group by the upstream
// backend, and the charts of an account are left out of its own resync as well
// ("TODO: ユーザーごとのチャートも更新する" in ResyncChartsProcessorService).
func Resync(ctx context.Context, pool *db.Pool) (int64, error) {
	queries := sqlc.New(pool)
	notes, err := queries.ChartNotesTotals(ctx)
	if err != nil {
		return 0, err
	}

	users, err := queries.ChartUsersTotals(ctx)
	if err != nil {
		return 0, err
	}
	maxInt := int64(^uint(0) >> 1)
	if notes.LocalTotal > maxInt || notes.RemoteTotal > maxInt || users.LocalTotal > maxInt || users.RemoteTotal > maxInt {
		return 0, fmt.Errorf("chart: row count exceeds the range of int")
	}

	commits := []struct {
		def    *Definition
		values map[string]int
	}{
		{Notes, map[string]int{"local.total": int(notes.LocalTotal), "remote.total": int(notes.RemoteTotal)}},
		{Users, map[string]int{"local.total": int(users.LocalTotal), "remote.total": int(users.RemoteTotal)}},
	}

	var total int64
	for _, commit := range commits {
		if err := NewCounter(pool, commit.def).Set(ctx, commit.values); err != nil {
			return total, err
		}
		total += int64(len(commit.values))
	}
	return total, nil
}

// Set writes the values of the counters down as they are.
//
// `Commit` writes a change and `Set` writes a number, and the difference
// matters to the maintenance of the instance: a total that was recounted is a
// total that no longer holds the changes that were added to it.
func (c *Counter) Set(ctx context.Context, values map[string]int) error {
	for _, span := range []Span{SpanHour, SpanDay} {
		date := int(span.Bucket(time.Now().UTC()).Unix())

		err := db.Transaction(ctx, c.pool, func(tx pgx.Tx) error {
			id, _, err := c.claim(ctx, tx, span, date, nil)
			if err != nil {
				return err
			}

			row, err := c.readRow(ctx, tx, span, id)
			if err != nil {
				return err
			}

			for name, value := range values {
				column, ok := c.def.column(name)
				if !ok {
					// The name of a counter that the chart does not have
					// is a mistake of the caller, and a value that is
					// dropped in silence is a total that is never written.
					return fmt.Errorf("chart: the chart %s has no counter %q", c.def.Name, name)
				}
				row.values[name] = clamp(value, column.Range)
			}

			return c.writeRow(ctx, tx, span, id, row)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
