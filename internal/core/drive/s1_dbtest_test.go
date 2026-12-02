//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// TestS1StaleSnapshotDoesNotRegisterRetiredFile holds the reference lock in
// one transaction, starts a post that waits on it, retires the file in the
// lock holder, and then lets the post continue. The post statement took its
// snapshot before the retirement, so a plain state read would see ready.
func TestS1StaleSnapshotDoesNotRegisterRetiredFile(t *testing.T) {
	for _, isolation := range []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable} {
		t.Run(string(isolation), func(t *testing.T) {
			ctx, pool, q, files, _, folder := aStorageInstance(t, true, 0)
			owner := anAccount(t, ctx, pool, "s1-stale-"+strings.ToLower(string(isolation)))
			file := aStoredFile(t, ctx, files, "s1-stale.txt")

			retire, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer retire.Rollback(context.WithoutCancel(ctx))
			if _, err := retire.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, file.ID); err != nil {
				t.Fatalf("take the retirement lock: %v", err)
			}
			if _, err := retire.Exec(ctx,
				`UPDATE drive_storage SET state = 'retained', last_error = 's1_retired' WHERE file_id = $1`, file.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := retire.Exec(ctx, `DELETE FROM drive_file WHERE id = $1`, file.ID); err != nil {
				t.Fatal(err)
			}

			var (
				wait     sync.WaitGroup
				postErr  error
				postDone = make(chan struct{})
			)
			wait.Add(1)
			go func() {
				defer wait.Done()
				defer close(postDone)
				tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: isolation})
				if err != nil {
					postErr = err
					return
				}
				defer tx.Rollback(context.WithoutCancel(ctx))
				if _, err := tx.Exec(ctx,
					`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
					mid.AID(time.Now()), owner.ID, []string{file.ID}); err != nil {
					postErr = err
					return
				}
				postErr = tx.Commit(ctx)
			}()

			if isolation == pgx.ReadCommitted {
				// Let the post take its statement snapshot and wait on the
				// reference lock before the retirement commits.
				deadline := time.Now().Add(3 * time.Second)
				for {
					var waiting int
					if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks
						WHERE locktype = 'advisory' AND NOT granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&waiting); err != nil {
						t.Fatal(err)
					}
					if waiting > 0 {
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("the post did not wait on the reference lock")
					}
					select {
					case <-postDone:
						t.Fatalf("the post finished before the retirement committed: %v", postErr)
					case <-time.After(5 * time.Millisecond):
					}
				}
			} else {
				// A snapshot that is not READ COMMITTED is refused by the
				// protocol before it can register anything.
				select {
				case <-postDone:
				case <-time.After(3 * time.Second):
					t.Fatalf("the post did not finish under %s", isolation)
				}
				if postErr == nil || !isReferenceRefusal(postErr) {
					t.Fatalf("a non-READ COMMITTED post was not refused: %v", postErr)
				}
			}

			if err := retire.Commit(ctx); err != nil {
				t.Fatalf("commit the retirement: %v", err)
			}
			wait.Wait()

			if postErr != nil && !isReferenceRefusal(postErr) {
				t.Fatalf("the post failed for an unexpected reason: %v", postErr)
			}
			var references int
			if err := pool.QueryRow(ctx,
				`SELECT count(*) FROM drive_file_reference WHERE file_id = $1`, file.ID).Scan(&references); err != nil {
				t.Fatal(err)
			}
			if references != 0 {
				t.Fatalf("a retired file received %d references", references)
			}
			location, err := q.DriveStorageOfFile(ctx, file.ID)
			if err != nil || location.State != "retained" {
				t.Fatalf("the storage state is %+v, %v", location, err)
			}
			if !objectExists(t, folder, *file.AccessKey) {
				t.Fatalf("the retired object was removed")
			}
		})
	}
}

// TestS1RetirementWaitsForACommittedReference checks the other order: the
// reference commits first, so the retirement must see it and keep the bytes.
func TestS1RetirementWaitsForACommittedReference(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-forward")
	file := aStoredFile(t, ctx, files, "s1-forward.txt")

	reference, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reference.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := reference.Exec(ctx,
		`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
		mid.AID(time.Now()), owner.ID, []string{file.ID}); err != nil {
		reference.Rollback(ctx)
		t.Fatal(err)
	}

	retired := make(chan error, 1)
	go func() {
		retired <- files.DeleteFile(ctx, file)
	}()
	time.Sleep(50 * time.Millisecond)
	if err := reference.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-retired; err != nil {
		t.Fatalf("retire after the reference: %v", err)
	}
	location, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil || location.State != "retained" || location.LastError == nil || *location.LastError != "references_present" {
		t.Fatalf("the retired location is %+v, %v", location, err)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatalf("the referenced object was removed")
	}
}

// TestS1ReferenceLockOrderIsDeterministic calls the bulk registration with
// opposite file orders. A per-file lock loop deadlocks here; a sorted lock
// set does not.
func TestS1ReferenceLockOrderIsDeterministic(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	first := aStoredFile(t, ctx, files, "s1-order-a.txt")
	second := aStoredFile(t, ctx, files, "s1-order-b.txt")

	start := make(chan struct{})
	run := func(ids []string, owner string) error {
		<-start
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx,
			`SELECT drive_reference_register_all('note', $1, $2, NULL)`, owner, ids); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	results := make(chan error, 2)
	go func() { results <- run([]string{first.ID, second.ID}, "s1-order-left") }()
	go func() { results <- run([]string{second.ID, first.ID}, "s1-order-right") }()
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("opposite orders did not serialize: %v", err)
		}
	}
}

// TestS1StructuredDriveURLIsRegistered checks that an exact Drive URL in a
// structured URL field is no longer silently omitted.
func TestS1StructuredDriveURLIsRegistered(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	file := aStoredFile(t, ctx, files, "s1-url.txt")
	if _, err := pool.Exec(ctx,
		`INSERT INTO emoji (id, name, "originalUrl", "publicUrl") VALUES ('s1-emoji', 's1', $1, $1)`, file.URL); err != nil {
		t.Fatal(err)
	}
	var references int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1 AND owner_kind = 'emoji'`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 1 {
		t.Fatalf("a structured Drive URL registered %d references", references)
	}
}

// TestS1UnprovableURLsAreNotBound requires that aliases, encodings, other
// hosts, similar identifiers, markup and nested JSON never bind to a file.
func TestS1UnprovableURLsAreNotBound(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	file := aStoredFile(t, ctx, files, "s1-unprovable.txt")
	variants := []string{
		file.URL + "?download=1",
		strings.Replace(file.URL, "/", "%2F", 1),
		"https://cdn.example" + strings.TrimPrefix(file.URL, "https://files.example"),
		strings.Replace(file.URL, *file.AccessKey, *file.AccessKey+"9", 1),
		"https://unknown.example/files/" + file.ID,
		"https://files.example/files/" + file.ID + "/nested",
		"https://files.example/files/does-not-exist",
		"[link](" + file.URL + ")",
		`{"nested":{"url":"` + file.URL + `"}}`,
		file.URL + "\nsecond line",
	}
	for index, variant := range variants {
		id := "s1-variant-" + string(rune('a'+index))
		if _, err := pool.Exec(ctx,
			`INSERT INTO emoji (id, name, "originalUrl", "publicUrl") VALUES ($1, $1, $2, $2)`, id, variant); err != nil {
			t.Fatal(err)
		}
	}
	var references int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 0 {
		t.Fatalf("an unprovable URL bound %d references", references)
	}

	// A free-text URL and a nested page JSON URL must not create references.
	owner := anAccount(t, ctx, pool, "s1-free-text")
	if _, err := pool.Exec(ctx,
		`INSERT INTO note (id, "userId", visibility, text) VALUES ($1, $2, 'public', $3)`,
		mid.AID(time.Now()), owner.ID, "see "+file.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO page (id, "updatedAt", title, name, "alignCenter", font, "userId", visibility, content)
		 VALUES ($1, now(), 't', 'n', false, 'sans-serif', $2, 'public', $3)`,
		mid.AID(time.Now()), owner.ID, []byte(`[{"type":"image","url":"`+file.URL+`"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 0 {
		t.Fatalf("free text or nested JSON bound %d references", references)
	}
}

// TestS1FreeTextURLStillKeepsThePublishedObject checks the conservative
// policy: because the free-text URL is untrackable, the object stays retained.
func TestS1FreeTextURLStillKeepsThePublishedObject(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-untracked")
	file := aStoredFile(t, ctx, files, "s1-untracked.txt")
	if _, err := pool.Exec(ctx,
		`INSERT INTO note (id, "userId", visibility, text) VALUES ($1, $2, 'public', $3)`,
		mid.AID(time.Now()), owner.ID, "embedded "+file.URL); err != nil {
		t.Fatal(err)
	}
	if err := files.DeleteFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	location, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil || location.State != "retained" {
		t.Fatalf("the free-text object is %+v, %v", location, err)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatalf("a free-text referenced object was removed")
	}
	var references int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 0 {
		t.Fatalf("free text created %d references", references)
	}
}

// TestS1ReferenceWritesNeverPassUnknownOrRetiredFiles checks that unknown and
// non-ready IDs do not produce controlled references.
func TestS1ReferenceWritesNeverPassUnknownOrRetiredFiles(t *testing.T) {
	ctx, pool, q, files, _, _ := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-unknown")
	file := aStoredFile(t, ctx, files, "s1-unknown.txt")
	if err := q.DriveStorageRetain(ctx, sqlc.DriveStorageRetainParams{
		FileID: file.ID, FromState: "ready", Reason: ptr("s1_retained"),
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{file.ID, "missing-file"} {
		_, err := pool.Exec(ctx,
			`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
			mid.AID(time.Now()), owner.ID, []string{id})
		if id == file.ID && !isReferenceRefusal(err) {
			t.Fatalf("a retained file accepted a reference: %v", err)
		}
	}
	var references int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 0 {
		t.Fatalf("a non-ready file received %d references", references)
	}
}

func isReferenceRefusal(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "55000" || pg.Code == "40001" || pg.Code == "40P01" || pg.Code == "0A000")
}

func ptr(value string) *string { return &value }

// TestS1ManyConcurrentReferencesProtectTheObject checks that every committed
// reference is visible to retirement, not only the first one.
func TestS1ManyConcurrentReferencesProtectTheObject(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-many")
	file := aStoredFile(t, ctx, files, "s1-many.txt")
	const count = 8
	var wait sync.WaitGroup
	errs := make(chan error, count)
	for range count {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := pool.Exec(ctx,
				`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
				mid.AID(time.Now()), owner.ID, []string{file.ID})
			errs <- err
		}()
	}
	wait.Wait()
	for range count {
		if err := <-errs; err != nil {
			t.Fatalf("a concurrent reference failed: %v", err)
		}
	}
	if err := files.DeleteFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	references, err := q.DriveReferenceCount(ctx, file.ID)
	if err != nil || references != count {
		t.Fatalf("the reference count is %d, %v", references, err)
	}
	location, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil || location.State != "retained" {
		t.Fatalf("the storage state is %+v, %v", location, err)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatalf("a referenced object was removed")
	}
}

// TestS1BatchWithOppositeOrdersEndsEveryRound inserts the same two files in
// opposite orders through the whole-transaction retry path.
func TestS1BatchWithOppositeOrdersEndsEveryRound(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-batch")
	first := aStoredFile(t, ctx, files, "s1-batch-a.txt")
	second := aStoredFile(t, ctx, files, "s1-batch-b.txt")
	for round := 0; round < 10; round++ {
		var wait sync.WaitGroup
		errs := make(chan error, 2)
		insert := func(ids []string) error {
			return db.Transaction(ctx, pool, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx,
					`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
					mid.AID(time.Now()), owner.ID, ids)
				return err
			})
		}
		wait.Add(2)
		go func() { defer wait.Done(); errs <- insert([]string{first.ID, second.ID}) }()
		go func() { defer wait.Done(); errs <- insert([]string{second.ID, first.ID}) }()
		wait.Wait()
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
		}
	}
}

// TestS1TerminatedReferenceWriteLeavesNoGhost starts a post that waits on the
// reference lock, terminates its connection, and checks that neither the post
// nor a reference survives.
func TestS1TerminatedReferenceWriteLeavesNoGhost(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-terminate")
	file := aStoredFile(t, ctx, files, "s1-terminate.txt")

	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback(context.WithoutCancel(ctx))
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, file.ID); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		_, err := pool.Exec(ctx,
			`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
			mid.AID(time.Now()), owner.ID, []string{file.ID})
		done <- err
	}()
	<-started
	deadline := time.Now().Add(3 * time.Second)
	var pid int
	for {
		if err := pool.QueryRow(ctx, `SELECT pid FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid()
			  AND query LIKE 'INSERT INTO note%' AND state = 'active'`).Scan(&pid); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the reference write did not appear in pg_stat_activity")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, pid); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("the terminated write reported success")
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var notes, references int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM note WHERE "userId" = $1`, owner.ID).Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if notes != 0 || references != 0 {
		t.Fatalf("a terminated write left %d notes and %d references", notes, references)
	}
}

// TestS1RetiredURLInAStructuredFieldIsNotBound checks that a URL-only update
// after retirement fails to bind, while the published bytes stay retained.
func TestS1RetiredURLInAStructuredFieldIsNotBound(t *testing.T) {
	ctx, pool, q, files, _, folder := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-retired-url")
	file := aStoredFile(t, ctx, files, "s1-retired-url.txt")
	if err := files.DeleteFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE "user" SET "avatarUrl" = $1 WHERE id = $2`, file.URL, owner.ID); err != nil {
		t.Fatal(err)
	}
	var references int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 0 {
		t.Fatalf("a retired URL bound %d references", references)
	}
	location, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil || location.State != "retained" {
		t.Fatalf("the storage state is %+v, %v", location, err)
	}
	if !objectExists(t, folder, *file.AccessKey) {
		t.Fatalf("the retired URL target was removed")
	}
}

// TestS1NoteEditsAndBlogCoversRegisterReferences covers the two tables that
// were outside the 0065 trigger list.
func TestS1NoteEditsAndBlogCoversRegisterReferences(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-late-tables")
	file := aStoredFile(t, ctx, files, "s1-late-tables.txt")
	noteID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx,
		`INSERT INTO note (id, "userId", visibility) VALUES ($1, $2, 'public')`, noteID, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO note_edit (id, "noteId", "updatedAt", "fileIds") VALUES ($1, $2, now(), $3)`,
		mid.AID(time.Now()), noteID, []string{file.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO blog_post (id, "userId", slug, "createdAt", "updatedAt", "coverUrl")
		 VALUES ($1, $2, 's1-post', now(), now(), $3)`,
		mid.AID(time.Now()), owner.ID, file.URL); err != nil {
		t.Fatal(err)
	}
	var edits, covers int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1 AND owner_kind = 'note_edit'`, file.ID).Scan(&edits); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM drive_file_reference WHERE file_id = $1 AND owner_kind = 'blog_post'`, file.ID).Scan(&covers); err != nil {
		t.Fatal(err)
	}
	if edits != 1 || covers != 1 {
		t.Fatalf("note_edit registered %d and blog_post %d references", edits, covers)
	}
}

// TestS1ReferenceRevocationAndRetirementRace checks both orders of removing
// the last reference and retiring the published file. The bytes stay.
func TestS1ReferenceRevocationAndRetirementRace(t *testing.T) {
	for attempt := 0; attempt < 4; attempt++ {
		ctx, pool, q, files, _, folder := aStorageInstance(t, true, 0)
		owner := anAccount(t, ctx, pool, fmt.Sprintf("s1-revoke-%d", attempt))
		file := aStoredFile(t, ctx, files, fmt.Sprintf("s1-revoke-%d.txt", attempt))
		noteID := aNoteWithFile(t, ctx, pool, owner.ID, file.ID)

		var wait sync.WaitGroup
		var deleteNote, retire error
		wait.Add(2)
		go func() {
			defer wait.Done()
			_, deleteNote = pool.Exec(ctx, `DELETE FROM note WHERE id = $1`, noteID)
		}()
		go func() {
			defer wait.Done()
			retire = files.DeleteFile(ctx, file)
		}()
		wait.Wait()
		if deleteNote != nil || retire != nil {
			t.Fatalf("attempt %d: note=%v retire=%v", attempt, deleteNote, retire)
		}
		references, err := q.DriveReferenceCount(ctx, file.ID)
		if err != nil || references != 0 {
			t.Fatalf("attempt %d: references %d, %v", attempt, references, err)
		}
		location, err := q.DriveStorageOfFile(ctx, file.ID)
		if err != nil || location.State != "retained" {
			t.Fatalf("attempt %d: storage %+v, %v", attempt, location, err)
		}
		if !objectExists(t, folder, *file.AccessKey) {
			t.Fatalf("attempt %d: the published bytes were removed", attempt)
		}
	}
}

// TestS1RepeatedFileIDsAreOneReference checks the sorted, distinct lock set
// and the primary key of the registry.
func TestS1RepeatedFileIDsAreOneReference(t *testing.T) {
	ctx, pool, q, files, _, _ := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-repeat")
	file := aStoredFile(t, ctx, files, "s1-repeat.txt")
	noteID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx,
		`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
		noteID, owner.ID, []string{file.ID, file.ID, file.ID}); err != nil {
		t.Fatal(err)
	}
	references, err := q.DriveReferenceCount(ctx, file.ID)
	if err != nil || references != 1 {
		t.Fatalf("repeated IDs produced %d references, %v", references, err)
	}
}

// TestS1EveryNonReadyStateRefusesReferences walks the lifecycle states that
// forbid new references and checks each one at the trigger boundary.
func TestS1EveryNonReadyStateRefusesReferences(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	owner := anAccount(t, ctx, pool, "s1-states")
	for _, state := range []string{"writing", "pending", "quarantined", "retained", "failed", "deleted"} {
		file := aStoredFile(t, ctx, files, "s1-state-"+state+".txt")
		if _, err := pool.Exec(ctx,
			`UPDATE drive_storage SET state = $1 WHERE file_id = $2`, state, file.ID); err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		_, err := pool.Exec(ctx,
			`INSERT INTO note (id, "userId", visibility, "fileIds") VALUES ($1, $2, 'public', $3)`,
			mid.AID(time.Now()), owner.ID, []string{file.ID})
		if !isReferenceRefusal(err) {
			t.Fatalf("the %s state accepted a reference: %v", state, err)
		}
	}
}

// TestS1ASharedURLProtectsEveryRowThatNamesIt checks that LIMIT 1 resolution
// cannot leave a second row unprotected.
func TestS1ASharedURLProtectsEveryRowThatNamesIt(t *testing.T) {
	ctx, pool, _, files, _, _ := aStorageInstance(t, true, 0)
	file := aStoredFile(t, ctx, files, "s1-shared-url.txt")
	if _, err := pool.Exec(ctx,
		`INSERT INTO drive_file (id, md5, name, type, size, "storedInternal", url, "accessKey")
		 VALUES ('s1-shared-copy', $1, 'copy.txt', 'text/plain', $2, true, $3, 'shared-copy-key')`,
		file.MD5, file.Size, file.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO emoji (id, name, "originalUrl", "publicUrl") VALUES ('s1-shared', 's1', $1, $1)`, file.URL); err != nil {
		t.Fatal(err)
	}
	var references int
	if err := pool.QueryRow(ctx,
		`SELECT count(DISTINCT file_id) FROM drive_file_reference
		 WHERE file_id IN ($1, 's1-shared-copy') AND owner_kind = 'emoji'`, file.ID).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 2 {
		t.Fatalf("the shared URL protected %d of 2 rows", references)
	}
}
