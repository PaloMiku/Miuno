//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notification_test

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/endedpoll_dbtest_test/anAccount-01.sql
var sqlFixtureendedpolldbtesttestanAccount01 string

//go:embed testdata/sql/endedpoll_dbtest_test/anAccount-02.sql
var sqlFixtureendedpolldbtesttestanAccount02 string

//go:embed testdata/sql/endedpoll_dbtest_test/aQuestionWithVotes-01.sql
var sqlFixtureendedpolldbtesttestaQuestionWithVotes01 string

//go:embed testdata/sql/endedpoll_dbtest_test/aQuestionWithVotes-02.sql
var sqlFixtureendedpolldbtesttestaQuestionWithVotes02 string

//go:embed testdata/sql/endedpoll_dbtest_test/aQuestionWithVotes-03.sql
var sqlFixtureendedpolldbtesttestaQuestionWithVotes03 string

//go:embed testdata/sql/endedpoll_dbtest_test/toldOf-01.sql
var sqlFixtureendedpolldbtesttesttoldOf01 string

//go:embed testdata/sql/endedpoll_dbtest_test/TestTheEndOfAPollOfANoteThatIsGoneIsToldToNobody-01.sql
var sqlFixtureendedpolldbtesttestTestTheEndOfAPollOfANoteThatIsGoneIsToldToNobody01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// anAccount writes an account down and answers with its identifier.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string, host any) string {
	t.Helper()

	id := mid.AID(time.Now())
	uri := any(nil)
	if host != nil {
		uri = "https://" + host.(string) + "/users/" + name
	}
	if _, err := pool.Exec(ctx, sqlFixtureendedpolldbtesttestanAccount01, id, name, host, uri); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}
	// The profile of the account decides whether the account receives the
	// telling at all, so the accounts of the instance hold one.
	if host == nil {
		if _, err := pool.Exec(ctx, sqlFixtureendedpolldbtesttestanAccount02, id); err != nil {
			t.Fatalf("write the profile of %s: %v", name, err)
		}
	}
	return id
}

// aQuestionWithVotes writes a note that holds a question down, and the votes
// of the accounts that the caller names, and answers with the identifier of
// the note.
func aQuestionWithVotes(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User,
	choices int, votes map[string]int) string {
	t.Helper()

	noteID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureendedpolldbtesttestaQuestionWithVotes01, noteID, author.ID, author.Host); err != nil {
		t.Fatalf("write the note of the question: %v", err)
	}

	zero := make([]string, choices)
	for i := range zero {
		zero[i] = "0"
	}
	pollChoices := make([]string, choices)
	for i := range pollChoices {
		pollChoices[i] = "choice"
	}
	if _, err := pool.Exec(ctx, sqlFixtureendedpolldbtesttestaQuestionWithVotes02,
		noteID, "{"+joinStrings(pollChoices, ",")+"}", "{"+joinStrings(zero, ",")+"}",
		author.ID, author.Host); err != nil {
		t.Fatalf("write the question: %v", err)
	}

	for voterID, choice := range votes {
		if _, err := pool.Exec(ctx, sqlFixtureendedpolldbtesttestaQuestionWithVotes03, mid.AID(time.Now()), voterID, noteID, choice); err != nil {
			t.Fatalf("write the vote: %v", err)
		}
	}
	return noteID
}

func joinStrings(parts []string, mark string) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += mark
		}
		out += part
	}
	return out
}

// toldOf counts the tellings of the end of a poll that an account holds.
func toldOf(t *testing.T, ctx context.Context, pool *db.Pool, userID string) int {
	t.Helper()

	var told int
	if err := pool.QueryRow(ctx, sqlFixtureendedpolldbtesttesttoldOf01, userID).Scan(&told); err != nil {
		t.Fatalf("read the tellings of %s: %v", userID, err)
	}
	return told
}

// TestTheEndOfAPollIsToldToTheAccountsOfTheInstance checks that the telling
// of the end of a poll reaches the account that wrote the note and every
// account of the instance that voted for it, once for every account, and
// that it reaches no account of another instance.
//
// The upstream backend tells the account that wrote the note and every
// account that voted for the poll, and it tells none of the accounts that
// live on another instance, because the telling of those belongs to the
// instance that holds them.
//
// Source: packages/backend/src/queue/processors/EndedPollNotificationProcessorService.ts
func TestTheEndOfAPollIsToldToTheAccountsOfTheInstance(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	author := anAccount(t, ctx, pool, "author", nil)
	localVoter := anAccount(t, ctx, pool, "localvoter", nil)
	remoteVoter := anAccount(t, ctx, pool, "remotevoter", "remote.example")

	noteID := aQuestionWithVotes(t, ctx, pool, &sqlc.User{ID: author}, 2, map[string]int{
		localVoter:  0,
		remoteVoter: 1,
		author:      1,
	})

	service := notification.NewService(pool, sqlc.New(pool), &config.Config{})
	if err := service.NotifyOfEndedPoll(ctx, noteID); err != nil {
		t.Fatalf("tell the accounts of the end of the poll: %v", err)
	}

	if told := toldOf(t, ctx, pool, author); told != 1 {
		t.Fatalf("the author holds %d tellings, want 1", told)
	}
	if told := toldOf(t, ctx, pool, localVoter); told != 1 {
		t.Fatalf("the voter of the instance holds %d tellings, want 1", told)
	}
	if told := toldOf(t, ctx, pool, remoteVoter); told != 0 {
		t.Fatalf("the account of the other instance holds %d tellings, want 0", told)
	}
}

// TestTheEndOfAPollOfANoteThatIsGoneIsToldToNobody checks that the telling
// of the end of a poll reaches nobody when the note of the poll is gone or
// when the note holds no poll any more.
//
// The upstream backend hands the telling to nobody in both of the cases.
//
// Source: packages/backend/src/queue/processors/EndedPollNotificationProcessorService.ts
func TestTheEndOfAPollOfANoteThatIsGoneIsToldToNobody(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	author := anAccount(t, ctx, pool, "author", nil)
	voter := anAccount(t, ctx, pool, "voter", nil)

	noteID := aQuestionWithVotes(t, ctx, pool, &sqlc.User{ID: author}, 2, map[string]int{
		voter: 0,
	})
	if _, err := pool.Exec(ctx, sqlFixtureendedpolldbtesttestTestTheEndOfAPollOfANoteThatIsGoneIsToldToNobody01, noteID); err != nil {
		t.Fatalf("take the note away: %v", err)
	}

	service := notification.NewService(pool, sqlc.New(pool), &config.Config{})
	if err := service.NotifyOfEndedPoll(ctx, noteID); err != nil {
		t.Fatalf("tell the accounts of the end of the poll: %v", err)
	}

	if told := toldOf(t, ctx, pool, author); told != 0 {
		t.Fatalf("the author holds %d tellings, want 0", told)
	}
	if told := toldOf(t, ctx, pool, voter); told != 0 {
		t.Fatalf("the voter holds %d tellings, want 0", told)
	}
}
