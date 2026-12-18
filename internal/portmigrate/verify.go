/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/passwd"
)

// Check is one thing the verification looked at.
type Check struct {
	// Name is what was checked.
	Name string
	// OK tells whether the check passed.
	OK bool
	// Detail is what the check found, in words the operator reads.
	Detail string
}

// relation is a column that points at the rows of another table.
type relation struct {
	Table  string
	Column string
	Parent string
}

// relations are the columns the verification follows.
//
// They are the ones that a copy breaks first: a note whose author was left
// behind, a history whose note was left behind, a relation whose account was
// left behind. The list is not the whole schema — the copy writes every
// column that both sides hold — it is the list of the columns whose rows the
// instance cannot be run without.
var relations = []relation{
	{"note", "userId", "user"},
	{"note", "replyId", "note"},
	{"note", "renoteId", "note"},
	{"note_edit", "noteId", "note"},
	{"note_reaction", "noteId", "note"},
	{"note_reaction", "userId", "user"},
	{"following", "followerId", "user"},
	{"following", "followeeId", "user"},
	{"drive_file", "userId", "user"},
	{"user_keypair", "userId", "user"},
	{"poll", "noteId", "note"},
	{"poll_vote", "noteId", "note"},
}

// Verify reads both databases and tells what the copy carried.
//
// The check counts the rows of the tables the plan copied, follows the
// columns that point at other rows, and reads the keys that the federation
// signs with — a copy that loses the keys loses every follower who hears of
// this instance, and the signature of a delivery is the one thing that cannot
// be rebuilt.
func Verify(ctx context.Context, source querier, target *pgx.Conn, plan *Plan, opts Options, report *Report) ([]Check, error) {
	checks := make([]Check, 0, len(plan.Order)+len(relations)+8)

	// The drafts that -move-scheduled wrote are rows the source never held.
	// They are the act of the tool under a flag the operator gave, so the
	// comparison leaves them out and a check names them instead of failing a
	// run that did what it was told.
	moved, err := movedDrafts(ctx, source, plan, report)
	if err != nil {
		return checks, err
	}

	counts, err := verifyCounts(ctx, source, target, plan, moved)
	if err != nil {
		return checks, err
	}
	checks = append(checks, counts...)

	// Counting rows cannot tell a copy that wrote nothing into a database
	// that already held the same number of rows from a copy that wrote all of
	// them. The digest of the primary keys can: it is the set of rows, not
	// its size.
	content, err := verifyContent(ctx, source, target, plan, moved)
	if err != nil {
		return checks, err
	}
	checks = append(checks, content...)

	orphans, err := verifyRelations(ctx, target, plan)
	if err != nil {
		return checks, err
	}
	checks = append(checks, orphans...)

	keys, err := verifyKeys(ctx, source, target, plan)
	if err != nil {
		return checks, err
	}
	checks = append(checks, keys...)

	passwords, err := verifyPasswords(ctx, source, plan)
	if err != nil {
		return checks, err
	}
	checks = append(checks, passwords...)

	checks = append(checks, verifyRefusals(plan, opts, report)...)
	checks = append(checks, verifyScheduled(report)...)
	checks = append(checks, verifyEnumFindings(plan)...)

	meta, err := verifyMeta(ctx, target, plan)
	if err != nil {
		return checks, err
	}
	checks = append(checks, meta...)

	// A source that keeps the reactions of a note in the table only hands the
	// copy a note whose cache is empty, and the cache is what the client reads
	// the reactions of a note from. The check reads the cache back from the
	// rows, so that a rebuild that stopped halfway is a failed check rather
	// than a timeline that shows no reaction. A source of the lineage of
	// Iceshrimp-JS keeps counts of its own, so those are only compared when
	// the operator asked for them to be recomputed.
	profile, err := ValidateProfile(plan.Profile)
	if err != nil {
		return checks, err
	}
	if !profile.RebuildPairCache || opts.RecomputeReactions {
		cache, err := verifyReactions(ctx, target, plan)
		if err != nil {
			return checks, err
		}
		checks = append(checks, cache...)
	}

	// A source that drops the cache of the pairs hands the copy a column that
	// holds nothing, so the pairs of every note have to be read out of
	// note_reaction by the reader of the timeline. The check reads the two
	// back together, so that a pass that stopped halfway is a failed check
	// rather than a timeline that asks the database once per note.
	if profile.RebuildPairCache {
		pairs, err := verifyPairCache(ctx, target, plan)
		if err != nil {
			return checks, err
		}
		checks = append(checks, pairs...)
	}

	if opts.DeepVerify {
		deep, err := verifySigning(ctx, target, plan, opts)
		if err != nil {
			return checks, err
		}
		checks = append(checks, deep...)
	}

	return checks, nil
}

// verifyRefusals makes the rows the copy refused and the tables it left
// alone part of the answer. They used to be printed only: a run could return
// success with a file full of rejected rows and a table that was never
// copied, because neither produced a check.
func verifyRefusals(plan *Plan, opts Options, report *Report) []Check {
	refused := int64(0)
	if report != nil {
		refused = report.Rejected
	}

	skipped := make([]string, 0)
	for _, table := range plan.Tables {
		if !table.Copy {
			skipped = append(skipped, table.Table)
		}
	}

	return []Check{
		{
			Name:   "the rows this instance refused",
			OK:     refused == 0,
			Detail: fmt.Sprintf("%d rows did not arrive", refused),
		},
		{
			Name:   "the tables the copy left alone",
			OK:     len(skipped) == 0 || opts.AllowSkippedTables,
			Detail: fmt.Sprintf("%d tables left alone%s", len(skipped), strings.Join(skipped, ", ")),
		},
	}
}

// movedDrafts answers with the identifiers that -move-scheduled wrote into
// note_draft and the source does not hold.
//
// A source of the lineage of Firefish keeps the time of a note in the note,
// while this port keeps a note that is not published yet as a draft. The copy
// of the source already carries a draft of that identifier when the source had
// one, so only the identifiers the source lacks are the act of the tool.
func movedDrafts(ctx context.Context, source querier, plan *Plan, report *Report) ([]string, error) {
	if report == nil || len(report.Scheduled) == 0 {
		return nil, nil
	}
	if _, ok := plan.Table("note_draft"); !ok {
		return nil, nil
	}

	rows, err := source.Query(ctx,
		`SELECT id FROM `+quote(plan.SourceSchema)+`.note_draft WHERE id = ANY($1)`, report.Scheduled)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the drafts of the source that the copy moved: %w", err)
	}
	defer rows.Close()

	inSource := make(map[string]bool, len(report.Scheduled))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		inSource[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	moved := make([]string, 0, len(report.Scheduled))
	for _, id := range report.Scheduled {
		if !inSource[id] {
			moved = append(moved, id)
		}
	}
	return moved, nil
}

// verifyScheduled names the drafts that -move-scheduled wrote.
//
// The check always holds: the drafts are what the operator asked for. It is
// there so that the rows the comparison leaves out appear in the answer, and so
// that the work left in the queue postScheduledNote is not forgotten.
func verifyScheduled(report *Report) []Check {
	if report == nil || len(report.Scheduled) == 0 {
		return nil
	}
	return []Check{{
		Name:   "the drafts of the notes that waited for a time",
		OK:     true,
		Detail: fmt.Sprintf("%d drafts were written by -move-scheduled, and the queue postScheduledNote still has to be filled", len(report.Scheduled)),
	}}
}

func verifyEnumFindings(plan *Plan) []Check {
	return []Check{{
		Name:   "the values of the enums of the source",
		OK:     len(plan.EnumFindings) == 0,
		Detail: fmt.Sprintf("%d values this instance does not know", len(plan.EnumFindings)),
	}}
}

// verifyContent compares the set of primary keys of every copied table.
//
// The two databases cannot be joined in one statement, so each side answers
// with the md5 of its own ordered keys. A row that is in one and not the
// other changes the digest even when the counts happen to agree.
func verifyContent(ctx context.Context, source querier, target *pgx.Conn, plan *Plan, moved []string) ([]Check, error) {
	checks := make([]Check, 0, len(plan.Order))
	for _, name := range plan.Order {
		table, ok := plan.Table(name)
		if !ok || !table.Copy || len(table.Key) == 0 {
			continue
		}

		// The drafts the tool wrote are on this side only.
		except := moved
		if table.Table != "note_draft" {
			except = nil
		}

		from, err := keyDigest(ctx, source, plan.SourceSchema, table, except)
		if err != nil {
			return checks, err
		}
		to, err := keyDigest(ctx, target, plan.TargetSchema, table, except)
		if err != nil {
			return checks, err
		}
		checks = append(checks, Check{
			Name:   "the rows of " + table.Table + ", key by key",
			OK:     from == to,
			Detail: fmt.Sprintf("the digest of the source is %s, of this instance %s", from, to),
		})
	}
	return checks, nil
}

// keyDigest answers with the digest of the keys of one table, without the
// identifiers the comparison leaves out.
func keyDigest(ctx context.Context, conn querier, schema string, table TablePlan, except []string) (string, error) {
	parts := make([]string, 0, len(table.Key))
	for _, key := range table.Key {
		parts = append(parts, quote(key)+`::text`)
	}
	where := ""
	var args []any
	if len(except) > 0 {
		where = ` WHERE id <> ALL($1)`
		args = append(args, except)
	}
	query := `SELECT md5(COALESCE(string_agg(k, E'\n' ORDER BY k), ''))
	          FROM (SELECT concat_ws('|', ` + strings.Join(parts, ", ") + `) AS k
	                FROM ` + quote(schema) + `.` + quote(table.Table) + where + `) s`
	var digest string
	if err := conn.QueryRow(ctx, query, args...).Scan(&digest); err != nil {
		return "", fmt.Errorf("portmigrate: read the keys of %s: %w", table.Table, err)
	}
	return digest, nil
}

// countRowsExcept counts the rows of a table without the identifiers.
func countRowsExcept(ctx context.Context, conn querier, schema, table string, except []string) (int64, error) {
	if len(except) == 0 {
		return countRows(ctx, conn, schema, table)
	}

	var count int64
	query := `SELECT count(*) FROM ` + quote(schema) + `.` + quote(table) + ` WHERE id <> ALL($1)`
	if err := conn.QueryRow(ctx, query, except).Scan(&count); err != nil {
		return 0, fmt.Errorf("portmigrate: count the rows of %s: %w", table, err)
	}
	return count, nil
}

// verifyMeta checks the shape the settings of the instance are read in.
// A reader of the meta table takes the last of its rows, and one writer
// updates it without a WHERE, so more than one row is a wrong instance.
func verifyMeta(ctx context.Context, target *pgx.Conn, plan *Plan) ([]Check, error) {
	table, ok := plan.Table("meta")
	if !ok || !table.Copy {
		return nil, nil
	}
	var rows int64
	query := `SELECT count(*) FROM ` + quote(plan.TargetSchema) + `.meta`
	if err := target.QueryRow(ctx, query).Scan(&rows); err != nil {
		return nil, fmt.Errorf("portmigrate: read the rows of meta: %w", err)
	}
	checks := []Check{{
		Name:   "the number of rows of meta",
		OK:     rows <= 1,
		Detail: fmt.Sprintf("%d rows of settings", rows),
	}}

	var users int64
	if err := target.QueryRow(ctx, `SELECT count(*) FROM `+quote(plan.TargetSchema)+`.`+quote("user")).Scan(&users); err != nil {
		return nil, fmt.Errorf("portmigrate: read the accounts of this instance: %w", err)
	}
	var root *string
	if err := target.QueryRow(ctx, `SELECT "rootUserId" FROM `+quote(plan.TargetSchema)+`.meta LIMIT 1`).Scan(&root); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("portmigrate: read the root account of this instance: %w", err)
	}
	checks = append(checks, Check{
		Name:   "the root account of the instance",
		OK:     users == 0 || root != nil,
		Detail: fmt.Sprintf("%d accounts, root account present: %v", users, root != nil),
	})
	return checks, nil
}

// verifyReactions compares the cache of the reactions of the notes with the
// rows of `note_reaction`.
func verifyReactions(ctx context.Context, target *pgx.Conn, plan *Plan) ([]Check, error) {
	if _, ok := plan.Table("note_reaction"); !ok {
		return nil, nil
	}

	var differ int64
	query := `
		WITH counted AS (
			SELECT "noteId", reaction, count(*) AS count
			FROM ` + quote(plan.TargetSchema) + `.note_reaction
			GROUP BY 1, 2
		), reactions AS (
			SELECT "noteId", jsonb_object_agg(reaction, count) AS value
			FROM counted
			GROUP BY 1
		)
		SELECT count(*)
		FROM ` + quote(plan.TargetSchema) + `.note AS n
		JOIN reactions ON reactions."noteId" = n.id
		WHERE n.reactions <> reactions.value`

	if err := target.QueryRow(ctx, query).Scan(&differ); err != nil {
		return nil, fmt.Errorf("portmigrate: compare the reactions of the notes with their rows: %w", err)
	}

	return []Check{{
		Name:   "the reactions of the notes against the rows of note_reaction",
		OK:     differ == 0,
		Detail: fmt.Sprintf("%d notes count their reactions differently", differ),
	}}, nil
}

// verifyPairCache compares the cache of the pairs of the account and the
// reaction with the rows of note_reaction.
//
// The cache is a function of the rows, as the cache of the counts is: the port
// writes the two together (internal/core/reaction), and the pairs are cut at
// pairCacheMax, which is the cut the copy makes. A copy that stopped halfway
// through the pass leaves notes whose pairs are not the pairs of their rows,
// and the check names them rather than leaving a timeline that answers from a
// cache that is short.
func verifyPairCache(ctx context.Context, target *pgx.Conn, plan *Plan) ([]Check, error) {
	if _, ok := plan.Table("note_reaction"); !ok {
		return nil, nil
	}

	var differ int64
	query := `
		WITH pairs AS (
			SELECT "noteId", array_agg(pair ORDER BY ord) AS value
			FROM (
				SELECT "noteId", ("userId" || '/' || reaction)::varchar AS pair,
				       row_number() OVER (PARTITION BY "noteId" ORDER BY id) AS ord
				FROM ` + quote(plan.TargetSchema) + `.note_reaction
			) numbered
			WHERE ord <= $1
			GROUP BY 1
		)
		SELECT count(*)
		FROM ` + quote(plan.TargetSchema) + `.note AS n
		JOIN pairs ON pairs."noteId" = n.id
		WHERE n."reactionAndUserPairCache" <> pairs.value`

	if err := target.QueryRow(ctx, query, pairCacheMax).Scan(&differ); err != nil {
		return nil, fmt.Errorf("portmigrate: compare the cache of the pairs with the rows of note_reaction: %w", err)
	}

	return []Check{{
		Name:   "the cache of the pairs of the notes against the rows of note_reaction",
		OK:     differ == 0,
		Detail: fmt.Sprintf("%d notes hold other pairs than their rows", differ),
	}}, nil
}

// verifyCounts compares the rows of the source with the rows of this
// instance.
func verifyCounts(ctx context.Context, source querier, target *pgx.Conn, plan *Plan, moved []string) ([]Check, error) {
	checks := make([]Check, 0, len(plan.Order))

	for _, name := range plan.Order {
		table, ok := plan.Table(name)
		if !ok || !table.Copy {
			continue
		}

		// The drafts the tool wrote are on this side only.
		except := moved
		if table.Table != "note_draft" {
			except = nil
		}

		from, err := countRows(ctx, source, plan.SourceSchema, table.Table)
		if err != nil {
			return checks, err
		}
		to, err := countRowsExcept(ctx, target, plan.TargetSchema, table.Table, except)
		if err != nil {
			return checks, err
		}

		check := Check{
			Name:   "the rows of " + table.Table,
			Detail: fmt.Sprintf("the source holds %d, this instance holds %d", from, to),
		}
		if len(except) > 0 {
			check.Detail += fmt.Sprintf(" (without the %d drafts of -move-scheduled)", len(except))
		}
		switch {
		case to == from:
			check.OK = true
		case to > from:
			check.Detail += fmt.Sprintf(" — %d extra rows", to-from)
		default:
			check.Detail += fmt.Sprintf(" — %d rows did not arrive", from-to)
		}
		checks = append(checks, check)
	}

	return checks, nil
}

// verifyRelations looks for the rows that point at a row that is not there.
func verifyRelations(ctx context.Context, target *pgx.Conn, plan *Plan) ([]Check, error) {
	checks := make([]Check, 0, len(relations))

	for _, rel := range relations {
		table, ok := plan.Table(rel.Table)
		if !ok || !table.Copy {
			continue
		}

		has, err := hasColumn(ctx, target, plan.TargetSchema, rel.Table, rel.Column)
		if err != nil {
			return checks, err
		}
		if !has {
			continue
		}

		query := `SELECT count(*) FROM ` + quote(plan.TargetSchema) + `.` + quote(rel.Table) + ` AS c
			WHERE c.` + quote(rel.Column) + ` IS NOT NULL
			  AND NOT EXISTS (
				SELECT 1 FROM ` + quote(plan.TargetSchema) + `.` + quote(rel.Parent) + ` AS p
				WHERE p.id = c.` + quote(rel.Column) + `)`

		var orphans int64
		if err := target.QueryRow(ctx, query).Scan(&orphans); err != nil {
			return checks, fmt.Errorf("portmigrate: look for the rows of %s that point at nothing: %w", rel.Table, err)
		}

		checks = append(checks, Check{
			Name:   fmt.Sprintf("the rows of %s whose %s points at a row of %s", rel.Table, rel.Column, rel.Parent),
			OK:     orphans == 0,
			Detail: fmt.Sprintf("%d rows point at nothing", orphans),
		})
	}

	return checks, nil
}

// verifyKeys checks the keys that the federation signs with.
func verifyKeys(ctx context.Context, source querier, target *pgx.Conn, plan *Plan) ([]Check, error) {
	checks := make([]Check, 0, 2)

	if _, ok := plan.Table("user_keypair"); !ok {
		return checks, nil
	}

	from, err := countRows(ctx, source, plan.SourceSchema, "user_keypair")
	if err != nil {
		return checks, err
	}
	to, err := countRows(ctx, target, plan.TargetSchema, "user_keypair")
	if err != nil {
		return checks, err
	}

	checks = append(checks, Check{
		Name:   "the keys that the instance signs with",
		OK:     to >= from,
		Detail: fmt.Sprintf("the source holds %d, this instance holds %d", from, to),
	})

	if from == 0 || to == 0 {
		return checks, nil
	}

	// One key used to stand for all of them. Every account that signs a
	// delivery has its own, so the digest reads all of them, and it reads the
	// private key too: a lost or swapped private key cannot sign the delivery
	// that the public key is supposed to verify.
	read := func(conn querier, schema string) (string, error) {
		var digest string
		err := conn.QueryRow(ctx,
			`SELECT md5(COALESCE(string_agg("userId" || '|' || "publicKey" || '|' || "privateKey", E'\n' ORDER BY "userId"), ''))
			 FROM `+quote(schema)+`.user_keypair`).Scan(&digest)
		if err != nil {
			return "", err
		}
		return digest, nil
	}

	sourceKeys, err := read(source, plan.SourceSchema)
	if err != nil {
		return checks, fmt.Errorf("portmigrate: read the keys of the source: %w", err)
	}
	targetKeys, err := read(target, plan.TargetSchema)
	if err != nil {
		return checks, fmt.Errorf("portmigrate: read the keys of this instance: %w", err)
	}

	checks = append(checks, Check{
		Name:   "every key of the instance, byte for byte",
		OK:     sourceKeys == targetKeys,
		Detail: "the keys of the source and the keys of this instance are the same",
	})
	if sourceKeys != targetKeys {
		checks[len(checks)-1].Detail = "the keys differ, and every instance that knows the source refuses the deliveries of this one"
	}

	return checks, nil
}

// verifyPasswords tells what the passwords of the source are made of.
//
// The port verifies bcrypt and Argon2id, so the check is about what the
// operator should expect: a source whose passwords are neither leaves the
// accounts unable to sign in, and the copy cannot tell it any other way,
// because a password is verified against a plaintext that the database does
// not hold.
func verifyPasswords(ctx context.Context, source querier, plan *Plan) ([]Check, error) {
	has, err := hasColumn(ctx, source, plan.SourceSchema, "user_profile", "password")
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, nil
	}

	rows, err := source.Query(ctx, `
		SELECT CASE
			WHEN password LIKE '$argon2id$%' THEN 'argon2id'
			WHEN password LIKE '$2%' THEN 'bcrypt'
			WHEN password IS NULL THEN 'none'
			ELSE 'other'
		END AS kind, count(*)
		FROM `+quote(plan.SourceSchema)+`.user_profile
		GROUP BY 1
		ORDER BY 1`)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the passwords of the source: %w", err)
	}
	defer rows.Close()

	counts := map[string]int64{}
	for rows.Next() {
		var kind string
		var count int64
		if err := rows.Scan(&kind, &count); err != nil {
			return nil, err
		}
		counts[kind] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	kinds := make([]string, 0, len(counts))
	for kind := range counts {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)

	detail := ""
	for _, kind := range kinds {
		if detail != "" {
			detail += ", "
		}
		detail += fmt.Sprintf("%s %d", kind, counts[kind])
	}
	if detail == "" {
		detail = "the source holds no account with a password"
	}

	// A prefix is not a verdict: an argon2id hash whose parameters are out
	// of the bounds of the verifier, or a bcrypt hash of a malformed shape,
	// is refused at every sign in. Read them all before the copy is called
	// good, because a password cannot be reconstructed from a hash.
	hashes, err := source.Query(ctx, `
		SELECT password FROM `+quote(plan.SourceSchema)+`.user_profile
		WHERE password IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("portmigrate: read the hashes of the source: %w", err)
	}
	defer hashes.Close()
	var unverifiable int64
	for hashes.Next() {
		var hash string
		if err := hashes.Scan(&hash); err != nil {
			return nil, err
		}
		if !passwd.Verifiable(hash) {
			unverifiable++
		}
	}
	if err := hashes.Err(); err != nil {
		return nil, err
	}
	if unverifiable > 0 {
		detail += fmt.Sprintf("; %d hashes cannot be verified by this instance", unverifiable)
	}

	return []Check{{
		Name:   "the passwords of the source",
		OK:     counts["other"] == 0 && unverifiable == 0,
		Detail: detail,
	}}, nil
}

// hasColumn tells whether a table holds a column.
func hasColumn(ctx context.Context, conn querier, schema, table, column string) (bool, error) {
	found, err := sqlc.New(conn).PortMigrateCatalogHasColumn(ctx, sqlc.PortMigrateCatalogHasColumnParams{
		SchemaName: schema, TableName: table, ColumnName: column,
	})
	if err != nil {
		return false, fmt.Errorf("portmigrate: look for the column %s.%s: %w", table, column, err)
	}
	return found, nil
}
