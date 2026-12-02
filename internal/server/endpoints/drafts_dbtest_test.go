//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/draft"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/schedulqueue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
)

//go:embed testdata/sql/drafts_dbtest_test/TestComposerDraftAndScheduledPost-01.sql
var sqlFixturedraftsdbtesttestTestComposerDraftAndScheduledPost01 string

//go:embed testdata/sql/drafts_dbtest_test/TestComposerDraftAndScheduledPost-02.sql
var sqlFixturedraftsdbtesttestTestComposerDraftAndScheduledPost02 string

//go:embed testdata/sql/drafts_dbtest_test/TestComposerDraftAndScheduledPost-03.sql
var sqlFixturedraftsdbtesttestTestComposerDraftAndScheduledPost03 string

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

type draftQueue struct {
	queue.Backend
	job   *queue.Job
	delay time.Duration
}

func (q *draftQueue) Jobs(context.Context, string, []queue.State, int) ([]*queue.Job, error) {
	return nil, nil
}

func (q *draftQueue) Add(_ context.Context, name, jobName string, data any, opts queue.Options) (*queue.Job, error) {
	raw, err := queue.MarshalData(data)
	if err != nil {
		return nil, err
	}
	q.job = &queue.Job{ID: "1", Name: jobName, Data: raw}
	q.delay = opts.Delay
	return q.job, nil
}

func TestComposerDraftAndScheduledPost(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	cfg := &config.Config{}
	authorID := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedraftsdbtesttestTestComposerDraftAndScheduledPost01, authorID); err != nil {
		t.Fatal(err)
	}
	jobs := &draftQueue{}
	drafts := draft.NewService(pool, queries, cfg, note.NewService(pool, queries, cfg), draft.WithQueue(jobs))
	req := &api.Request{User: &api.User{ID: authorID}, Deps: &api.Deps{Users: user.NewService(pool, queries, cfg), Drafts: drafts}}
	params := func() api.Params {
		return api.Params{"text": "example", "cw": nil, "hashtag": nil, "visibility": "public", "localOnly": false, "reactionAcceptance": nil, "replyId": nil, "renoteId": nil, "channelId": nil, "fileIds": []any{}, "visibleUserIds": []any{}, "poll": nil, "scheduledAt": nil, "isActuallyScheduled": false}
	}
	req.Params = params()
	if err := api.ValidateParams("notes/drafts/create", req.Params); err != nil {
		t.Fatalf("validate draft: %v", err)
	}
	result, err := notesDraftsCreate(ctx, req)
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	id := result.(map[string]any)["createdDraft"].(map[string]any)["id"].(string)
	req.Params = params()
	req.Params["draftId"] = id
	req.Params["text"] = "edited"
	if err := api.ValidateParams("notes/drafts/update", req.Params); err != nil {
		t.Fatalf("validate update: %v", err)
	}
	if _, err := notesDraftsUpdate(ctx, req); err != nil {
		t.Fatalf("update draft: %v", err)
	}
	var text string
	if err := pool.QueryRow(ctx, sqlFixturedraftsdbtesttestTestComposerDraftAndScheduledPost02, id).Scan(&text); err != nil || text != "edited" {
		t.Fatalf("saved draft text %q: %v", text, err)
	}
	req.Params = params()
	req.Params["scheduledAt"] = float64(time.Now().Add(time.Hour).UnixMilli())
	req.Params["isActuallyScheduled"] = true
	if err := api.ValidateParams("notes/drafts/create", req.Params); err != nil {
		t.Fatalf("validate scheduled post: %v", err)
	}
	if _, err := notesDraftsCreate(ctx, req); err != nil {
		t.Fatalf("schedule post: %v", err)
	}
	if jobs.job == nil || jobs.delay <= 0 {
		t.Fatalf("scheduled post did not enter delayed queue: %+v", jobs)
	}
	worker := &schedulqueue.Processor{Publish: drafts.Publish}
	if _, err := worker.Handle(ctx, jobs.job); err != nil {
		t.Fatalf("publish scheduled post: %v", err)
	}
	var published int
	if err := pool.QueryRow(ctx, sqlFixturedraftsdbtesttestTestComposerDraftAndScheduledPost03, authorID).Scan(&published); err != nil || published != 1 {
		t.Fatalf("published %d notes: %v", published, err)
	}
}
