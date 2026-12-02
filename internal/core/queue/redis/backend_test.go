/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package redis_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/core/queue"
	redisqueue "github.com/PaloMiku/miuno/internal/core/queue/redis"
)

// TestAPausedQueueDoesNotSpinOnTheStorage checks that the workers of a queue
// that an operator stopped ask the storage for the state of the queue at the
// pace of a poll rather than in a loop.
//
// The delivery queue runs a hundred and twenty-eight workers, and a paused
// queue handed no job to any of them: a wait of none turned every one of them
// into a loop of the command that reads the mark of the pause.
func TestAPausedQueueDoesNotSpinOnTheStorage(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	prefix := fmt.Sprintf("miuno-test-paused-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(context.Background(), 0, prefix+"*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = client.Del(context.Background(), iter.Val()).Err()
		}
	})

	if _, err := backend.Add(ctx, "paused", "job", map[string]any{"n": 1}, queue.Options{}); err != nil {
		t.Fatalf("put the job into the queue: %v", err)
	}
	if err := backend.Pause(ctx, "paused"); err != nil {
		t.Fatalf("stop the queue: %v", err)
	}

	before := commandCalls(t, client, "exists")

	taken := make(chan *queue.Job, 1)
	go func() {
		job, err := backend.Take(ctx, "paused")
		if err != nil {
			taken <- nil
			return
		}
		taken <- job
	}()

	time.Sleep(300 * time.Millisecond)

	after := commandCalls(t, client, "exists")
	if after-before > 8 {
		t.Fatalf("the workers of the paused queue asked for the mark %d times in 300ms, want no more than the polls", after-before)
	}

	if err := backend.Resume(ctx, "paused"); err != nil {
		t.Fatalf("start the queue: %v", err)
	}

	select {
	case job := <-taken:
		if job == nil {
			t.Fatal("the queue handed no job out after it was started again")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the queue handed no job out after it was started again")
	}
}

// A worker can lose the reply to an atomic claim after Redis accepted it.
// The claim must remain recoverable even if the worker never saw the payload.
func TestAClaimWhoseReplyWasLostCanBeRecovered(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	t.Cleanup(func() { _ = client.Close() })
	prefix := fmt.Sprintf("miuno-test-claim-reply-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	failing := redisqueue.NewWithClient(&lostClaimReply{Client: client}, prefix)
	t.Cleanup(func() { _ = backend.Clear(context.Background(), "deliver", nil) })
	job, err := backend.Add(ctx, "deliver", "example.com", map[string]int{"n": 1}, queue.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := failing.Take(ctx, "deliver"); !errors.Is(err, errLostReply) {
		t.Fatalf("take: %v", err)
	}
	counts, err := backend.Counts(ctx, "deliver")
	if err != nil || counts.Active != 1 || counts.Waiting != 0 {
		t.Fatalf("the failed claim left unexpected counts: %+v, %v", counts, err)
	}
	key := prefix + ":queue:deliver:deliver:" + job.ID
	if err := client.HSet(ctx, key, "hb", time.Now().Add(-10*time.Minute).UnixMilli()).Err(); err != nil {
		t.Fatal(err)
	}
	if result, err := backend.ReclaimOrphans(ctx); err != nil || result.Requeued != 1 {
		t.Fatalf("reclaim the lost claim: %+v, %v", result, err)
	}
	recovered, err := backend.Take(ctx, "deliver")
	if err != nil || recovered.ID != job.ID {
		t.Fatalf("take the recovered claim: %+v, %v", recovered, err)
	}
}

var errLostReply = errors.New("the claim response was lost")

type lostClaimReply struct {
	*goredis.Client
}

func (f *lostClaimReply) Eval(ctx context.Context, script string, keys []string, args ...interface{}) *goredis.Cmd {
	return loseReply(f.Client.Eval(ctx, script, keys, args...))
}

func (f *lostClaimReply) EvalSha(ctx context.Context, sha string, keys []string, args ...interface{}) *goredis.Cmd {
	return loseReply(f.Client.EvalSha(ctx, sha, keys, args...))
}

func loseReply(cmd *goredis.Cmd) *goredis.Cmd {
	if cmd.Err() == nil {
		cmd.SetErr(errLostReply)
	}
	return cmd
}

// TestAJobThatKeepsStoppingTheProcessIsGivenUp checks that the jobs a process
// left behind are taken back, and that a job that came back more often than
// the queue allows is given up rather than tried on every start.
//
// A job that takes the process with it leaves no sign of the attempts it was
// made, so a reclaim that counted none of them would try the job on every
// start of the instance, forever.
func TestAJobThatKeepsStoppingTheProcessIsGivenUp(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	ctx := context.Background()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	prefix := fmt.Sprintf("miuno-test-reclaim-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(context.Background(), 0, prefix+"*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = client.Del(context.Background(), iter.Val()).Err()
		}
	})

	job, err := backend.Add(ctx, "deliver", "example.com", map[string]any{"n": 1}, queue.Options{Attempts: 12})
	if err != nil {
		t.Fatalf("put the job into the queue: %v", err)
	}

	// The process takes the job and stops before it finishes it.
	if _, err := backend.Take(ctx, "deliver"); err != nil {
		t.Fatalf("take the job: %v", err)
	}
	jobKey := prefix + ":queue:deliver:deliver:" + job.ID
	quiet := time.Now().Add(-10 * time.Minute).UnixMilli()
	if err := client.HSet(ctx, jobKey, "hb", quiet).Err(); err != nil {
		t.Fatal(err)
	}

	result, err := backend.ReclaimOrphans(ctx)
	if err != nil {
		t.Fatalf("take the jobs of the process that stopped back: %v", err)
	}
	if result.Requeued != 1 || result.Abandoned != 0 {
		t.Fatalf("the reclaim put %d jobs back and gave %d up, want 1 and 0", result.Requeued, result.Abandoned)
	}

	// The second start of the process stops on the same job.
	if _, err := backend.Take(ctx, "deliver"); err != nil {
		t.Fatalf("take the job again: %v", err)
	}
	if err := client.HSet(ctx, jobKey, "hb", quiet).Err(); err != nil {
		t.Fatal(err)
	}

	result, err = backend.ReclaimOrphans(ctx)
	if err != nil {
		t.Fatalf("take the jobs of the process that stopped back: %v", err)
	}
	if result.Requeued != 0 || result.Abandoned != 1 {
		t.Fatalf("the reclaim put %d jobs back and gave %d up, want 0 and 1", result.Requeued, result.Abandoned)
	}

	found, err := backend.Job(ctx, "deliver", job.ID)
	if err != nil {
		t.Fatalf("read the job: %v", err)
	}
	if found == nil {
		t.Fatal("the job that was given up is gone")
	}
	if found.State != queue.StateFailed {
		t.Fatalf("the job is in the state %q, want the dead letter of the queue", found.State)
	}
	if found.FailedReason != "job stalled more than allowable limit" {
		t.Fatalf("the job was given up for %q, want the reason of a stalled job", found.FailedReason)
	}
}

func TestAnotherQueueHostCannotReclaimOrFinishAnOwnedJob(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	t.Cleanup(func() { _ = client.Close() })
	prefix := fmt.Sprintf("miuno-test-ownership-%d", time.Now().UnixNano())
	a := redisqueue.NewWithClient(client, prefix)
	b := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() { _ = a.Clear(context.Background(), "deliver", nil) })
	if _, err := a.Add(ctx, "deliver", "example.com", "payload", queue.Options{}); err != nil {
		t.Fatal(err)
	}
	first, err := a.Take(ctx, "deliver")
	if err != nil {
		t.Fatal(err)
	}
	reclaimed, err := b.ReclaimOrphans(ctx)
	if err != nil || reclaimed.Requeued != 0 {
		t.Fatalf("startup took a live job: %+v, %v", reclaimed, err)
	}
	jobKey := prefix + ":queue:deliver:deliver:" + first.ID
	if err := client.HSet(ctx, jobKey, "hb", time.Now().Add(-10*time.Minute).UnixMilli()).Err(); err != nil {
		t.Fatal(err)
	}
	reclaimed, err = b.ReclaimOrphans(ctx)
	if err != nil || reclaimed.Requeued != 1 {
		t.Fatalf("startup failed to reclaim a stale job: %+v, %v", reclaimed, err)
	}
	second, err := b.Take(ctx, "deliver")
	if err != nil || second.ID != first.ID {
		t.Fatalf("take reclaimed job: %+v, %v", second, err)
	}
	if err := a.KeepLease(ctx, "deliver", first); !errors.Is(err, queue.ErrLeaseLost) {
		t.Fatalf("the first worker renewed the second worker's job: %v", err)
	}
	if err := a.Done(ctx, "deliver", first, "stale result"); !errors.Is(err, queue.ErrLeaseLost) {
		t.Fatal("the first worker finished the second worker's job")
	}
	if _, err := a.Fail(ctx, "deliver", first, "stale failure", true); !errors.Is(err, queue.ErrLeaseLost) {
		t.Fatal("the first worker failed the second worker's job")
	}
	if err := b.Done(ctx, "deliver", second, "current result"); err != nil {
		t.Fatal(err)
	}
	finished, err := b.Job(ctx, "deliver", second.ID)
	if err != nil || finished == nil || finished.ReturnValue != "current result" || finished.State != queue.StateCompleted {
		t.Fatalf("unexpected job after completion: %+v, %v", finished, err)
	}
}

// TestAJobWhoseWorkerStoppedIsTakenBackWhileTheProcessRuns checks that a job
// whose worker stopped is taken back by the sweep of the running process, and
// that the job of a worker that is still there is left alone.
//
// The reclaim of the start of the instance takes back the jobs of the process
// that ran before, and a process that runs for weeks never starts again: a
// job that a worker left behind waits for as long as the process runs unless
// the sweep takes it back.
func TestAJobWhoseWorkerStoppedIsTakenBackWhileTheProcessRuns(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	ctx := context.Background()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	prefix := fmt.Sprintf("miuno-test-sweep-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(context.Background(), 0, prefix+"*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = client.Del(context.Background(), iter.Val()).Err()
		}
	})

	job, err := backend.Add(ctx, "deliver", "example.com", map[string]any{"n": 1}, queue.Options{Attempts: 12})
	if err != nil {
		t.Fatalf("put the job into the queue: %v", err)
	}
	if _, err := backend.Take(ctx, "deliver"); err != nil {
		t.Fatalf("take the job: %v", err)
	}

	// The worker of the job is still there, so the sweep leaves the job in
	// its hands.
	result, err := backend.ReclaimStalled(ctx, time.Hour)
	if err != nil {
		t.Fatalf("sweep the jobs of the workers: %v", err)
	}
	if result.Requeued != 0 || result.Abandoned != 0 {
		t.Fatalf("the sweep took %d jobs back and gave %d up, want 0 and 0", result.Requeued, result.Abandoned)
	}

	// The worker stopped saying that it is alive ten minutes ago.
	jobKey := prefix + ":queue:deliver:deliver:" + job.ID
	quiet := time.Now().Add(-10 * time.Minute).UnixMilli()
	if err := client.HSet(ctx, jobKey, "hb", quiet).Err(); err != nil {
		t.Fatalf("write the moment the worker spoke: %v", err)
	}

	result, err = backend.ReclaimStalled(ctx, 2*time.Minute)
	if err != nil {
		t.Fatalf("sweep the jobs of the workers: %v", err)
	}
	if result.Requeued != 1 || result.Abandoned != 0 {
		t.Fatalf("the sweep took %d jobs back and gave %d up, want 1 and 0", result.Requeued, result.Abandoned)
	}

	taken, err := backend.Take(ctx, "deliver")
	if err != nil {
		t.Fatalf("take the job again: %v", err)
	}
	if taken.ID != job.ID {
		t.Fatalf("the queue handed the job %s out, want %s", taken.ID, job.ID)
	}

	// A job that a worker of an older build took names no moment of a worker,
	// and it is taken back once the moment it was taken is old enough.
	legacy, err := backend.Add(ctx, "deliver", "example.com", map[string]any{"n": 2}, queue.Options{Attempts: 12})
	if err != nil {
		t.Fatalf("put the second job into the queue: %v", err)
	}
	if _, err := backend.Take(ctx, "deliver"); err != nil {
		t.Fatalf("take the second job: %v", err)
	}

	legacyKey := prefix + ":queue:deliver:deliver:" + legacy.ID
	if err := client.HDel(ctx, legacyKey, "hb").Err(); err != nil {
		t.Fatalf("take the moment the worker spoke off the job: %v", err)
	}
	if err := client.HSet(ctx, legacyKey, "processedOn", quiet).Err(); err != nil {
		t.Fatalf("write the moment the job was taken: %v", err)
	}

	result, err = backend.ReclaimStalled(ctx, 2*time.Minute)
	if err != nil {
		t.Fatalf("sweep the jobs of the workers: %v", err)
	}
	if result.Requeued != 1 || result.Abandoned != 0 {
		t.Fatalf("the sweep took %d jobs back and gave %d up, want 1 and 0", result.Requeued, result.Abandoned)
	}
}

// TestTheJobsThatComeDueAreTakenOnce checks that the polls of the workers
// that run at once move a job that came due into the waiting list once.
//
// The polls move the delayed jobs that came due before they wait for one, so
// a poll that reads the set of the delayed jobs and moves what it read puts
// the job of another poll into the waiting list a second time: the two places
// of it are two takes of the same job, and two deliveries of the same
// activity.
func TestTheJobsThatComeDueAreTakenOnce(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	prefix := fmt.Sprintf("miuno-test-promote-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(context.Background(), 0, prefix+"*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = client.Del(context.Background(), iter.Val()).Err()
		}
	})

	const jobs = 40
	for i := 0; i < jobs; i++ {
		if _, err := backend.Add(ctx, "deliver", "example.com", map[string]any{"n": i}, queue.Options{
			Delay: time.Millisecond,
		}); err != nil {
			t.Fatalf("put the job %d into the queue: %v", i, err)
		}
	}

	time.Sleep(20 * time.Millisecond)

	const takers = 24
	taken := make(chan *queue.Job, takers)

	// The polls start together, so that the reads of the set of the delayed
	// jobs of the polls that run at once fall between one another rather
	// than one after the other.
	start := make(chan struct{})
	for i := 0; i < takers; i++ {
		go func() {
			<-start

			takeCtx, takeCancel := context.WithTimeout(ctx, 2*time.Second)
			defer takeCancel()

			job, err := backend.Take(takeCtx, "deliver")
			if err != nil {
				taken <- nil
				return
			}
			taken <- job
		}()
	}
	close(start)

	seen := map[string]bool{}
	takenJobs := 0
	for i := 0; i < takers; i++ {
		job := <-taken
		if job == nil {
			continue
		}
		if seen[job.ID] {
			t.Fatalf("the job %s was taken twice", job.ID)
		}
		seen[job.ID] = true
		takenJobs++
	}

	waiting, err := client.LLen(ctx, prefix+":queue:deliver:deliver:wait").Result()
	if err != nil {
		t.Fatalf("read the waiting list of the queue: %v", err)
	}
	if want := int64(jobs - takenJobs); waiting != want {
		t.Fatalf("the waiting list holds %d jobs after %d of the %d jobs were taken, want %d: a job that came due was put into the list more than once", waiting, takenJobs, jobs, want)
	}
}

// TestTheJobsThatArePromotedWaitInTheQueueOnce checks that a promotion moves
// the delayed jobs into the waiting list once.
//
// The operator who makes the jobs wait no longer asks while the polls of the
// workers promote the jobs that came due, and a job that is put into the
// waiting list twice is a job that is taken twice and delivered twice.
func TestTheJobsThatArePromotedWaitInTheQueueOnce(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	ctx := context.Background()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	prefix := fmt.Sprintf("miuno-test-promote-all-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(context.Background(), 0, prefix+"*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = client.Del(context.Background(), iter.Val()).Err()
		}
	})

	const jobs = 3
	for i := 0; i < jobs; i++ {
		if _, err := backend.Add(ctx, "deliver", "example.com", map[string]any{"n": i}, queue.Options{
			Delay: time.Hour,
		}); err != nil {
			t.Fatalf("put the job %d into the queue: %v", i, err)
		}
	}

	if err := backend.PromoteJobs(ctx, "deliver"); err != nil {
		t.Fatalf("promote the jobs of the queue: %v", err)
	}

	waiting, err := client.LLen(ctx, prefix+":queue:deliver:deliver:wait").Result()
	if err != nil {
		t.Fatalf("read the waiting list of the queue: %v", err)
	}
	if waiting != jobs {
		t.Fatalf("the waiting list holds %d jobs, want the %d jobs that were delayed", waiting, jobs)
	}

	delayed, err := client.ZCard(ctx, prefix+":queue:deliver:deliver:delayed").Result()
	if err != nil {
		t.Fatalf("read the set of the delayed jobs: %v", err)
	}
	if delayed != 0 {
		t.Fatalf("the set of the delayed jobs holds %d jobs, want none", delayed)
	}
}

// TestTheJobOfTheDeadLetterIsPutBackOnce checks that an operator who puts a
// job of the dead letter back into its queue moves it once, and that a job
// the dead letter does not hold is answered with the error that says so.
func TestTheJobOfTheDeadLetterIsPutBackOnce(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	ctx := context.Background()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	prefix := fmt.Sprintf("miuno-test-requeue-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(context.Background(), 0, prefix+"*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = client.Del(context.Background(), iter.Val()).Err()
		}
	})

	job, err := backend.Add(ctx, "deliver", "example.com", map[string]any{"n": 1}, queue.Options{Attempts: 1})
	if err != nil {
		t.Fatalf("put the job into the queue: %v", err)
	}
	taken, err := backend.Take(ctx, "deliver")
	if err != nil {
		t.Fatalf("take the job: %v", err)
	}
	if retry, err := backend.Fail(ctx, "deliver", taken, "the other instance refused it", true); err != nil {
		t.Fatalf("record the failure of the job: %v", err)
	} else if retry {
		t.Fatal("the job that used up its attempts waits for another one")
	}

	if err := backend.RequeueFailed(ctx, "deliver", job.ID); err != nil {
		t.Fatalf("put the job of the dead letter back: %v", err)
	}

	waiting, err := client.LLen(ctx, prefix+":queue:deliver:deliver:wait").Result()
	if err != nil {
		t.Fatalf("read the waiting list of the queue: %v", err)
	}
	if waiting != 1 {
		t.Fatalf("the waiting list holds %d jobs, want the job that was put back", waiting)
	}

	failed, err := client.ZCard(ctx, prefix+":queue:deliver:deliver:failed").Result()
	if err != nil {
		t.Fatalf("read the dead letter of the queue: %v", err)
	}
	if failed != 0 {
		t.Fatalf("the dead letter holds %d jobs, want none", failed)
	}

	reason, err := client.HGet(ctx, prefix+":queue:deliver:deliver:"+job.ID, "failedReason").Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		t.Fatalf("read the reason of the failure: %v", err)
	}
	if reason != "" {
		t.Fatalf("the job that was put back names the reason %q of a failure, want none", reason)
	}

	if err := backend.RequeueFailed(ctx, "deliver", job.ID); !errors.Is(err, queue.ErrNotFound) {
		t.Fatalf("the job that is not in the dead letter was answered with %v, want the error that says there is no such job", err)
	}
}

// commandCalls returns the number of the calls of a command that the storage
// made since it started.
func commandCalls(t *testing.T, client *goredis.Client, name string) int64 {
	t.Helper()

	info, err := client.Info(context.Background(), "commandstats").Result()
	if err != nil {
		t.Fatalf("read the statistics of the commands: %v", err)
	}

	needle := "cmdstat_" + name + ":"
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, needle) {
			continue
		}
		_, after, found := strings.Cut(line, "calls=")
		if !found {
			continue
		}
		text, _, _ := strings.Cut(after, ",")
		calls, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			t.Fatalf("read the calls of %s: %v", name, err)
		}
		return calls
	}
	return 0
}

// TestTheJobsOfAListWaitTogether checks that the jobs of a list are in the
// queue after the list was put into it: the flush of the charts and the
// deliveries of an activity put lists of jobs into one queue, and a job of
// the list that is missing is a delivery that was never made.
//
// The test needs a Redis, and it names it in the environment, the way the
// tests that need a database name theirs:
//
//	MIUNO_TEST_REDIS=127.0.0.1:6379 go test ./internal/core/queue/redis/
func TestTheJobsOfAListWaitTogether(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	ctx := context.Background()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	prefix := fmt.Sprintf("miuno-test-addmany-%d:", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		pattern := prefix + "*"
		iter := client.Scan(ctx, 0, pattern, 100).Iterator()
		for iter.Next(ctx) {
			_ = client.Del(ctx, iter.Val()).Err()
		}
	})

	jobs := []queue.Batch{
		{Name: "one", Data: map[string]any{"n": 1}},
		{Name: "two", Data: map[string]any{"n": 2}},
		{Name: "three", Data: map[string]any{"n": 3}},
	}
	if err := backend.AddMany(ctx, "list", jobs, queue.Options{Attempts: 3}); err != nil {
		t.Fatalf("put the list into the queue: %v", err)
	}

	seen := map[string]bool{}
	for i := 0; i < len(jobs); i++ {
		job, err := backend.Take(ctx, "list")
		if err != nil {
			t.Fatalf("take the job %d of the list: %v", i, err)
		}
		if job == nil {
			t.Fatalf("the queue held no job for the take %d of the list", i)
		}
		seen[job.Name] = true
		if err := backend.Done(ctx, "list", job, ""); err != nil {
			t.Fatalf("finish the job %s: %v", job.Name, err)
		}
	}
	for _, job := range jobs {
		if !seen[job.Name] {
			t.Fatalf("the job %s of the list is not in the queue", job.Name)
		}
	}
}

// TestTheListThatHoldsNothingCostsNothing checks that an empty list is a
// call the storage hears nothing of.
func TestTheListThatHoldsNothingCostsNothing(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set, skipping the tests that need a Redis")
	}

	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()

	backend := redisqueue.NewWithClient(client, "miuno-test-empty:")
	if err := backend.AddMany(context.Background(), "empty", nil, queue.Options{}); err != nil {
		t.Fatalf("put the empty list into the queue: %v", err)
	}
}

// Retention and clearing must remove the job hashes as well as their indexes.
func TestCompletedRetentionAndClearRemoveJobData(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set")
	}
	ctx := context.Background()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer func() { _ = client.Close() }()
	prefix := fmt.Sprintf("miuno-test-retention-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(ctx, 0, prefix+"*", 100).Iterator()
		for iter.Next(ctx) {
			_ = client.Del(ctx, iter.Val()).Err()
		}
	})
	var first, last *queue.Job
	for i := 0; i < 31; i++ {
		job, err := backend.Add(ctx, "inbox", "activity", map[string]int{"n": i}, queue.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = job
		}
		last = job
		claimed, err := backend.Take(ctx, "inbox")
		if err != nil {
			t.Fatal(err)
		}
		if err := backend.Done(ctx, "inbox", claimed, "ok"); err != nil {
			t.Fatal(err)
		}
	}
	key := func(job *queue.Job) string { return prefix + ":queue:inbox:inbox:" + job.ID }
	if n, err := client.Exists(ctx, key(first)).Result(); err != nil || n != 0 {
		t.Fatalf("pruned job hash still exists: %d, %v", n, err)
	}
	if n, err := client.Exists(ctx, key(last)).Result(); err != nil || n != 1 {
		t.Fatalf("retained job hash missing: %d, %v", n, err)
	}
	if err := backend.Clear(ctx, "inbox", []queue.State{queue.StateCompleted}); err != nil {
		t.Fatal(err)
	}
	if n, err := client.Exists(ctx, key(last)).Result(); err != nil || n != 0 {
		t.Fatalf("cleared job hash still exists: %d, %v", n, err)
	}
	waiting, err := backend.Add(ctx, "inbox", "waiting", nil, queue.Options{})
	if err != nil {
		t.Fatal(err)
	}
	delayed, err := backend.Add(ctx, "inbox", "delayed", nil, queue.Options{Delay: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Clear(ctx, "inbox", []queue.State{queue.StateWaiting}); err != nil {
		t.Fatal(err)
	}
	if n, err := client.Exists(ctx, key(waiting)).Result(); err != nil || n != 0 {
		t.Fatalf("cleared waiting job still exists: %d, %v", n, err)
	}
	if n, err := client.Exists(ctx, key(delayed)).Result(); err != nil || n != 1 {
		t.Fatalf("clearing waiting jobs changed a delayed job: %d, %v", n, err)
	}
	if err := backend.Clear(ctx, "inbox", []queue.State{queue.StateDelayed}); err != nil {
		t.Fatal(err)
	}
	if n, err := client.Exists(ctx, key(delayed)).Result(); err != nil || n != 0 {
		t.Fatalf("cleared delayed job still exists: %d, %v", n, err)
	}
}

// A durable handoff must be retryable after a write fails and idempotent
// after the queued jobs are no longer retained.
func TestDurableBatchReceiptsSurviveJobRemoval(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	t.Cleanup(func() { _ = client.Close() })
	prefix := fmt.Sprintf("miuno-test-receipt-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	key := prefix + ":queue:deliver:deliver:"
	t.Cleanup(func() {
		ctx := context.Background()
		iter := client.Scan(ctx, 0, key+"*", 100).Iterator()
		for iter.Next(ctx) {
			_ = client.Del(ctx, iter.Val()).Err()
		}
	})

	first := queue.Batch{Name: "remote.example", Data: "{}", DeduplicationKey: "note-event-1"}
	second := queue.Batch{Name: "remote.example", Data: "{}", DeduplicationKey: "note-event-2"}
	batch := []queue.Batch{first, second}
	if err := client.Set(ctx, key+"wait", "wrong type", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if err := backend.AddMany(ctx, "deliver", batch, queue.Options{}); err == nil {
		t.Fatal("enqueue succeeded with an invalid waiting index")
	}
	if err := client.Del(ctx, key+"wait").Err(); err != nil {
		t.Fatal(err)
	}
	if err := backend.AddMany(ctx, "deliver", batch, queue.Options{}); err != nil {
		t.Fatal(err)
	}

	job, err := backend.Take(ctx, "deliver")
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Done(ctx, "deliver", job, "ok"); err != nil {
		t.Fatal(err)
	}
	if err := backend.Remove(ctx, "deliver", job.ID); err != nil {
		t.Fatal(err)
	}
	if err := backend.AddMany(ctx, "deliver", batch, queue.Options{}); err != nil {
		t.Fatal(err)
	}
	counts, err := backend.Counts(ctx, "deliver")
	if err != nil || counts.Waiting != 1 || counts.Active != 0 {
		t.Fatalf("retry enqueued duplicates: %+v, %v", counts, err)
	}
}
