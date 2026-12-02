//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/reaction"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/inbox_like_db_test/TestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce-01.sql
var sqlFixtureinboxlikedbtestTestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce01 string

//go:embed testdata/sql/inbox_like_db_test/TestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce-02.sql
var sqlFixtureinboxlikedbtestTestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce02 string

// TestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce checks that the
// like that an instance sends twice leaves one reaction.
//
// The other instance sends the activity again when it does not hear the answer
// of the instance, and the queue of the inbox carries every activity of the
// post that carried it out: a like that a second delivery carries out a second
// time is a reaction that the note counts twice and a notification that the
// author reads twice.
func TestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}

	alice := anAccount(t, ctx, pool, "alice", "")
	bob := anAccount(t, ctx, pool, "bob", "remote.example")

	noteID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixtureinboxlikedbtestTestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce01, noteID, alice.ID); err != nil {
		t.Fatalf("write the note of the instance: %v", err)
	}

	actions := &inboxActions{
		pool:        pool,
		cfg:         cfg,
		instanceURL: cfg.URL,
		accounts:    user.NewService(pool, sqlc.New(pool), cfg),
		reactions:   reaction.NewService(pool, sqlc.New(pool), cfg),
	}

	actor := &activitypub.RemoteAccount{
		ID:       bob.ID,
		Username: bob.Username,
		Host:     "remote.example",
		URI:      *bob.URI,
	}
	activity := map[string]any{
		"id":      "https://remote.example/activities/like-1",
		"type":    "Like",
		"actor":   *bob.URI,
		"object":  cfg.URL + "/notes/" + noteID,
		"content": "❤️",
	}

	answer, err := actions.Like(ctx, actor, activity)
	if err != nil {
		t.Fatalf("carry the like out: %v", err)
	}
	if answer != activitypub.AnswerOK {
		t.Fatalf("the like was answered with %q, want the answer of a like that was carried out", answer)
	}

	// The other instance sends the same activity again, because it did not
	// hear the answer of the instance.
	answer, err = actions.Like(ctx, actor, activity)
	if err != nil {
		t.Fatalf("carry the like out a second time: %v", err)
	}
	if !strings.HasPrefix(answer, "skip") {
		t.Fatalf("the like that was carried out already was answered with %q, want one that says it was left alone", answer)
	}

	var reactions int
	if err := pool.QueryRow(ctx, sqlFixtureinboxlikedbtestTestTheLikeOfAnAccountOfAnotherInstanceIsCarriedOutOnce02,
		noteID, bob.ID).Scan(&reactions); err != nil {
		t.Fatalf("read the reactions of the note: %v", err)
	}
	if reactions != 1 {
		t.Fatalf("the note holds %d reactions of the account, want one", reactions)
	}
}
