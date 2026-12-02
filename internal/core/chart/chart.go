/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package chart holds the counters of the instance over the time.
//
// The upstream implementation lives in the chart engine
// (packages/backend/src/core/chart/core.ts) and in the charts themselves
// (packages/backend/src/core/chart/charts). The engine keeps a row of counters
// per hour and per day in a table, and the charts tell what the counters
// hold.
//
// The upstream backend holds the changes in memory for twenty minutes before
// it writes them down, so that a change of the last minute lands in the
// bucket of the next write. The port writes the changes down at once, so that
// a change lands in the bucket of the moment of the change.
package chart

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The ranges of the columns of the counters.
//
// The upstream schema names them "small", "medium" and "big", and they stand
// for the range of a smallint, of an integer and of a bigint.
const (
	// RangeSmall is the range of a smallint.
	RangeSmall = "small"
	// RangeMedium is the range of an integer.
	RangeMedium = "medium"
	// RangeBig is the range of a bigint.
	RangeBig = "big"
)

// The limits of the ranges.
const (
	smallMin  = -32768
	smallMax  = 32767
	mediumMin = -2147483648
	mediumMax = 2147483647
)

// Column describes one counter of a chart.
type Column struct {
	// Name is the name of the counter.
	//
	// The dots of the name are the way the upstream schema nests the
	// counters of a chart, and the way the answer of the API nests them.
	Name string
	// Accumulate tells whether the counter holds the value of the last log
	// over into the next one.
	Accumulate bool
	// UniqueIncrement tells whether the counter counts the distinct values
	// that were committed to it.
	UniqueIncrement bool
	// Intersection names the counters whose distinct values are shared.
	//
	// The counter holds the number of the values that every one of the named
	// counters holds.
	Intersection []string
	// Range is the range of the column of the counter.
	Range string
}

// Definition describes a chart.
//
// The name of the chart names the tables of the counters: the counters of the
// hours live in the table "__chart__<name>" and the counters of the days live
// in the table "__chart_day__<name>".
type Definition struct {
	// Name is the name of the chart.
	Name string
	// Columns describes the counters of the chart.
	Columns []Column
	// Grouped tells whether the counters are held per group, for example per
	// account.
	Grouped bool
}

// column returns the description of the counter of the given name.
func (d *Definition) column(name string) (Column, bool) {
	for _, column := range d.Columns {
		if column.Name == name {
			return column, true
		}
	}
	return Column{}, false
}

// Commit holds the changes of the counters of a chart.
//
// The counters that hold a number are changed by an amount, and the counters
// that count the distinct values are changed by a list of values.
type Commit struct {
	// Amounts holds the counters that are changed by a number.
	Amounts map[string]int
	// Items holds the counters that count the distinct values.
	Items map[string][]string
	// Values holds the counters that are set to the number the caller
	// counted from the tables the chart follows, the way the minor tick of
	// the upstream backend sets the counters that it counts anew every tick
	// (packages/backend/src/core/chart/core.ts, tick).
	Values map[string]int
}

// Totals names the counters whose newest value the caller knows.
//
// The counters of a total accumulate the changes that the chart engine was
// told about, so a row that was written before the engine followed it, or a
// change that the engine missed, leaves the counter behind the table it
// follows. The caller passes the number the counter should end at, and the
// reading moves the counter to it.
type Totals map[string]int

// Counter writes the counters of a chart down and reads them back.
type Counter struct {
	pool *db.Pool
	def  *Definition
}

// NewCounter returns a counter that works on the given pool.
func NewCounter(pool *db.Pool, def *Definition) *Counter {
	return &Counter{pool: pool, def: def}
}

// Definition returns the definition of the chart.
func (c *Counter) Definition() *Definition { return c.def }

// Commit writes the changes of the counters down.
//
// The rules are the ones of the upstream Chart.commit and Chart.save: the
// changes land in the row of the current hour and of the current day, the
// counters that count the distinct values hold the number of the values they
// hold after the change, and the counters that share the values of other
// counters hold the number of the values that all of them hold.
func (c *Counter) Commit(ctx context.Context, commit Commit, group *string) error {
	if buffering.Load() {
		// The change is counted in the memory of the process and written
		// down with the flush, so the caller is not held by the database.
		bufferCommit(c.def, group, commit)
		return nil
	}
	return c.commitDirect(ctx, commit, group)
}

// commitDirect writes the changes down, without the memory of the process
// between the change and the database. The flush of the memory writes
// through here, for the changes it holds are on their way to the database
// already.
func (c *Counter) commitDirect(ctx context.Context, commit Commit, group *string) error {
	for _, span := range []Span{SpanHour, SpanDay} {
		if err := c.commitSpan(ctx, span, commit, group); err != nil {
			return err
		}
	}
	return nil
}

// commitSpan writes the changes of the counters down in one span.
func (c *Counter) commitSpan(ctx context.Context, span Span, commit Commit, group *string) error {
	date := int(span.Bucket(time.Now().UTC()).Unix())

	return db.Transaction(ctx, c.pool, func(tx pgx.Tx) error {
		id, fresh, err := c.claim(ctx, tx, span, date, group)
		if err != nil {
			return err
		}

		row, err := c.readRow(ctx, tx, span, id)
		if err != nil {
			return err
		}

		if fresh {
			// The upstream backend starts a new row with the values of the
			// counters that accumulate, so that they carry over from the
			// log before it.
			previous, err := c.readPrevious(ctx, tx, span, date, group)
			if err != nil {
				return err
			}
			if previous != nil {
				for _, column := range c.def.Columns {
					if column.Accumulate {
						row.values[column.Name] = previous.values[column.Name]
					}
				}
			}
		}

		row.apply(commit, c.def)

		return c.writeRow(ctx, tx, span, id, row)
	})
}

// claim makes sure that the row of the bucket exists.
//
// It returns the identifier of the row and tells whether the row is new.
func (c *Counter) claim(ctx context.Context, tx pgx.Tx, span Span, date int, group *string) (int, bool, error) {
	if date < mediumMin || date > mediumMax {
		return 0, false, fmt.Errorf("chart: make the row of the bucket: date %d is outside the integer range", date)
	}
	// Span.Table treats every value other than day as an hour.
	if span != SpanDay {
		span = SpanHour
	}
	id, fresh, err := claimStatic(ctx, sqlc.New(tx), c.def.Name, span, int32(date), groupValue(group))
	if err != nil {
		if fresh {
			return 0, false, fmt.Errorf("chart: make the row of the bucket: %w", err)
		}
		return 0, false, fmt.Errorf("chart: look up the row of the bucket: %w", err)
	}
	return int(id), fresh, nil
}

// readRow reads the counters of a row.
func (c *Counter) readRow(ctx context.Context, q querier, span Span, id int) (*row, error) {
	out := &row{
		values: map[string]int{},
		items:  map[string][]string{},
	}

	names, targets := c.counters()
	if len(names) > 0 {
		list := make([]string, 0, len(names))
		for _, name := range names {
			list = append(list, quoteIdentifier(columnName(name)))
		}
		row := q.QueryRow(ctx, `SELECT `+strings.Join(list, ", ")+
			` FROM `+span.Table(c.def.Name)+` WHERE id = $1`, id)
		if err := row.Scan(targets...); err != nil {
			return nil, fmt.Errorf("chart: read the counters of the row: %w", err)
		}
		for i, name := range names {
			out.values[name] = int(*targets[i].(*int64))
		}
	}

	itemNames, itemTargets := c.items()
	if len(itemNames) > 0 {
		list := make([]string, 0, len(itemNames))
		for _, name := range itemNames {
			list = append(list, quoteIdentifier(itemsName(name)))
		}
		row := q.QueryRow(ctx, `SELECT `+strings.Join(list, ", ")+
			` FROM `+span.Table(c.def.Name)+` WHERE id = $1`, id)
		if err := row.Scan(itemTargets...); err != nil {
			return nil, fmt.Errorf("chart: read the values of the row: %w", err)
		}
		for i, name := range itemNames {
			out.items[name] = *itemTargets[i].(*[]string)
		}
	}

	return out, nil
}

// readPrevious reads the counters of the log before the bucket.
func (c *Counter) readPrevious(ctx context.Context, q querier, span Span, date int, group *string) (*row, error) {
	names, targets := c.counters()
	if len(names) == 0 {
		return nil, nil
	}

	list := make([]string, 0, len(names))
	for _, name := range names {
		list = append(list, quoteIdentifier(columnName(name)))
	}

	query := `SELECT ` + strings.Join(list, ", ") + ` FROM ` + span.Table(c.def.Name) +
		` WHERE date < $1`
	args := []any{date}
	if c.def.Grouped {
		query += ` AND "group" = $2`
		args = append(args, groupValue(group))
	}
	query += ` ORDER BY date DESC LIMIT 1`

	values, err := scanValues(q.QueryRow(ctx, query, args...), targets)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("chart: read the log before the bucket: %w", err)
	}

	out := &row{values: map[string]int{}, items: map[string][]string{}}
	for i, name := range names {
		out.values[name] = values[i]
	}
	return out, nil
}

// writeRow writes the counters of a row.
func (c *Counter) writeRow(ctx context.Context, q querier, span Span, id int, r *row) error {
	sets := make([]string, 0, len(c.def.Columns)*2)
	args := make([]any, 0, len(c.def.Columns)*2)

	for _, column := range c.def.Columns {
		args = append(args, r.values[column.Name])
		sets = append(sets, quoteIdentifier(columnName(column.Name))+" = $"+strconv.Itoa(len(args)))
		if column.UniqueIncrement {
			items := r.items[column.Name]
			if items == nil {
				items = []string{}
			}
			args = append(args, items)
			sets = append(sets, quoteIdentifier(itemsName(column.Name))+" = $"+strconv.Itoa(len(args)))
		}
	}

	args = append(args, id)
	query := `UPDATE ` + span.Table(c.def.Name) + ` SET ` + strings.Join(sets, ", ") +
		` WHERE id = $` + strconv.Itoa(len(args))

	if _, err := q.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("chart: write the counters of the row: %w", err)
	}
	return nil
}

// Get reads the counters of a chart.
//
// The rules are the ones of the upstream Chart.getChart: the answer holds one
// number per counter and per bucket, the buckets that hold no log are filled
// in with the values of the log before them, and the counters that accumulate
// hold the value of the last log.
func (c *Counter) Get(ctx context.Context, span Span, amount int, cursor *time.Time, group *string) (map[string]any, error) {
	return c.GetWithTotals(ctx, span, amount, cursor, group, nil)
}

// GetWithTotals reads the counters of a chart, with the totals that the caller
// knows.
//
// The counters that totals names end at the number the caller gave, and the
// rest of the series keeps its shape around them. The rules are the ones of
// Get, and the upstream backend has no such reading: it keeps every change of
// every counter, and the port reads the tables that it follows to make up for
// the changes that it never heard of.
func (c *Counter) GetWithTotals(ctx context.Context, span Span, amount int, cursor *time.Time, group *string, totals Totals) (map[string]any, error) {
	if amount < 1 {
		amount = 1
	}

	now := time.Now().UTC()
	base := span.Bucket(now)
	end := now
	if cursor != nil {
		// The upstream backend ends the range at the end of the bucket that
		// follows the cursor.
		base = span.Bucket(cursor.UTC().Add(span.Duration()))
		end = base.Add(-time.Millisecond)
	}
	start := base.Add(-time.Duration(amount-1) * span.Duration())

	logs, err := c.readLogs(ctx, c.pool, span, start, end, group)
	if err != nil {
		return nil, err
	}

	if len(logs) == 0 {
		// The range holds no log at all, so the most recent log is taken, for
		// the sake of the interpolation.
		recent, err := c.readLatest(ctx, c.pool, span, group)
		if err != nil {
			return nil, err
		}
		if recent != nil {
			logs = []log{*recent}
		}
	} else if logs[len(logs)-1].date != int(start.Unix()) {
		// The oldest log of the range is not the one of the start of the
		// range, so the most recent log before the range is taken as well.
		outdated, err := c.readBefore(ctx, c.pool, span, start, group)
		if err != nil {
			return nil, err
		}
		if outdated != nil {
			logs = append(logs, *outdated)
		}
	}

	// The buckets are filled in from the newest to the oldest.
	buckets := make([]map[string]int, 0, amount)
	for i := amount - 1; i >= 0; i-- {
		current := start.Add(time.Duration(i) * span.Duration())
		buckets = append(buckets, c.bucketOf(logs, current))
	}
	for i, j := 0, len(buckets)-1; i < j; i, j = i+1, j-1 {
		buckets[i], buckets[j] = buckets[j], buckets[i]
	}

	series := map[string][]int{}
	for _, column := range c.def.Columns {
		values := make([]int, 0, len(buckets))
		for _, bucket := range buckets {
			values = append(values, bucket[column.Name])
		}
		series[column.Name] = values
	}

	alignTotals(series, totals)

	return unflatten(series), nil
}

// alignTotals moves the counters of the totals so that the newest bucket of
// each holds the number the caller gave.
//
// The whole series is moved, because a count that ended below the table it
// follows was short at every bucket, not only at the last one.
func alignTotals(series map[string][]int, totals Totals) {
	for name, actual := range totals {
		values, ok := series[name]
		if !ok || len(values) == 0 {
			continue
		}

		delta := actual - values[len(values)-1]
		if delta == 0 {
			continue
		}

		for i := range values {
			values[i] += delta
			if values[i] < 0 {
				values[i] = 0
			}
		}
	}
}

// bucketOf returns the counters of a bucket.
//
// A bucket that holds no log is filled in with the values of the log before
// it, the way the upstream backend interpolates it.
func (c *Counter) bucketOf(logs []log, current time.Time) map[string]int {
	for _, l := range logs {
		if l.date == int(current.Unix()) {
			out := map[string]int{}
			for name, value := range l.values {
				out[name] = value
			}
			return out
		}
	}

	// The logs are ordered from the newest to the oldest, so the first log
	// before the bucket is the newest one.
	var latest *log
	for i := range logs {
		if logs[i].date < int(current.Unix()) {
			latest = &logs[i]
			break
		}
	}

	out := map[string]int{}
	for _, column := range c.def.Columns {
		if column.Accumulate && latest != nil {
			out[column.Name] = latest.values[column.Name]
		} else {
			out[column.Name] = 0
		}
	}
	return out
}

// counters returns the names of the counters of the chart and the targets that
// read them.
func (c *Counter) counters() ([]string, []any) {
	names := make([]string, 0, len(c.def.Columns))
	targets := make([]any, 0, len(c.def.Columns))
	for _, column := range c.def.Columns {
		names = append(names, column.Name)
		targets = append(targets, new(int64))
	}
	return names, targets
}

// items returns the names of the counters that count the distinct values and
// the targets that read them.
func (c *Counter) items() ([]string, []any) {
	names := make([]string, 0, len(c.def.Columns))
	targets := make([]any, 0, len(c.def.Columns))
	for _, column := range c.def.Columns {
		if !column.UniqueIncrement {
			continue
		}
		names = append(names, column.Name)
		targets = append(targets, new([]string))
	}
	return names, targets
}

// readLogs reads the logs of a range, from the newest to the oldest.
func (c *Counter) readLogs(ctx context.Context, q querier, span Span, start, end time.Time, group *string) ([]log, error) {
	query, names, targets := c.logQuery(span)
	query += ` WHERE date BETWEEN $1 AND $2`
	args := []any{int(start.Unix()), int(end.Unix())}
	if c.def.Grouped {
		query += ` AND "group" = $3`
		args = append(args, groupValue(group))
	}
	query += ` ORDER BY date DESC`

	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("chart: read the logs of the range: %w", err)
	}
	defer rows.Close()

	out := []log{}
	for rows.Next() {
		l, err := scanLog(rows, targets, names)
		if err != nil {
			return nil, fmt.Errorf("chart: read a log of the range: %w", err)
		}
		out = append(out, *l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("chart: read the logs of the range: %w", err)
	}
	return out, nil
}

// readLatest reads the most recent log.
func (c *Counter) readLatest(ctx context.Context, q querier, span Span, group *string) (*log, error) {
	query, names, targets := c.logQuery(span)
	query += ` WHERE 1 = 1`
	if c.def.Grouped {
		query += ` AND "group" = $1`
	}
	query += ` ORDER BY date DESC LIMIT 1`

	args := []any{}
	if c.def.Grouped {
		args = append(args, groupValue(group))
	}

	l, err := scanLog(q.QueryRow(ctx, query, args...), targets, names)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("chart: read the most recent log: %w", err)
	}
	return l, nil
}

// readBefore reads the most recent log before a moment.
func (c *Counter) readBefore(ctx context.Context, q querier, span Span, before time.Time, group *string) (*log, error) {
	query, names, targets := c.logQuery(span)
	query += ` WHERE date < $1`
	args := []any{int(before.Unix())}
	if c.def.Grouped {
		query += ` AND "group" = $2`
		args = append(args, groupValue(group))
	}
	query += ` ORDER BY date DESC LIMIT 1`

	l, err := scanLog(q.QueryRow(ctx, query, args...), targets, names)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("chart: read the log before the range: %w", err)
	}
	return l, nil
}

// logQuery builds the query that reads the logs of a chart.
func (c *Counter) logQuery(span Span) (string, []string, []any) {
	names, counters := c.counters()

	list := []string{"date"}
	targets := []any{new(int64)}
	for i, name := range names {
		list = append(list, quoteIdentifier(columnName(name)))
		targets = append(targets, counters[i])
	}

	return `SELECT ` + strings.Join(list, ", ") + ` FROM ` + span.Table(c.def.Name), names, targets
}

// row is one row of the table of the counters.
type row struct {
	// values holds the number of every counter.
	values map[string]int
	// items holds the distinct values of every counter that counts them.
	items map[string][]string
}

// apply writes the changes of a commit into the row.
func (r *row) apply(commit Commit, def *Definition) {
	for name, value := range commit.Values {
		column, ok := def.column(name)
		if !ok {
			continue
		}
		r.values[name] = clamp(value, column.Range)
	}

	for name, amount := range commit.Amounts {
		column, ok := def.column(name)
		if !ok {
			continue
		}
		r.values[name] = clamp(r.values[name]+amount, column.Range)
	}

	for name, items := range commit.Items {
		column, ok := def.column(name)
		if !ok || !column.UniqueIncrement {
			continue
		}
		merged := make([]string, 0, len(r.items[name])+len(items))
		seen := map[string]bool{}
		for _, item := range append(append([]string{}, r.items[name]...), items...) {
			if seen[item] {
				continue
			}
			seen[item] = true
			merged = append(merged, item)
		}
		r.items[name] = merged
		r.values[name] = clamp(len(merged), column.Range)
	}

	for _, column := range def.Columns {
		if len(column.Intersection) == 0 {
			continue
		}
		r.values[column.Name] = clamp(len(intersection(r, def, column.Intersection)), column.Range)
	}
}

// intersection returns the values that every one of the named counters holds.
func intersection(r *row, def *Definition, names []string) map[string]bool {
	var current map[string]bool
	for _, name := range names {
		column, ok := def.column(name)
		if !ok || !column.UniqueIncrement {
			continue
		}
		values := map[string]bool{}
		for _, item := range r.items[name] {
			values[item] = true
		}
		if current == nil {
			current = values
			continue
		}
		shared := map[string]bool{}
		for item := range values {
			if current[item] {
				shared[item] = true
			}
		}
		current = shared
	}
	return current
}

// log is one log of a chart.
type log struct {
	// date is the moment of the bucket of the log, in seconds.
	date int
	// values holds the number of every counter.
	values map[string]int
}

// scanLog reads one log of a chart.
func scanLog(row pgx.Row, targets []any, names []string) (*log, error) {
	if err := row.Scan(targets...); err != nil {
		return nil, err
	}
	out := &log{
		date:   int(*targets[0].(*int64)),
		values: map[string]int{},
	}
	for i, name := range names {
		out.values[name] = int(*targets[i+1].(*int64))
	}
	return out, nil
}

// scanValues reads a row of numbers.
func scanValues(row pgx.Row, targets []any) ([]int, error) {
	if err := row.Scan(targets...); err != nil {
		return nil, err
	}
	out := make([]int, 0, len(targets))
	for _, target := range targets {
		out = append(out, int(*target.(*int64)))
	}
	return out, nil
}

// columnName returns the name of the column of a counter.
func columnName(name string) string {
	return "___" + strings.ReplaceAll(name, ".", "_")
}

// itemsName returns the name of the column that holds the distinct values of
// a counter.
func itemsName(name string) string {
	return "unique_temp___" + strings.ReplaceAll(name, ".", "_")
}

// quoteIdentifier quotes the name of a column.
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// groupValue returns the group of a chart.
//
// The counters that are held per group always have a group, so that the
// column of the group is never null.
func groupValue(group *string) string {
	if group == nil {
		return ""
	}
	return *group
}

// clamp keeps a number inside the range of the column of a counter.
func clamp(value int, rangeName string) int {
	switch rangeName {
	case RangeSmall:
		if value < smallMin {
			return smallMin
		}
		if value > smallMax {
			return smallMax
		}
	case RangeMedium:
		if value < mediumMin {
			return mediumMin
		}
		if value > mediumMax {
			return mediumMax
		}
	}
	return value
}

// unflatten nests the counters of a chart the way the upstream schema nests
// them.
func unflatten(series map[string][]int) map[string]any {
	out := map[string]any{}
	for name, values := range series {
		parts := strings.Split(name, ".")
		current := out
		for i, part := range parts {
			if i == len(parts)-1 {
				current[part] = values
				break
			}
			next, ok := current[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				current[part] = next
			}
			current = next
		}
	}
	return out
}

// querier is the part of the database that a counter needs.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}
