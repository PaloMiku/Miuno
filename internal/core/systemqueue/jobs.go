/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package systemqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Result is what a job of the system did.
//
// A job of the system runs on a timer rather than in answer to a request, so
// the only reader of the result is the log of the instance. A job that touched
// no row is a job that has nothing to report, and a note says why it touched
// none: a job of the instance that stopped working is otherwise indistinguish-
// able from a job that had nothing to do.
type Result struct {
	// Rows is the number of the rows that the job wrote, deleted or emptied.
	Rows int64
	// Notified is the number of the accounts that the job told about
	// something through a mail or an announcement.
	Notified int
	// Note is what the job has to say about a run that touched no row.
	Note string
}

// Run carries out the job of the given name.
//
// The names are the ones that the scheduler puts into the queue, and they are
// the names of the upstream jobs of the system. A name that the port does not
// know is an error rather than a silent success: a job that the queue holds and
// nothing carries out is a job that the log has to show.
func Run(ctx context.Context, pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, name string) (Result, error) {
	switch name {
	case "checkExpiredMutings":
		return CleanExpiredMutings(ctx, pool)
	case "cleanCharts":
		return CleanCharts(ctx, pool)
	case "clean":
		return CleanInstance(ctx, pool)
	case "cleanRemoteNotes":
		return CleanRemoteNotes(ctx, pool)
	case "aggregateRetention":
		return AggregateRetention(ctx, pool)
	case "tickCharts":
		return TickCharts(ctx, pool)
	case "resyncCharts":
		return ResyncCharts(ctx, pool)
	case "bakeBufferedReactions":
		return BakeBufferedReactions(ctx, pool, queries)
	case "checkModeratorsActivity":
		return CheckModeratorsActivity(ctx, pool, queries, cfg)
	case "refreshRemoteUsers":
		return RefreshRemoteUsers(ctx, pool, cfg)
	}

	return Result{}, fmt.Errorf("systemqueue: %q is not a job of the system of the port", name)
}

// CleanExpiredMutings takes the mutings away whose time is over.
//
// The mutings of an account are read with the time of the muting in mind, so an
// expired muting is already ignored by the timelines. The row is what keeps the
// table growing, and the upstream backend takes it away every five minutes.
//
// Source: packages/backend/src/queue/processors/CheckExpiredMutingsProcessorService.ts
func CleanExpiredMutings(ctx context.Context, pool *db.Pool) (Result, error) {
	queries := sqlc.New(pool)
	muted, err := queries.SystemMutingExpiredDelete(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: delete the expired mutings: %w", err)
	}

	channels, err := queries.SystemChannelMutingExpiredDelete(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: delete the expired channel mutings: %w", err)
	}

	rows := muted + channels
	result := Result{Rows: rows}
	if rows == 0 {
		result.Note = "no muting was over"
	}
	return result, nil
}

// CleanCharts empties the values of the charts that are past their use.
//
// Source: packages/backend/src/queue/processors/CleanChartsProcessorService.ts
func CleanCharts(ctx context.Context, pool *db.Pool) (Result, error) {
	rows, err := chart.Clean(ctx, pool)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: clean the charts: %w", err)
	}

	result := Result{Rows: rows}
	if rows == 0 {
		result.Note = "no row of a chart was past its use"
	}
	return result, nil
}

// TickCharts carries out the tick of the minute of every chart.
//
// The upstream backend runs the minor tick of its charts here, and the minor
// tick of every chart it has answers with nothing, but the one of the chart
// of the federation, which counts the five counters of the relations of the
// federation anew from the tables they follow:
//
//	NotesChart.tickMinor     -> {}
//	UsersChart.tickMinor     -> {}
//	DriveChart.tickMinor     -> {}
//	InstanceChart.tickMinor  -> {}
//	FederationChart.tickMinor-> sub, pub, pubsub, subActive, pubActive
//
// The counters that are raised by the writes of the instance are left to the
// writes of the instance, which is what the minor tick of the upstream
// backend is left over from for every chart but the one of the federation.
//
// Source: packages/backend/src/queue/processors/TickChartsProcessorService.ts
func TickCharts(ctx context.Context, pool *db.Pool) (Result, error) {
	if err := chart.TickFederation(ctx, pool); err != nil {
		return Result{}, fmt.Errorf("systemqueue: count the traffic of the federation anew: %w", err)
	}
	return Result{}, nil
}

// ResyncCharts recounts the totals of the charts of the instance.
//
// Source: packages/backend/src/queue/processors/ResyncChartsProcessorService.ts
func ResyncCharts(ctx context.Context, pool *db.Pool) (Result, error) {
	rows, err := chart.Resync(ctx, pool)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: resync the charts: %w", err)
	}
	return Result{Rows: rows}, nil
}

// CleanInstance takes the rows of the instance away that are past their use.
//
// Source: packages/backend/src/queue/processors/CleanProcessorService.ts
func CleanInstance(ctx context.Context, pool *db.Pool) (Result, error) {
	var rows int64

	queries := sqlc.New(pool)
	ips, err := queries.SystemOldAddressesDelete(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: delete the old addresses: %w", err)
	}
	rows += ips

	assignments, err := queries.SystemExpiredAssignmentsDelete(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: delete the expired role assignments: %w", err)
	}
	rows += assignments

	result := Result{Rows: rows}
	if rows == 0 {
		result.Note = "no row of the instance was past its use"
	}
	return result, nil
}

// CleanRemoteNotes takes the notes of the other instances away that are past
// their use.
//
// The cleaning is off unless the operator of the instance turns it on, and the
// instance keeps the notes of the other instances for the number of days of its
// setting. A note that holds a file or a reaction of the instance goes with the
// rows that refer to it, which is what the foreign keys of the schema do.
//
// The upstream backend walks the notes from the oldest one and holds a cursor in
// the Redis between the runs, because the notes of the other instances of a
// large instance do not go away in one run. The port walks them in the order of
// their identifiers and stops at the end of the budget of the run, and the next
// run starts from the oldest one again: the notes that the run before it did not
// reach are the ones it reads first, which is the order of the work of the
// upstream backend without the cursor to get out of step.
//
// Source: packages/backend/src/queue/processors/CleanRemoteNotesProcessorService.ts
func CleanRemoteNotes(ctx context.Context, pool *db.Pool) (Result, error) {
	settings, err := remoteNotesCleaningOf(ctx, pool)
	if err != nil {
		return Result{}, err
	}
	if !settings.Enabled {
		return Result{Note: "the cleaning of the notes of the other instances is off"}, nil
	}

	oldest := mid.AID(time.Now().Add(-time.Duration(settings.ExpiryDays) * 24 * time.Hour))
	deadline := time.Now().Add(time.Duration(settings.MaxMinutes) * time.Minute)

	var rows int64
	for {
		ids, err := remoteNotesBefore(ctx, sqlc.New(pool), oldest, cleanRemoteNotesBatch)
		if err != nil {
			return Result{Rows: rows}, err
		}
		if len(ids) == 0 {
			break
		}

		tag, err := sqlc.New(pool).SystemRemoteNotesDelete(ctx, ids)
		if err != nil {
			return Result{Rows: rows}, fmt.Errorf("systemqueue: delete the old remote notes: %w", err)
		}
		rows += tag

		if time.Now().After(deadline) {
			return Result{
				Rows: rows,
				Note: "the run spent its time, the rest goes with the next one",
			}, nil
		}
	}

	result := Result{Rows: rows}
	if rows == 0 {
		result.Note = "no note of another instance was past its use"
	}
	return result, nil
}

// cleanRemoteNotesBatch is the number of the notes that a run of the cleaning
// deletes at a time.
//
// The batch bounds the statement rather than the run, so that a note that holds
// many rows of other tables does not hold a lock over a large part of them.
const cleanRemoteNotesBatch = 100

// remoteNotesCleaning is the setting of the cleaning of the notes of the other
// instances.
type remoteNotesCleaning struct {
	// Enabled tells whether the cleaning runs.
	Enabled bool
	// ExpiryDays is the number of the days that a note of another instance
	// is kept for.
	ExpiryDays int
	// MaxMinutes is the budget of a run.
	MaxMinutes int
}

// remoteNotesCleaningOf reads the setting of the cleaning.
//
// The three columns are read here rather than through the settings of the
// instance, because the service of the settings carries the columns that the
// API of the meta answers with, and these three are not among them.
func remoteNotesCleaningOf(ctx context.Context, pool *db.Pool) (remoteNotesCleaning, error) {
	row, err := sqlc.New(pool).SystemRemoteNotesCleaning(ctx)
	if err != nil {
		return remoteNotesCleaning{}, fmt.Errorf("systemqueue: read the setting of the cleaning: %w", err)
	}
	return remoteNotesCleaning{
		Enabled:    row.EnableRemoteNotesCleaning,
		ExpiryDays: int(row.RemoteNotesCleaningExpiryDaysForEachNotes),
		MaxMinutes: int(row.RemoteNotesCleaningMaxProcessingDurationInMinutes),
	}, nil
}

// remoteNotesBefore returns the identifiers of a batch of the notes of the
// other instances that are older than the moment.
func remoteNotesBefore(ctx context.Context, queries *sqlc.Queries, before string, limit int) ([]string, error) {
	return queries.SystemRemoteNotesBefore(ctx, sqlc.SystemRemoteNotesBeforeParams{
		Before: before,
		Limit:  int32(limit),
	})
}

// AggregateRetention writes the day of the retention of the accounts down and
// recounts the days before it.
//
// The retention of a day is the number of the accounts that registered on that
// day and were active on the day of the run, and the row of the day holds the
// identifiers of the accounts so that a later run can count them again.
//
// Source: packages/backend/src/queue/processors/AggregateRetentionProcessorService.ts
func AggregateRetention(ctx context.Context, pool *db.Pool) (Result, error) {
	now := time.Now()
	dateKey := fmt.Sprintf("%d-%d-%d", now.Year(), int(now.Month()), now.Day())

	registered, err := usersRegisteredWithin(ctx, pool, 24*time.Hour)
	if err != nil {
		return Result{}, err
	}

	// The upstream backend lets the duplicate key of the row of the day fail
	// and says that another worker was there first. The port asks the table
	// first, because a run that finds the row of the day already written is a
	// run that has already counted the accounts of the day.
	written, err := insertRetention(ctx, pool, dateKey, registered)
	if err != nil {
		return Result{}, err
	}
	if !written {
		return Result{Note: "the day was aggregated by a run before this one"}, nil
	}

	active, err := activeUsersWithin(ctx, pool, 24*time.Hour)
	if err != nil {
		return Result{}, err
	}

	rows, err := recountRetention(ctx, pool, dateKey, active)
	if err != nil {
		return Result{}, err
	}
	return Result{Rows: rows + 1}, nil
}

// usersRegisteredWithin returns the identifiers of the accounts of the instance
// that registered within the duration.
func usersRegisteredWithin(ctx context.Context, pool *db.Pool, within time.Duration) ([]string, error) {
	return sqlc.New(pool).SystemLocalUsersRegisteredAfter(ctx, mid.AID(time.Now().Add(-within)))
}

// activeUsersWithin returns the identifiers of the accounts of the instance
// that were active within the duration.
func activeUsersWithin(ctx context.Context, pool *db.Pool, within time.Duration) (map[string]bool, error) {
	ids, err := sqlc.New(pool).SystemLocalUsersActiveAfter(ctx, sqlc.At(time.Now().Add(-within)))
	if err != nil {
		return nil, err
	}

	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// insertRetention writes the row of the day, and it tells whether it wrote one.
func insertRetention(ctx context.Context, pool *db.Pool, dateKey string, ids []string) (bool, error) {
	tag, err := sqlc.New(pool).SystemRetentionCreate(ctx, sqlc.SystemRetentionCreateParams{
		ID:         mid.AID(time.Now()),
		DateKey:    dateKey,
		UserIDs:    ids,
		UsersCount: int32(len(ids)),
	})
	if err != nil {
		return false, fmt.Errorf("systemqueue: write the retention of the day: %w", err)
	}
	return tag > 0, nil
}

// recountRetention writes the retention of the day into the rows of the days
// before it.
//
// The retention of a day is the number of the accounts that registered on that
// day and were active today, and it is lower than the number of the accounts of
// the day: the accounts that never came back are the ones that the number of
// the day does not reach.
func recountRetention(ctx context.Context, pool *db.Pool, dateKey string, active map[string]bool) (int64, error) {
	rows, err := sqlc.New(pool).SystemRetentionOfMonth(ctx)
	if err != nil {
		return 0, fmt.Errorf("systemqueue: read the retention of the month: %w", err)
	}

	type record struct {
		id   string
		data map[string]int
		ids  []string
	}

	var records []record
	for _, row := range rows {
		data := map[string]int{}
		if len(row.Data) > 0 {
			if err := json.Unmarshal(row.Data, &data); err != nil {
				return 0, fmt.Errorf("systemqueue: read the retention of a day: %w", err)
			}
		}
		records = append(records, record{id: row.ID, data: data, ids: row.UserIDs})
	}

	var written int64
	for _, record := range records {
		retention := 0
		for _, id := range record.ids {
			if active[id] {
				retention++
			}
		}

		if record.data[dateKey] == retention {
			// The day was counted already, and a row that is written with
			// the number it holds is a row of the table that is rewritten
			// every day without a change.
			continue
		}

		record.data[dateKey] = retention

		body, err := json.Marshal(record.data)
		if err != nil {
			return written, fmt.Errorf("systemqueue: write the retention of a day: %w", err)
		}

		if err := sqlc.New(pool).SystemRetentionWrite(ctx, sqlc.SystemRetentionWriteParams{
			ID:   record.id,
			Data: body,
		}); err != nil {
			return written, fmt.Errorf("systemqueue: write the retention of a day: %w", err)
		}
		written++
	}

	return written, nil
}
