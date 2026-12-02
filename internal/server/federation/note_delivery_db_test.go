//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/server/api"
)

func TestNoteFederationRetriesCommittedChangesInOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	q := sqlc.New(pool)
	cfg := &config.Config{URL: "https://miuno.example", Host: "miuno.example"}
	author := anAccount(t, ctx, pool, "note-writer", "")
	offline := errors.New("queue unavailable")
	deliveries := &noteDeliveryTestQueue{err: offline}
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: cfg})
	svc.SetDeps(&api.Deps{FederatedInstances: federatedinstance.NewService(pool, q)})
	svc.deliverer = &activitypub.Deliverer{Manager: &activitypub.DeliverManagerService{Followers: blogFollowerStore{}, Queue: deliveries}}
	notes := note.NewService(pool, q, cfg, note.WithDeliverer(svc))

	body := "A durable note"
	created, err := notes.Create(ctx, author, note.CreateOptions{Text: &body})
	if err != nil {
		t.Fatal(err)
	}
	if calls := deliveries.calls; calls != 0 {
		t.Fatalf("note %s tried to enqueue directly during creation: %d calls", created.ID, calls)
	}

	if processed, err := svc.processNoteDeliveries(ctx); !processed || !errors.Is(err, offline) {
		t.Fatalf("queue unavailable: processed=%v, err=%v", processed, err)
	}
	if _, err := notes.FindByID(ctx, created.ID); err != nil {
		t.Fatalf("the note did not commit: %v", err)
	}

	edited := "An edited note"
	if err := notes.Edit(ctx, author, created, note.EditOptions{Text: &edited}); err != nil {
		t.Fatal(err)
	}
	if err := notes.Delete(ctx, created, false); err != nil {
		t.Fatal(err)
	}
	local, err := notes.Create(ctx, author, note.CreateOptions{Text: &body, LocalOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := notes.Delete(ctx, local, false); err != nil {
		t.Fatal(err)
	}
	quiet, err := notes.Create(ctx, author, note.CreateOptions{Text: &body})
	if err != nil {
		t.Fatal(err)
	}
	if err := notes.Delete(ctx, quiet, true); err != nil {
		t.Fatal(err)
	}

	// A fresh worker can still see the durable events. The first note's
	// Update and Delete must stay behind its failed Create during backoff.
	restarted := New(Options{Pool: func() *db.Pool { return pool }, Config: cfg})
	restarted.SetDeps(svc.deps)
	restarted.deliverer = svc.deliverer
	deliveries.err = nil
	if processed, err := restarted.processNoteDeliveries(ctx); !processed || err != nil {
		t.Fatalf("process another note during backoff: processed=%v, err=%v", processed, err)
	}
	if processed, err := restarted.processNoteDeliveries(ctx); processed || err != nil {
		t.Fatalf("later mutations passed the failed Create: processed=%v, err=%v", processed, err)
	}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for len(deliveries.jobs) < 4 {
		if _, err := restarted.processNoteDeliveries(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out with %d deliveries", len(deliveries.jobs))
		case <-tick.C:
		}
	}
	if processed, err := restarted.processNoteDeliveries(ctx); processed || err != nil {
		t.Fatalf("unexpected extra event: processed=%v, err=%v", processed, err)
	}
	noteURL := cfg.URL + "/notes/" + created.ID
	for i, want := range []struct{ kind, id, text string }{
		{"Create", cfg.URL + "/notes/" + quiet.ID, body},
		{"Create", noteURL, body},
		{"Update", noteURL, edited},
		{"Delete", noteURL, ""},
	} {
		var activity struct {
			Type   string
			Object struct {
				ID      string
				Content string
			}
		}
		if err := json.Unmarshal([]byte(deliveries.jobs[i].Content), &activity); err != nil {
			t.Fatal(err)
		}
		if activity.Type != want.kind || activity.Object.ID != want.id || activity.Object.Content != want.text {
			t.Fatalf("delivery %d: %+v, want %+v", i, activity, want)
		}
	}
}

type noteDeliveryTestQueue struct {
	err   error
	calls int
	jobs  []activitypub.DeliverJobData
}

func (q *noteDeliveryTestQueue) AddDelivery(ctx context.Context, job activitypub.DeliverJobData) error {
	return q.AddDeliveries(ctx, []activitypub.DeliverJobData{job})
}

func (q *noteDeliveryTestQueue) AddDeliveries(_ context.Context, jobs []activitypub.DeliverJobData) error {
	q.calls++
	if q.err != nil {
		return q.err
	}
	q.jobs = append(q.jobs, jobs...)
	return nil
}
