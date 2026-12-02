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
	"errors"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/server/api"
)

//go:embed testdata/sql/blog_delivery_db_test/retry.sql
var blogRetrySQL string

type blogFollowerStore struct{}

func TestBlogRelayTracksVisibilityChangesAndDeletion(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	if _, err := queries.RelayCreate(ctx, sqlc.RelayCreateParams{ID: "relay", Inbox: "https://relay.example/inbox", Status: sqlc.RelayStatusEnumAccepted}); err != nil {
		t.Fatal(err)
	}
	author := anAccount(t, ctx, pool, "relay-writer", "")
	blogs := blog.NewService(pool, queries, true)
	post, err := blogs.Create(ctx, author.ID, blog.CreateOptions{Title: "Title", Content: "<p>body</p>", Visibility: blog.VisibilityUnlisted})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blogs.Publish(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	queue := &blogDeliveryQueue{}
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: &config.Config{URL: "https://miuno.example", Host: "miuno.example"}})
	svc.SetDeps(&api.Deps{Blog: blogs, FederatedInstances: federatedinstance.NewService(pool, queries)})
	svc.deliverer = &activitypub.Deliverer{Manager: &activitypub.DeliverManagerService{Followers: blogFollowerStore{}, Queue: queue}}

	checkRelay := func(want ...string) {
		t.Helper()
		if processed, err := svc.processBlogEvent(ctx); err != nil || !processed {
			t.Fatalf("process event: processed=%v error=%v", processed, err)
		}
		var got []string
		for _, job := range queue.jobs {
			if job.To != "https://relay.example/inbox" {
				continue
			}
			var activity map[string]any
			if err := json.Unmarshal([]byte(job.Content), &activity); err != nil {
				t.Fatal(err)
			}
			got = append(got, activity["type"].(string))
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("relay activities = %v, want %v", got, want)
		}
		queue.jobs = nil
	}

	checkRelay() // An unlisted publication is not announced to relays.
	if _, err := blogs.Update(ctx, author.ID, post.ID, blog.UpdateOptions{Title: "Title", Content: "<p>body</p>", Visibility: blog.VisibilityPublic}); err != nil {
		t.Fatal(err)
	}
	checkRelay("Update", "Create")
	if _, err := blogs.Update(ctx, author.ID, post.ID, blog.UpdateOptions{Title: "Title", Content: "<p>body</p>", Visibility: blog.VisibilityUnlisted}); err != nil {
		t.Fatal(err)
	}
	checkRelay("Update")
	if err := blogs.Delete(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	checkRelay("Delete")
}

func (blogFollowerStore) FindFollowerInboxes(context.Context, string) ([]activitypub.FollowerInbox, error) {
	return []activitypub.FollowerInbox{{Inbox: "https://remote.example/inbox"}}, nil
}

func TestSuspendedAuthorDoesNotDeliverPendingBlogPublication(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	author := anAccount(t, ctx, pool, "suspended-writer", "")
	blogs := blog.NewService(pool, queries, true)
	post, err := blogs.Create(ctx, author.ID, blog.CreateOptions{Title: "Title", Content: "<p>body</p>"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blogs.Publish(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	if err := queries.UserSuspend(ctx, author.ID); err != nil {
		t.Fatal(err)
	}
	queue := &blogDeliveryQueue{}
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: &config.Config{URL: "https://miuno.example", Host: "miuno.example"}})
	svc.SetDeps(&api.Deps{Blog: blogs})
	svc.deliverer = &activitypub.Deliverer{Manager: &activitypub.DeliverManagerService{Followers: blogFollowerStore{}, Queue: queue}}
	if processed, err := svc.processBlogEvent(ctx); err != nil || !processed {
		t.Fatalf("process publication: processed=%v error=%v", processed, err)
	}
	if len(queue.jobs) != 0 {
		t.Fatal("queued a suspended author's article")
	}
}

func TestWithdrawnLargeArticleDoesNotQueueAnUnfetchableCreate(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	author := anAccount(t, ctx, pool, "large-writer", "")
	blogs := blog.NewService(pool, sqlc.New(pool), true)
	post, err := blogs.Create(ctx, author.ID, blog.CreateOptions{Title: "Large", Content: "<p>" + strings.Repeat("x", 65000) + "</p>"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blogs.Publish(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := blogs.Unpublish(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	queue := &blogDeliveryQueue{}
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: &config.Config{URL: "https://miuno.example", Host: "miuno.example"}})
	svc.SetDeps(&api.Deps{Blog: blogs})
	svc.deliverer = &activitypub.Deliverer{Manager: &activitypub.DeliverManagerService{Followers: blogFollowerStore{}, Queue: queue}}
	if processed, err := svc.processBlogEvent(ctx); err != nil || !processed {
		t.Fatalf("process obsolete create: %v, %v", processed, err)
	}
	if len(queue.jobs) != 0 {
		t.Fatal("queued a Create whose referenced article no longer exists")
	}
	if processed, err := svc.processBlogEvent(ctx); err != nil || !processed || len(queue.jobs) != 1 {
		t.Fatalf("process deletion: processed=%v error=%v jobs=%d", processed, err, len(queue.jobs))
	}
}

type blogDeliveryQueue struct {
	fail bool
	jobs []activitypub.DeliverJobData
}

func (q *blogDeliveryQueue) AddDelivery(ctx context.Context, job activitypub.DeliverJobData) error {
	return q.AddDeliveries(ctx, []activitypub.DeliverJobData{job})
}

func (q *blogDeliveryQueue) AddDeliveries(_ context.Context, jobs []activitypub.DeliverJobData) error {
	q.jobs = append(q.jobs, jobs...)
	if q.fail {
		return errors.New("queue unavailable")
	}
	return nil
}

func TestBlogFederationRetriesQueueFailures(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	author := anAccount(t, ctx, pool, "blog-writer", "")
	blogs := blog.NewService(pool, sqlc.New(pool), true)
	post, err := blogs.Create(ctx, author.ID, blog.CreateOptions{Title: "Title", Content: "<p>body</p>"})
	if err != nil {
		t.Fatal(err)
	}
	post, err = blogs.Publish(ctx, author.ID, post.ID)
	if err != nil {
		t.Fatal(err)
	}
	queue := &blogDeliveryQueue{fail: true}
	svc := New(Options{Pool: func() *db.Pool { return pool }, Config: &config.Config{URL: "https://miuno.example", Host: "miuno.example"}})
	svc.SetDeps(&api.Deps{Blog: blogs})
	svc.deliverer = &activitypub.Deliverer{Manager: &activitypub.DeliverManagerService{Followers: blogFollowerStore{}, Queue: queue}}

	if _, err := svc.processBlogEvent(ctx); err == nil {
		t.Fatal("a queue failure was not reported")
	}
	other, err := blogs.Create(ctx, author.ID, blog.CreateOptions{Title: "Another", Content: "<p>body</p>"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blogs.Publish(ctx, author.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	queue.fail = false
	if processed, err := svc.processBlogEvent(ctx); err != nil || !processed {
		t.Fatalf("unrelated event was blocked: processed=%v error=%v", processed, err)
	}
	if _, err := pool.Exec(ctx, blogRetrySQL); err != nil {
		t.Fatal(err)
	}
	if processed, err := svc.processBlogEvent(ctx); err != nil || !processed {
		t.Fatalf("retry: processed=%v error=%v", processed, err)
	}
	if processed, err := svc.processBlogEvent(ctx); err != nil || processed {
		t.Fatalf("successful event was not acknowledged: processed=%v error=%v", processed, err)
	}
	if len(queue.jobs) != 3 {
		t.Fatalf("attempts = %d, want 3", len(queue.jobs))
	}
	var first, second map[string]any
	if err := json.Unmarshal([]byte(queue.jobs[0].Content), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(queue.jobs[2].Content), &second); err != nil {
		t.Fatal(err)
	}
	object, _ := second["object"].(map[string]any)
	if first["id"] == nil || first["id"] != second["id"] || second["type"] != "Create" ||
		object["type"] != "Article" || object["name"] != "Title" || queue.jobs[2].To != "https://remote.example/inbox" {
		t.Fatalf("unexpected retry activity: first=%v second=%v", first, second)
	}
	if _, err := blogs.Unpublish(ctx, author.ID, post.ID); err != nil {
		t.Fatal(err)
	}
	if processed, err := svc.processBlogEvent(ctx); err != nil || !processed {
		t.Fatalf("withdrawal: processed=%v error=%v", processed, err)
	}
	var deletion map[string]any
	if err := json.Unmarshal([]byte(queue.jobs[len(queue.jobs)-1].Content), &deletion); err != nil {
		t.Fatal(err)
	}
	tombstone, _ := deletion["object"].(map[string]any)
	if deletion["type"] != "Delete" || tombstone["id"] != object["id"] || tombstone["formerType"] != "Article" {
		t.Fatalf("unexpected withdrawal: %v", deletion)
	}
}
