/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package cli

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/portmigrate"
)

// migrateReportWidth is the width of the name of a table in the report.
//
// The longest name of the schema of the upstream backend is
// `abuse_report_notification_recipient` (36), and the report keeps a column of
// its own for the rest, so the name is printed whole rather than cut.
const migrateReportWidth = 40

//go:embed sql/migrate-read-only.sql
var migrateReadOnlySQL string

// runMigrateFrom moves the database of another instance into this one.
//
// The command is the one the port adds: the upstream backend has no migration
// of the data of another program, because it is the program the others fork.
// The programs the command reads are the ones the documentation names, and the
// profile is what tells them apart — the schema of a fork is the schema of
// Misskey with tables and columns on top, so the copy reads the columns that
// both hold and names what it leaves behind.
//
// The command reads the source read only, inside one repeatable-read
// transaction that spans the plan, the copy and the verification: three
// statements at three different moments must not see three different states
// of a running instance. It writes into a database that is already migrated
// and empty, which the command checks before it writes the first row.
func runMigrateFrom(ctx context.Context, out io.Writer, env *Environment) error {
	flags := flag.NewFlagSet("migrate-from", flag.ContinueOnError)
	flags.SetOutput(out)

	from := flags.String("from", "", "the database of the other instance (a PostgreSQL URL)")
	to := flags.String("to", "", "the database to write (the database of this instance when empty)")
	profile := flags.String("profile", "misskey", "the program the data comes from: "+strings.Join(portmigrate.ProfileNames(), ", "))
	sourceSchema := flags.String("source-schema", "public", "the schema of the source to read")
	dryRun := flags.Bool("dry-run", false, "write the plan and stop")
	limit := flags.Int("limit", 0, "copy at most n rows of each table")
	tables := flags.String("tables", "", "copy these tables only, comma separated")
	skip := flags.String("skip", "", "leave these tables alone, comma separated")
	rejectsPath := flags.String("rejects", "migrate-rejects.jsonl", "write the rows that this instance refuses here")
	noVerify := flags.Bool("no-verify", false, "do not check the copy")
	allowTypeDrift := flags.Bool("allow-type-drift", false, "copy a table even when a column holds a type this instance cannot take")
	allowSkipped := flags.Bool("allow-skipped-tables", false, "do not fail when a table was left alone")
	forceNonempty := flags.Bool("force-nonempty", false, "write into a database whose tables already hold rows")
	noCensus := flags.Bool("no-census", false, "do not read the values the enum-like columns of the source hold")
	recompute := flags.Bool("recompute-reactions", false, "rebuild the counts of the reactions from note_reaction for every profile")
	moveScheduled := flags.Bool("move-scheduled", false, "write the notes that wait for a time into note_draft (the queue is still the operator's)")
	deepVerify := flags.Bool("deep-verify", false, "sign with the carried keys and verify the signature")
	verifyURL := flags.String("verify-url", "", "a running instance to ask for /api/meta during a deep verification")

	if err := flags.Parse(env.Args); err != nil {
		return err
	}
	if *from == "" {
		return errors.New("migrate-from: name the database of the other instance with -from")
	}

	// The copy writes into the database of this instance, unless the operator
	// names another one: a copy that is rehearsed into a spare database is
	// the way to learn what it does before it touches the instance.
	targetDSN := *to
	if targetDSN == "" {
		if env.Config == nil {
			return errors.New("migrate-from: the instance holds no configuration, so the command knows no database to write; name one with -to")
		}
		targetDSN = env.Config.PostgresDSN()
	}

	opts := portmigrate.Options{
		SourceDSN:          *from,
		SourceSchema:       *sourceSchema,
		Profile:            *profile,
		Tables:             splitList(*tables),
		Skip:               splitList(*skip),
		Batch:              200,
		Limit:              *limit,
		AllowTypeDrift:     *allowTypeDrift,
		AllowSkippedTables: *allowSkipped,
		ForceNonempty:      *forceNonempty,
		NoCensus:           *noCensus,
		RecomputeReactions: *recompute,
		MoveScheduled:      *moveScheduled,
		DeepVerify:         *deepVerify,
		VerifyURL:          *verifyURL,
	}
	if env.Config != nil {
		// The deep verification asks the address the operator named through
		// the guard of the private networks, so the networks the instance
		// allows have to be the ones the configuration of the instance
		// allows.
		opts.AllowedPrivateNetworks = env.Config.AllowedPrivateNetworks
	}

	source, err := openSource(ctx, opts.SourceDSN)
	if err != nil {
		return err
	}
	defer source.Close(ctx)

	tx, err := source.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return fmt.Errorf("migrate-from: open a read-only snapshot of the source: %w", err)
	}
	// The snapshot is read only and is never committed, so the rollback
	// at the end of the run is the way it is closed. Its answer is not
	// read: a rollback that fails on a snapshot that is closed anyway
	// says nothing about the plan that was written out of it.
	defer func() { _ = tx.Rollback(ctx) }()

	target, err := pgx.Connect(ctx, targetDSN)
	if err != nil {
		return fmt.Errorf("migrate-from: reach the database of this instance: %w", err)
	}
	defer target.Close(ctx)

	plan, err := portmigrate.BuildPlan(ctx, tx, target, opts)
	if err != nil {
		return err
	}

	writePlan(out, plan)

	// A plan rehearsed against a database that already holds rows is still
	// worth reading, so only the emptiness check is relaxed for -dry-run.
	checkOpts := opts
	if *dryRun {
		checkOpts.ForceNonempty = true
	}
	if err := portmigrate.CheckTarget(ctx, target, plan, checkOpts); err != nil {
		return err
	}

	if *dryRun {
		return nil
	}

	file, err := os.Create(*rejectsPath)
	if err != nil {
		return fmt.Errorf("migrate-from: write the rows that this instance refuses: %w", err)
	}
	defer file.Close()

	fmt.Fprintf(out, "\ncopying %d tables\n", len(plan.Order))

	report, err := portmigrate.Run(ctx, tx, target, plan, opts,
		portmigrate.NewRejectWriter(file), func(result portmigrate.TableResult) {
			fmt.Fprintf(out, "  %-*s %8d copied %8d refused\n",
				migrateReportWidth, result.Table, result.Copied, result.Rejected)
		})
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "\n%d rows copied, %d refused (they are in %s)\n",
		report.Copied, report.Rejected, *rejectsPath)

	if report.Deferred > 0 {
		fmt.Fprintf(out, "the columns that point back at their own table filled on %d rows\n", report.Deferred)
	}

	if report.Reactions > 0 {
		fmt.Fprintf(out, "the reactions of %d notes rebuilt from the rows of note_reaction\n", report.Reactions)
	}

	if report.Pairs > 0 {
		fmt.Fprintf(out, "the cache of the pairs of %d notes filled from the rows of note_reaction\n", report.Pairs)
	}

	if report.ClearedDigests > 0 {
		fmt.Fprintf(out, "the digest of %d drive files that repeated the digest of an earlier file of their account was emptied\n", report.ClearedDigests)
	}

	if len(report.Scheduled) > 0 {
		fmt.Fprintf(out, "%d notes that waited for a time were written into note_draft: %s\n",
			len(report.Scheduled), strings.Join(report.Scheduled, ", "))
		fmt.Fprintln(out, "their queue entries postScheduledNote still have to be made, and the original notes are still in note")
	}

	if *noVerify {
		return nil
	}

	checks, err := portmigrate.Verify(ctx, tx, target, plan, opts, report)
	if err != nil {
		return err
	}

	writeChecks(out, checks)

	failed := 0
	for _, check := range checks {
		if !check.OK {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("migrate-from: %d of %d checks failed, so the instance is not the instance of the source yet", failed, len(checks))
	}

	return nil
}

// openSource opens the database of the other instance read only.
func openSource(ctx context.Context, dsn string) (*pgx.Conn, error) {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("migrate-from: reach the database of the other instance: %w", err)
	}

	// The other instance keeps running while the copy reads it, so the copy
	// may not write: a statement that changes the source would be a change
	// of an instance that the operator did not ask the command to touch.
	if _, err := conn.Exec(ctx, migrateReadOnlySQL); err != nil {
		_ = conn.Close(ctx)
		return nil, fmt.Errorf("migrate-from: make the source read only: %w", err)
	}

	return conn, nil
}

// splitList reads a list of names out of a flag.
func splitList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// writePlan writes what the copy would do.
func writePlan(out io.Writer, plan *portmigrate.Plan) {
	fmt.Fprintf(out, "profile %s, reading %s, writing %s\n",
		plan.Profile, plan.SourceSchema, plan.TargetSchema)
	if plan.Source != nil && plan.Source.HasMigrations {
		fmt.Fprintf(out, "source migrations: %d applied, last %d (%s)\n",
			plan.Source.Applied, plan.Source.LastTimestamp, plan.Source.LastName)
	}
	fmt.Fprintln(out)

	fmt.Fprintf(out, "%-*s %10s %10s  %s\n", migrateReportWidth, "table", "source", "here", "action")
	for _, table := range plan.Tables {
		action := "copy"
		if !table.Copy {
			action = "leave alone: " + table.Reason
		} else if len(table.SourceOnly) > 0 {
			action = fmt.Sprintf("copy, leaving %d columns behind", len(table.SourceOnly))
		}
		fmt.Fprintf(out, "%-*s %10d %10d  %s\n",
			migrateReportWidth, table.Table, table.SourceRows, table.TargetRows, action)
	}

	if len(plan.SourceOnlyTables) > 0 {
		fmt.Fprintf(out, "\ntables of the source that this instance does not hold:\n")
		for _, table := range plan.SourceOnlyTables {
			fmt.Fprintf(out, "  %s\n", table)
		}
	}

	if len(plan.TargetOnlyTables) > 0 {
		fmt.Fprintf(out, "\ntables of this instance that the source does not hold (they stay empty):\n")
		for _, table := range plan.TargetOnlyTables {
			fmt.Fprintf(out, "  %s\n", table)
		}
	}

	if len(plan.Incompatible) > 0 {
		fmt.Fprintf(out, "\ncolumns whose type this instance cannot take:\n")
		for _, column := range plan.Incompatible {
			fmt.Fprintf(out, "  %s\n", column)
		}
	}

	if len(plan.Warnings) > 0 {
		fmt.Fprintf(out, "\nnotes:\n")
		for _, warning := range plan.Warnings {
			fmt.Fprintf(out, "  %s\n", warning)
		}
	}
}

// writeChecks writes what the verification found.
func writeChecks(out io.Writer, checks []portmigrate.Check) {
	fmt.Fprintf(out, "\nchecks\n")
	for _, check := range checks {
		mark := "ok  "
		if !check.OK {
			mark = "FAIL"
		}
		fmt.Fprintf(out, "  %s %-60s %s\n", mark, check.Name, check.Detail)
	}
}
