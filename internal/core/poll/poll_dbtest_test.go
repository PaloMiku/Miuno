//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package poll_test

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/poll"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/poll_dbtest_test/anAccount-01.sql
var sqlFixturepolldbtesttestanAccount01 string

//go:embed testdata/sql/poll_dbtest_test/aQuestion-01.sql
var sqlFixturepolldbtesttestaQuestion01 string

//go:embed testdata/sql/poll_dbtest_test/aQuestion-02.sql
var sqlFixturepolldbtesttestaQuestion02 string

//go:embed testdata/sql/poll_dbtest_test/TestTheVoteOfAnAccountOfTheInstanceIsHandedToTheInstanceThatWroteTheQuestion-01.sql
var sqlFixturepolldbtesttestTestTheVoteOfAnAccountOfTheInstanceIsHandedToTheInstanceThatWroteTheQuestion01 string

//go:embed testdata/sql/poll_dbtest_test/TestTheVoteOfAnAccountOfAnotherInstanceLeavesTheInstanceThatWroteTheQuestionAlone-01.sql
var sqlFixturepolldbtesttestTestTheVoteOfAnAccountOfAnotherInstanceLeavesTheInstanceThatWroteTheQuestionAlone01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// recordingDeliverer holds the deliveries the votes handed to it.
//
// The deliverer of the federation of a real instance reads the addresses of
// the accounts out of the database and puts the activities into the queue of
// the instance. A test holds the calls of the service of the polls instead,
// so that the test can tell which votes the service handed over and which
// changes of a question it announced.
type recordingDeliverer struct {
	// votes holds the identifier of the account of every vote that was
	// handed over.
	votes []string

	// updates holds the identifier of the note of every change of a
	// question that was announced.
	updates []string
}

func (d *recordingDeliverer) DeliverVote(ctx context.Context, voter *sqlc.User, voteID string, choice int,
	poll *sqlc.Poll, note *sqlc.Note, owner *sqlc.User) error {
	d.votes = append(d.votes, voter.ID)
	return nil
}

func (d *recordingDeliverer) DeliverQuestionUpdate(ctx context.Context, noteID string) error {
	d.updates = append(d.updates, noteID)
	return nil
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string, host any) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	uri := any(nil)
	if host != nil {
		uri = "https://" + host.(string) + "/users/" + name
	}
	if _, err := pool.Exec(ctx, sqlFixturepolldbtesttestanAccount01, id, name, host, uri); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	account, err := sqlc.New(pool).UsersOfIDs(ctx, []string{id})
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	if len(account) != 1 {
		t.Fatalf("the account %s is not there", name)
	}
	return &account[0]
}

// aQuestion writes a note that holds a question down and answers with the
// note of it.
func aQuestion(t *testing.T, ctx context.Context, pool *db.Pool, author *sqlc.User) *sqlc.Note {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturepolldbtesttestaQuestion01, id, author.ID, author.Host); err != nil {
		t.Fatalf("write the note of the question: %v", err)
	}
	if _, err := pool.Exec(ctx, sqlFixturepolldbtesttestaQuestion02, id, author.ID, author.Host); err != nil {
		t.Fatalf("write the question: %v", err)
	}

	found, err := note.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the note of the question: %v", err)
	}
	if found == nil {
		t.Fatalf("the note of the question is not there")
	}
	return found
}

// TestTheVoteOfAnAccountOfTheInstanceIsHandedToTheInstanceThatWroteTheQuestion
// checks that the service of the polls hands the vote of an account of the
// instance to the account of another instance that wrote the question, and
// that it announces the change of the counts of it.
//
// The upstream backend delivers the vote to the account that wrote the
// question when the vote was carried out by an account of the instance, and
// it tells the followers of the account that wrote the question of the
// change of the counts of it after every vote.
//
// Source: packages/backend/src/server/api/endpoints/notes/polls/vote.ts,
// packages/backend/src/core/PollService.ts
func TestTheVoteOfAnAccountOfTheInstanceIsHandedToTheInstanceThatWroteTheQuestion(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	author := anAccount(t, ctx, pool, "author", "remote.example")
	voter := anAccount(t, ctx, pool, "voter", nil)
	question := aQuestion(t, ctx, pool, author)

	deliverer := &recordingDeliverer{}
	service := poll.NewService(pool, sqlc.New(pool), &config.Config{}, note.NewService(pool, sqlc.New(pool), &config.Config{}),
		poll.WithDeliverer(deliverer))

	if err := service.Vote(ctx, voter, question, 0); err != nil {
		t.Fatalf("carry the vote out: %v", err)
	}

	if len(deliverer.votes) != 1 || deliverer.votes[0] != voter.ID {
		t.Fatalf("the votes that were handed over hold %v, want the vote of %s", deliverer.votes, voter.ID)
	}
	if len(deliverer.updates) != 1 || deliverer.updates[0] != question.ID {
		t.Fatalf("the changes that were announced hold %v, want the change of %s", deliverer.updates, question.ID)
	}

	var apples int
	if err := pool.QueryRow(ctx, sqlFixturepolldbtesttestTestTheVoteOfAnAccountOfTheInstanceIsHandedToTheInstanceThatWroteTheQuestion01, question.ID).Scan(&apples); err != nil {
		t.Fatalf("read the counts of the question: %v", err)
	}
	if apples != 1 {
		t.Fatalf("the question holds %d votes for the first choice, want 1", apples)
	}
}

// TestTheVoteOfAnAccountOfAnotherInstanceLeavesTheInstanceThatWroteTheQuestionAlone
// checks that the service of the polls hands no vote that an account of
// another instance carried out back to the network, and that it announces
// the change of the counts of the question of the instance all the same.
//
// The upstream backend writes the vote that an account of another instance
// carries out into the database of the instance and it tells the followers
// of the account that wrote the question of the change of the counts of it:
// the vote itself reaches the instance that wrote the question from the
// account that carried it out alone, and the port hands no vote back that
// reached the instance already.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts,
// packages/backend/src/core/PollService.ts
func TestTheVoteOfAnAccountOfAnotherInstanceLeavesTheInstanceThatWroteTheQuestionAlone(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	author := anAccount(t, ctx, pool, "author", "remote.example")
	voter := anAccount(t, ctx, pool, "voter", "voter.example")
	question := aQuestion(t, ctx, pool, author)

	deliverer := &recordingDeliverer{}
	service := poll.NewService(pool, sqlc.New(pool), &config.Config{}, note.NewService(pool, sqlc.New(pool), &config.Config{}),
		poll.WithDeliverer(deliverer))

	if err := service.Vote(ctx, voter, question, 1); err != nil {
		t.Fatalf("carry the vote out: %v", err)
	}

	if len(deliverer.votes) != 0 {
		t.Fatalf("the votes that were handed over hold %v, want nothing", deliverer.votes)
	}
	if len(deliverer.updates) != 1 || deliverer.updates[0] != question.ID {
		t.Fatalf("the changes that were announced hold %v, want the change of %s", deliverer.updates, question.ID)
	}

	var pears int
	if err := pool.QueryRow(ctx, sqlFixturepolldbtesttestTestTheVoteOfAnAccountOfAnotherInstanceLeavesTheInstanceThatWroteTheQuestionAlone01, question.ID).Scan(&pears); err != nil {
		t.Fatalf("read the counts of the question: %v", err)
	}
	if pears != 1 {
		t.Fatalf("the question holds %d votes for the second choice, want 1", pears)
	}
}
