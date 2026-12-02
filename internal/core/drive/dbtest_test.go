//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive_test

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

//go:embed testdata/sql/dbtest_test/aFile-01.sql
var sqlFixturedbtesttestaFile01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aService returns the service of the drive of the instance.
//
// The roles are left out: the search by hash reads the files of the account and
// nothing else, and the endpoint hands the role in to the operations that need
// one.
func aService(pool *db.Pool) *drive.Service {
	return drive.NewService(pool, sqlc.New(pool), &config.Config{}, nil)
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := user.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
}

// aFile writes a file of the drive down and answers with its identifier.
//
// The moment of the identifier is what makes the rows distinct, because the
// identifiers of a test are made in the same millisecond and the table has a
// primary key.
func aFile(t *testing.T, ctx context.Context, pool *db.Pool, owner *sqlc.User, hash, name string, moment time.Time) string {
	t.Helper()

	id := mid.AID(moment)
	url := "https://example.test/files/" + id
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestaFile01, id, owner.ID, hash, name, url); err != nil {
		t.Fatalf("write the file %s: %v", name, err)
	}
	return id
}

// TestTheFilesOfAHashAreTheOnesOfTheAccount checks the search of the files by
// the hash of their contents.
//
// The upstream drive/files/find-by-hash endpoint answers with an array and the
// schema holds one file per hash and owner, so the answer is a list of one on an
// installation that carries the index of the hash. What the search may not do is
// answer with the file of another account that holds the same bytes, or with a
// file of another hash.
func TestTheFilesOfAHashAreTheOnesOfTheAccount(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)

	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	const (
		hash  = "d41d8cd98f00b204e9800998ecf8427e"
		other = "0cc175b9c0f1b6a831c399e269772661"
	)

	moment := time.Now()
	mine := aFile(t, ctx, pool, alice, hash, "mine.png", moment)
	ofAnotherHash := aFile(t, ctx, pool, alice, other, "another-hash.png", moment.Add(time.Millisecond))
	ofBob := aFile(t, ctx, pool, bob, hash, "of-bob.png", moment.Add(2*time.Millisecond))

	files, err := service.FindFilesByHash(ctx, hash, alice.ID)
	if err != nil {
		t.Fatalf("find the files of the hash: %v", err)
	}

	seen := map[string]bool{}
	for _, file := range files {
		seen[file.ID] = true
	}

	if len(files) != 1 {
		t.Fatalf("the account holds one file of the hash, the search answered with %d", len(files))
	}
	if !seen[mine] {
		t.Fatal("the search lost the file of the account")
	}
	if seen[ofAnotherHash] {
		t.Fatal("the search answered with a file of another hash")
	}
	if seen[ofBob] {
		t.Fatal("the search answered with a file of another account")
	}

	none, err := service.FindFilesByHash(ctx, "ffffffffffffffffffffffffffffffff", alice.ID)
	if err != nil {
		t.Fatalf("find the files of an unknown hash: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("an unknown hash answered with %d files", len(none))
	}
	if none == nil {
		t.Fatal("an unknown hash answered with nothing rather than with an empty list")
	}
}
