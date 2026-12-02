//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package draft_test

import (
	"context"
	_ "embed"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/draft"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/draft_dbtest_test/anAccount-01.sql
var sqlFixturedraftdbtesttestanAccount01 string

//go:embed testdata/sql/draft_dbtest_test/aChannel-01.sql
var sqlFixturedraftdbtesttestaChannel01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// fakeBackend is a storage of the jobs of the queues that holds its jobs in
// a map and hands them out to the callers that look at them.
type fakeBackend struct {
	jobs map[string]*queue.Job
	next int
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{jobs: map[string]*queue.Job{}}
}

func (b *fakeBackend) Add(_ context.Context, _ string, name string, _ any, _ queue.Options) (*queue.Job, error) {
	b.next++
	id := strconv.Itoa(b.next)
	job := &queue.Job{ID: id, Name: name, State: queue.StateWaiting}
	b.jobs[id] = job
	return job, nil
}

func (b *fakeBackend) Take(_ context.Context, _ string) (*queue.Job, error) {
	return nil, queue.ErrNotFound
}

func (b *fakeBackend) Done(_ context.Context, _ string, _ *queue.Job, _ string) error {
	return nil
}

func (b *fakeBackend) Fail(_ context.Context, _ string, _ *queue.Job, _ string, _ bool) (bool, error) {
	return false, nil
}

func (b *fakeBackend) Counts(_ context.Context, _ string) (queue.Counts, error) {
	return queue.Counts{}, nil
}

func (b *fakeBackend) Jobs(_ context.Context, _ string, _ []queue.State, _ int) ([]*queue.Job, error) {
	out := []*queue.Job{}
	for _, job := range b.jobs {
		out = append(out, job)
	}
	return out, nil
}

func (b *fakeBackend) Job(_ context.Context, _ string, jobID string) (*queue.Job, error) {
	return b.jobs[jobID], nil
}

func (b *fakeBackend) Remove(_ context.Context, _ string, jobID string) error {
	delete(b.jobs, jobID)
	return nil
}

func (b *fakeBackend) Clear(_ context.Context, _ string, _ []queue.State) error {
	b.jobs = map[string]*queue.Job{}
	return nil
}

func (b *fakeBackend) PromoteJobs(_ context.Context, _ string) error {
	return nil
}

func (b *fakeBackend) Close() error {
	return nil
}

// names returns the names of the drafts whose publication waits in the queue.
func (b *fakeBackend) names() []string {
	out := []string{}
	for _, job := range b.jobs {
		out = append(out, job.Name)
	}
	return out
}

// ids returns the identifiers of the jobs that wait in the queue.
//
// The identifier of a job is what tells the publication of a draft that was
// put into the queue again from the one that was there before: the name of
// the job is the identifier of the draft in both of them.
func (b *fakeBackend) ids() []string {
	out := []string{}
	for id := range b.jobs {
		out = append(out, id)
	}
	return out
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedraftdbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}

	return &sqlc.User{ID: id, Username: name}
}

// TestThePublicationOfAScheduledDraftWaitsInTheQueue holds that a draft that
// is scheduled waits in the queue of the scheduled notes.
//
// The upstream backend puts the publication of a scheduled note into the queue
// of the scheduled notes when the draft is written down, and it puts it into
// the queue again when the draft is changed, and it takes it away when the
// draft is deleted. A draft that is changed and stays without a publication
// is a note that is never sent.
func TestThePublicationOfAScheduledDraftWaitsInTheQueue(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	backend := newFakeBackend()

	notes := note.NewService(pool, queries, &config.Config{})
	drafts := draft.NewService(pool, queries, &config.Config{}, notes, draft.WithQueue(backend))

	me := anAccount(t, ctx, pool, "scheduler")

	moment := time.Now().Add(time.Hour)
	text := "a note that waits for its moment"
	created, err := drafts.Create(ctx, me, draft.Options{
		Text:                draft.Some(&text),
		ScheduledAt:         draft.Some(&moment),
		IsActuallyScheduled: draft.Some(true),
	})
	if err != nil {
		t.Fatalf("write the scheduled draft down: %v", err)
	}

	if names := backend.names(); len(names) != 1 || names[0] != created.ID {
		t.Fatalf("the queue holds %v, and it holds the publication of the draft alone", names)
	}
	before := backend.ids()

	// The draft is changed for another moment: the publication that waits
	// for the draft is taken away and a new one is put into the queue.
	later := moment.Add(time.Hour)
	if _, err := drafts.Update(ctx, me, created.ID, draft.Options{
		ScheduledAt: draft.Some(&later),
	}); err != nil {
		t.Fatalf("change the scheduled draft: %v", err)
	}

	after := backend.ids()
	if len(after) != 1 || len(before) != 1 || after[0] == before[0] {
		t.Fatalf("the queue holds the jobs %v, and it holds the new publication of the changed draft alone", after)
	}

	// The draft is deleted: the publication that waits for it is taken away.
	if err := drafts.Delete(ctx, me, created.ID); err != nil {
		t.Fatalf("take the scheduled draft away: %v", err)
	}

	if names := backend.names(); len(names) != 0 {
		t.Fatalf("the queue holds %v, and it holds no publication", names)
	}
}

// aChannel writes a channel down and answers with it.
func aChannel(t *testing.T, ctx context.Context, pool *db.Pool, owner *sqlc.User, name string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedraftdbtesttestaChannel01, id, name, owner.ID); err != nil {
		t.Fatalf("write the channel %s: %v", name, err)
	}
	return id
}

// ptr answers with the address of a value.
func ptr[T any](value T) *T {
	return &value
}
