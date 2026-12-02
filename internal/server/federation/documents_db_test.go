//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/documents_db_test/testCollectionOfFollows-01.sql
var sqlFixturedocumentsdbtesttestCollectionOfFollows01 string

//go:embed testdata/sql/documents_db_test/testCollectionOfFollows-02.sql
var sqlFixturedocumentsdbtesttestCollectionOfFollows02 string

//go:embed testdata/sql/documents_db_test/testCollectionOfFollows-03.sql
var sqlFixturedocumentsdbtesttestCollectionOfFollows03 string

//go:embed testdata/sql/documents_db_test/TestTheOutboxWalksForwardFromTheSinceIdentifier-01.sql
var sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier01 string

//go:embed testdata/sql/documents_db_test/TestTheOutboxWalksForwardFromTheSinceIdentifier-02.sql
var sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier02 string

//go:embed testdata/sql/documents_db_test/TestTheOutboxWalksForwardFromTheSinceIdentifier-03.sql
var sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier03 string

// collectionPage is the part of a page of a collection of the federation
// that the test reads.
type collectionPage struct {
	OrderedItems []any  `json:"orderedItems"`
	Next         string `json:"next"`
}

// TestTheFollowersCollectionPagesByTheRelation checks that the followers of
// an account are paged by the identifier of the follow relation rather than
// by the identifier of the account.
func TestTheFollowersCollectionPagesByTheRelation(t *testing.T) {
	testCollectionOfFollows(t, true)
}

// TestTheFollowingCollectionPagesByTheRelation checks that the accounts an
// account follows are paged by the identifier of the follow relation rather
// than by the identifier of the account.
func TestTheFollowingCollectionPagesByTheRelation(t *testing.T) {
	testCollectionOfFollows(t, false)
}

// testCollectionOfFollows checks one of the two collections of the follow
// relations of an account.
//
// The query orders and filters the relations by the identifier of the
// relation, and the extra row it reads tells whether there is a next page.
// The page itself holds only ten accounts, and the cursor is the relation of
// the last account of the page.
func testCollectionOfFollows(t *testing.T, followers bool) {
	t.Helper()

	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}
	service := New(Options{Pool: func() *db.Pool { return pool }, Config: cfg})

	if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtesttestCollectionOfFollows01); err != nil {
		t.Fatalf("turn the federation on: %v", err)
	}
	meta.Forget()
	t.Cleanup(func() {
		// The instance of the test holds its settings in one row, and a test
		// that turned the federation on puts it back the way the row was.
		if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtesttestCollectionOfFollows02); err != nil {
			t.Errorf("put the federation of the test instance back: %v", err)
		}
		meta.Forget()
	})

	alice := anAccount(t, ctx, pool, "alice", "")

	// The relations are newer than the accounts, so the cursor of the old
	// page, which was a user ID, matches no relation at all.
	base := time.Now().Add(time.Hour)
	relationIDs := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		account := anAccount(t, ctx, pool, fmt.Sprintf("account%d", i), "remote.example")
		relationID := mid.AID(base.Add(time.Duration(i) * time.Second))
		relationIDs = append(relationIDs, relationID)

		followeeID, followerID := alice.ID, account.ID
		followeeHost, followerHost := nullable(""), nullable("remote.example")
		if !followers {
			followeeID, followerID = account.ID, alice.ID
			followeeHost, followerHost = followerHost, followeeHost
		}

		if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtesttestCollectionOfFollows03,
			relationID, followeeID, followerID, followeeHost, followerHost); err != nil {
			t.Fatalf("write the follow relation: %v", err)
		}
	}

	collection := "followers"
	if !followers {
		collection = "following"
	}

	first := getFollowCollectionPage(t, service, alice.ID, followers, "/users/"+alice.ID+"/"+collection+"?page=true")
	if first.Next == "" {
		t.Fatal("the first page names no next page")
	}
	second := getFollowCollectionPage(t, service, alice.ID, followers, first.Next)

	if len(first.OrderedItems) != 10 {
		t.Errorf("the first page holds %d accounts, want 10", len(first.OrderedItems))
	}
	if len(second.OrderedItems) != 2 {
		t.Errorf("the second page holds %d accounts, want 2", len(second.OrderedItems))
	}
	if second.Next != "" {
		t.Errorf("the second page names a next page %q, want none", second.Next)
	}
	if want := "cursor=" + relationIDs[2]; !strings.Contains(first.Next, want) {
		t.Errorf("the next page is %q, want a cursor of %s", first.Next, relationIDs[2])
	}
}

// getFollowCollectionPage reads one page of one of the collections of the
// follow relations of the account.
func getFollowCollectionPage(t *testing.T, service *Service, userID string, followers bool, target string) collectionPage {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.SetPathValue("user", userID)
	recorder := httptest.NewRecorder()
	if followers {
		service.serveFollowers(recorder, request)
	} else {
		service.serveFollowing(recorder, request)
	}

	if recorder.Code != http.StatusOK {
		t.Fatalf("the page of the collection was answered with %d: %s", recorder.Code, recorder.Body.String())
	}

	var page collectionPage
	if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
		t.Fatalf("read the page of the collection: %v", err)
	}
	return page
}

// outboxItem is one activity of a page of the outbox.
type outboxItem struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Object struct {
		ID string `json:"id"`
	} `json:"object"`
}

// TestTheOutboxWalksForwardFromTheSinceIdentifier checks that a page that
// the caller asks for with an identifier alone holds the notes that follow
// the identifier, and not the newest notes of the account.
//
// A caller that syncs the outbox holds the identifier of the note that it
// read last and asks for the notes that follow it, so the page that answers
// the oldest notes after the identifier lets the caller walk forward. The
// page that answers the newest notes hands the caller the notes that it may
// hold over and over and skips the notes between them.
func TestTheOutboxWalksForwardFromTheSinceIdentifier(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{URL: "http://miuno.example", Host: "miuno.example"}
	service := New(Options{Pool: func() *db.Pool { return pool }, Config: cfg})

	if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier01); err != nil {
		t.Fatalf("turn the federation on: %v", err)
	}
	meta.Forget()
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier02); err != nil {
			t.Errorf("put the federation of the test instance back: %v", err)
		}
		meta.Forget()
	})

	alice := anAccount(t, ctx, pool, "outbox-alice", "")

	// The account holds one note more than a page, and the caller that
	// walks from the fifth note forward asks for the notes that follow it,
	// of which there is one more than a page: the oldest ones after the
	// identifier fill the page, and the newest one stays out of it.
	base := time.Now().Add(time.Hour)
	notes := make([]string, 0, 26)
	for i := 0; i < 26; i++ {
		id := mid.AID(base.Add(time.Duration(i) * time.Second))
		if _, err := pool.Exec(ctx, sqlFixturedocumentsdbtestTestTheOutboxWalksForwardFromTheSinceIdentifier03,
			id, alice.ID, fmt.Sprintf("note %d", i)); err != nil {
			t.Fatalf("write the note %d: %v", i, err)
		}
		notes = append(notes, id)
	}

	outboxPage := func(t *testing.T, target string) []string {
		t.Helper()

		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.SetPathValue("user", alice.ID)
		recorder := httptest.NewRecorder()
		service.serveOutbox(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("the page of the outbox was answered with %d: %s", recorder.Code, recorder.Body.String())
		}

		var page struct {
			OrderedItems []outboxItem `json:"orderedItems"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
			t.Fatalf("read the page of the outbox: %v", err)
		}

		ids := make([]string, 0, len(page.OrderedItems))
		for _, item := range page.OrderedItems {
			noteID := strings.TrimPrefix(item.Object.ID, cfg.URL+"/notes/")
			if noteID == item.Object.ID {
				t.Fatalf("the item of the outbox holds no note: %s", item.Object.ID)
			}
			ids = append(ids, noteID)
		}
		return ids
	}

	// The first page that the index names walks from the beginning, so it
	// holds the oldest notes of the account.
	ids := outboxPage(t, "/users/"+alice.ID+"/outbox?page=true&since_id=000000000000000000000000")
	if len(ids) != 20 {
		t.Fatalf("the first page holds %d notes, want 20", len(ids))
	}
	if ids[0] != notes[19] || ids[len(ids)-1] != notes[0] {
		t.Errorf("the first page walks from %s to %s, want from %s to %s",
			ids[0], ids[len(ids)-1], notes[19], notes[0])
	}

	// The page that follows the fifth note holds the oldest notes after it,
	// and the newest note of the account stays out of it.
	ids = outboxPage(t, "/users/"+alice.ID+"/outbox?page=true&since_id="+notes[4])
	if len(ids) != 20 {
		t.Fatalf("the page after the fifth note holds %d notes, want 20", len(ids))
	}
	if ids[0] != notes[24] || ids[len(ids)-1] != notes[5] {
		t.Errorf("the page after the fifth note walks from %s to %s, want from %s to %s",
			ids[0], ids[len(ids)-1], notes[24], notes[5])
	}
	if ids[0] == notes[25] {
		t.Errorf("the page after the fifth note holds the newest note %s", notes[25])
	}
}
