/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package redis keeps the jobs of the queues of the instance in Redis.
//
// The upstream backend keeps its queues in Redis as well, with the package
// BullMQ (packages/backend/src/queue/const.ts), and this package follows the
// same rules, so that the two may share a Redis.
//
// The layout of the keys is the one of BullMQ:
//
//	<prefix>:<queue>:<id>       the job, as a hash
//	<prefix>:<queue>:wait       the jobs that wait for a worker, as a list
//	<prefix>:<queue>:active     the jobs a worker holds, as a list
//	<prefix>:<queue>:delayed    the jobs that wait for their next attempt
//	<prefix>:<queue>:completed  the jobs that were carried out
//	<prefix>:<queue>:failed     the jobs that used up their attempts
//	<prefix>:<queue>:id         the number of the jobs that came into being
//
// The prefix is the one of the upstream baseQueueOptions
// (packages/backend/src/queue/const.ts): the prefix of the configuration of
// the queues, or `queue:<name of the queue>` when the configuration names
// none.
package redis

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/core/queue"
)

// The names of the fields of the hash of a job.
//
// The rules are the ones of the upstream BullMQ
// (packages/backend/src/core/QueueService.ts), which holds the name of the
// job, its data and its options under these names.
const (
	fieldName        = "name"
	fieldData        = "data"
	fieldOpts        = "opts"
	fieldTimestamp   = "timestamp"
	fieldProcessedOn = "processedOn"
	fieldFinishedOn  = "finishedOn"
	fieldFailed      = "failedReason"
	fieldAttempts    = "ats"
	fieldReturn      = "returnValue"
	fieldProgress    = "progress"
	fieldStacktrace  = "stacktrace"
)

// waitTimeout limits the frequency of claims when a queue is empty or paused.
const waitTimeout = time.Second

// pruneInterval is the shortest time between two sweeps of the retained jobs
// of one state of a queue. The retention is days or hundreds of jobs, so a
// sweep at most once a minute keeps the same bound without adding a Redis
// round trip to every completed job.
const pruneInterval = time.Minute

// Receipts cover retries of a recent durable handoff independently of job
// retention. They expire even if the caller never acknowledges the handoff.
const receiptTTL = time.Hour

// The rules of the keeping of the jobs that were carried out and of the jobs
// that were given up.
//
// The rules are the ones of the upstream QueueService
// (packages/backend/src/core/QueueService.ts): a job that was carried out is
// kept for a week, and at most thirty of them are kept, and a job that was
// given up is kept for a week, and at most a hundred of them are kept.
const (
	// keepAge is the time a job that was carried out or given up is kept.
	keepAge = 7 * 24 * time.Hour

	// keepCompleted is the number of the jobs that were carried out that are
	// kept.
	keepCompleted = 30

	// keepFailed is the number of the jobs that were given up that are kept.
	keepFailed = 100
)

// Options are the choices of a caller of the backend.
type Options struct {
	// Addr is the address of the Redis server.
	Addr string

	// Password is the password of the Redis server.
	Password string

	// DB is the number of the database of the Redis server.
	DB int

	// Prefix is the prefix of the keys of the queues.
	//
	// The rules are the ones of the upstream baseQueueOptions
	// (packages/backend/src/queue/const.ts): the prefix is the one of the
	// configuration of the queues, and it is empty when the configuration
	// names none.
	Prefix string
}

// Backend keeps the jobs of the queues in Redis.
type Backend struct {
	// client answers the commands that answer at once, and the health of the
	// instance reads it.
	client redis.UniversalClient

	prefix string

	// pruneMu guards pruned.
	pruneMu sync.Mutex
	// pruned holds the last sweep of each queue state.
	pruned map[string]time.Time

	// activeMu guards the counts of the jobs that became active.
	activeMu sync.Mutex
	// activeSince holds the number of the jobs of a queue that became active
	// since the measures read it last time.
	activeSince map[string]int

	// idleMu guards idlePollers.
	idleMu sync.Mutex
	// idlePollers coordinates the workers of this process that wait for a job
	// of the same queue, so that an empty queue is polled once per wait rather
	// than once for every worker.
	idlePollers map[string]*idlePoller
}

// idlePoller coordinates the workers of one process that wait for a job of a
// queue.
//
// The first worker to find the queue empty becomes its leader and polls it
// every waitTimeout. The other workers wait until the leader hands the queue
// over, then one of them polls it. A local write wakes the leader at once, and
// a job that is taken wakes one waiter rather than every waiter, so an idle
// queue keeps one poll per wait and a busy queue fills its workers without a
// thundering herd.
type idlePoller struct {
	// leader is the token of the Take call that polls the queue, and nil when
	// no worker of the process is polling it.
	leader *int
	// leaderWake is closed to make a leader that waits for its poll interval
	// poll at once, and it is nil while the leader is not waiting.
	leaderWake chan struct{}
	// pending says that a job arrived while the leader was not waiting, so
	// its next poll skips the interval.
	pending bool
	// waiters are the calls that wait for the leader to hand the queue over.
	waiters []chan struct{}
}

// New returns a backend that keeps the jobs of the queues in Redis.
//
// The rules are the ones of the upstream baseQueueOptions
// (packages/backend/src/queue/const.ts): the keys of the queues carry the
// prefix of the configuration in front of them.
func New(opts Options) *Backend {
	client := redis.NewClient(&redis.Options{
		Addr:     opts.Addr,
		Password: opts.Password,
		DB:       opts.DB,
	})

	return &Backend{
		client:      client,
		prefix:      opts.Prefix,
		activeSince: map[string]int{},
	}
}

// Ping reports whether the Redis server answers.
func (b *Backend) Ping(ctx context.Context) error {
	return b.client.Ping(ctx).Err()
}

// Close closes the connection to the Redis server.
func (b *Backend) Close() error {
	return b.client.Close()
}

// qualifiedName returns the name of a queue as the upstream BullMQ writes it.
//
// The rules are the ones of the upstream baseQueueOptions
// (packages/backend/src/queue/const.ts): the prefix of the configuration and
// the name of the queue, joined by a colon, and the name of the queue again
// behind them, because the package BullMQ joins the prefix of the queue with
// the name of the queue.
//
// The name of the queue of the delivery is `queue:deliver:deliver` when the
// configuration names no prefix, and `my-prefix:queue:deliver:deliver` when
// it names one.
func (b *Backend) qualifiedName(name string) string {
	prefix := "queue:" + name
	if b.prefix != "" {
		prefix = b.prefix + ":queue:" + name
	}
	return prefix + ":" + name
}

// key returns the key of a part of a queue.
//
// The rules are the ones of the upstream QueueKeys
// (packages/backend/src/queue/const.ts).
func (b *Backend) key(name, part string) string {
	return b.qualifiedName(name) + ":" + part
}

// Add puts a job into a queue.
//
// The rules are the ones of the upstream BullMQ: the job waits for a worker,
// unless it is to be delayed, and the name of a job that the caller names is
// the name of the job that came into being.
//
// The work of the job is the JSON that the caller gives. A caller that gives
// a structure has it written down as JSON, and a caller that gives JSON that
// is written down already has it taken as it is, so that the work of a job is
// never JSON of JSON.
func (b *Backend) Add(ctx context.Context, name string, jobName string, data any, opts queue.Options) (*queue.Job, error) {
	raw, err := queue.MarshalData(data)
	if err != nil {
		return nil, err
	}

	jobID := opts.JobID
	if jobID != "" {
		// The rules are the ones of the upstream BullMQ: a job of an
		// identifier that the queue already holds is not put into it a second
		// time, and the caller is answered with the job that is there.
		existing, err := b.takePlace(ctx, name, jobID, jobName)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return existing, nil
		}
	}

	attempts := opts.Attempts
	if attempts < 1 {
		attempts = 1
	}

	now := time.Now().UnixMilli()

	// The rules are the ones of the upstream BullMQ: the options of the job
	// hold the number of the attempts that may be made.
	jobOpts := map[string]any{
		"attempts": attempts,
	}
	if opts.Delay > 0 {
		jobOpts["delay"] = opts.Delay.Milliseconds()
	}

	var score int64
	delayed := "0"
	if opts.Delay > 0 {
		// The rules are the ones of the upstream BullMQ: a job that is
		// delayed waits in the set of the delayed jobs, and it comes out of
		// it when its time has come.
		score = now + opts.Delay.Milliseconds()
		delayed = "1"
	}
	// The write of the job hash and its place in the index is one command, so
	// a crash or a lost connection cannot leave a job that no worker sees.
	jobID, err = enqueueOne.Run(ctx, b.client, []string{
		b.key(name, "wait"), b.key(name, "delayed"), b.key(name, "id"),
	}, b.key(name, ""), jobID, jobName, string(raw), mustJSON(jobOpts), now, score, delayed).Text()
	if err != nil {
		return nil, fmt.Errorf("queue: write the job: %w", err)
	}

	if opts.Delay <= 0 {
		b.pollNow(name)
	}

	return &queue.Job{
		ID:          jobID,
		Name:        jobName,
		Data:        raw,
		MaxAttempts: attempts,
		Timestamp:   now,
		State:       queue.StateWaiting,
	}, nil
}

var enqueueOne = redis.NewScript(`
local id = ARGV[2]
if id == '' then
	id = tostring(redis.call('INCR', KEYS[3]))
end
local delayed = ARGV[8] == '1'
local target = delayed and KEYS[2] or KEYS[1]
local targetType = redis.call('TYPE', target).ok
if targetType ~= 'none' and targetType ~= (delayed and 'zset' or 'list') then
	return redis.error_reply('WRONGTYPE invalid queue index')
end
local job = ARGV[1] .. id
redis.call('HSET', job, 'name', ARGV[3], 'data', ARGV[4], 'opts', ARGV[5], 'timestamp', ARGV[6], 'ats', 0)
if delayed then
	redis.call('ZADD', KEYS[2], ARGV[7], id)
else
	redis.call('LPUSH', KEYS[1], id)
end
return id
`)

// AddMany reserves the job identifiers and enqueues bounded batches.
// Each durable handoff receipt is stored together with its job.
//
// The rules are the ones of the single job: the jobs share the options, and
// every one of them waits in the waiting list of the queue, or in the set
// of the delayed ones when the options hold a delay.
func (b *Backend) AddMany(ctx context.Context, name string, jobs []queue.Batch, opts queue.Options) error {
	if len(jobs) == 0 {
		return nil
	}

	attempts := opts.Attempts
	if attempts < 1 {
		attempts = 1
	}

	now := time.Now().UnixMilli()
	jobOpts := map[string]any{
		"attempts": attempts,
	}
	if opts.Delay > 0 {
		jobOpts["delay"] = opts.Delay.Milliseconds()
	}
	options := mustJSON(jobOpts)

	raws := make([][]byte, len(jobs))
	for i, job := range jobs {
		raw, err := queue.MarshalData(job.Data)
		if err != nil {
			return err
		}
		raws[i] = raw
	}

	// The identifiers of the jobs are counted in one ask: a hundred
	// deliveries are a hundred identifiers that the counter holds at once,
	// and the jobs take the places the counter named.
	last, err := b.client.IncrBy(ctx, b.key(name, "id"), int64(len(jobs))).Result()
	if err != nil {
		return fmt.Errorf("queue: count the jobs: %w", err)
	}
	first := last - int64(len(jobs)) + 1

	var score int64
	if opts.Delay > 0 {
		score = now + opts.Delay.Milliseconds()
	}
	keys := []string{b.key(name, "wait"), b.key(name, "delayed")}
	const batchSize = 128
	for start := 0; start < len(jobs); start += batchSize {
		end := min(start+batchSize, len(jobs))
		args := make([]any, 0, 5+4*(end-start))
		args = append(args, b.key(name, ""), now, options, score, int64(receiptTTL.Seconds()))
		for i := start; i < end; i++ {
			receipt := jobs[i].DeduplicationKey
			if receipt != "" {
				receipt = b.key(name, "receipt:"+receipt)
			}
			id := strconv.FormatInt(first+int64(i), 10)
			args = append(args, id, jobs[i].Name, raws[i], receipt)
		}
		if err := enqueueBatch.Run(ctx, b.client, keys, args...).Err(); err != nil {
			return fmt.Errorf("queue: write the jobs: %w", err)
		}
	}
	if opts.Delay <= 0 {
		b.pollNow(name)
	}
	return nil
}

var enqueueBatch = redis.NewScript(`
local waiting = tonumber(ARGV[4]) == 0
local target = waiting and KEYS[1] or KEYS[2]
local targetType = redis.call('TYPE', target).ok
if targetType ~= 'none' and targetType ~= (waiting and 'list' or 'zset') then
	return redis.error_reply('WRONGTYPE invalid queue index')
end
for i = 6, #ARGV, 4 do
	local id = ARGV[i]
	local receipt = ARGV[i + 3]
	local job = ARGV[1] .. id
	if redis.call('EXISTS', job) == 0 and (receipt == '' or redis.call('EXISTS', receipt) == 0) then
		redis.call('HSET', job, 'name', ARGV[i + 1], 'data', ARGV[i + 2],
			'opts', ARGV[3], 'timestamp', ARGV[2], 'ats', 0)
		if waiting then
			redis.call('LPUSH', target, id)
		else
			redis.call('ZADD', target, ARGV[4], id)
		end
		if receipt ~= '' then
			redis.call('SET', receipt, '1', 'EX', ARGV[5])
		end
	end
end
return 1
`)

// Take takes the job that waits the longest out of a queue.
//
// The rules are the ones of the upstream BullMQ: the job that waits the
// longest is taken out of the waiting list and put into the list of the
// active jobs, and a job that waits for its next attempt comes out of the
// set of the delayed jobs before the waiting list is looked at.
//
// It reports that no job came with an error of the context.
func (b *Backend) Take(ctx context.Context, name string) (*queue.Job, error) {
	lead := new(int)
	defer b.releaseIdle(name, lead)
	for {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return nil, fmt.Errorf("queue: generate a lease token: %w", err)
		}
		lease := hex.EncodeToString(token)
		values, err := claimJob.Run(ctx, b.client, []string{
			b.key(name, "paused"), b.key(name, "delayed"), b.key(name, "wait"), b.key(name, "active"),
		}, b.key(name, ""), lease, promoteBatch).StringSlice()
		if err != nil {
			b.releaseIdle(name, lead)
			return nil, fmt.Errorf("queue: take a job: %w", err)
		}
		if len(values) == 0 {
			if err := b.waitIdle(ctx, name, lead); err != nil {
				return nil, err
			}
			continue
		}
		fields := make(map[string]string, (len(values)-1)/2)
		for i := 1; i < len(values); i += 2 {
			fields[values[i]] = values[i+1]
		}
		job := jobOf(values[0], fields)
		job.Lease = lease
		job.State = queue.StateActive
		b.recordActive(name)
		b.notifyIdle(name)
		return job, nil
	}
}

// waitIdle waits until the caller may poll an empty queue again.
//
// The first caller polls the queue and keeps the lead while it does; the
// other callers of the same queue in this process wait for the lead to be
// released by a job that was taken or by a leader that stopped.
func (b *Backend) waitIdle(ctx context.Context, name string, token *int) error {
	b.idleMu.Lock()
	if b.idlePollers == nil {
		b.idlePollers = map[string]*idlePoller{}
	}
	poller := b.idlePollers[name]
	if poller == nil {
		poller = &idlePoller{}
		b.idlePollers[name] = poller
	}
	if poller.leader == nil || poller.leader == token {
		poller.leader = token
		if poller.pending {
			poller.pending = false
			b.idleMu.Unlock()
			return nil
		}
		wake := make(chan struct{})
		poller.leaderWake = wake
		b.idleMu.Unlock()

		timer := time.NewTimer(waitTimeout)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			b.releaseIdle(name, token)
			return ctx.Err()
		case <-timer.C:
		case <-wake:
		}

		b.idleMu.Lock()
		if poller.leaderWake == wake {
			poller.leaderWake = nil
		}
		b.idleMu.Unlock()
		return nil
	}

	wake := make(chan struct{})
	poller.waiters = append(poller.waiters, wake)
	b.idleMu.Unlock()

	select {
	case <-ctx.Done():
		b.idleMu.Lock()
		removed := false
		for i, waiter := range poller.waiters {
			if waiter == wake {
				poller.waiters = append(poller.waiters[:i], poller.waiters[i+1:]...)
				removed = true
				break
			}
		}
		if !removed {
			// The wake was handed to this call while its context ended, so
			// pass it to the next waiter instead of losing it.
			b.wakeWaiterLocked(poller)
		}
		b.idleMu.Unlock()
		return ctx.Err()
	case <-wake:
		return nil
	}
}

// wakeWaiterLocked wakes one waiting caller when one waits.
func (b *Backend) wakeWaiterLocked(poller *idlePoller) {
	if len(poller.waiters) == 0 {
		return
	}
	last := len(poller.waiters) - 1
	waiter := poller.waiters[last]
	poller.waiters = poller.waiters[:last]
	close(waiter)
}

// releaseIdle gives up the lead of the polling of a queue when the caller
// holds it.
func (b *Backend) releaseIdle(name string, token *int) {
	b.idleMu.Lock()
	defer b.idleMu.Unlock()
	poller := b.idlePollers[name]
	if poller == nil || poller.leader != token {
		return
	}
	poller.leader = nil
	poller.leaderWake = nil
	b.wakeWaiterLocked(poller)
}

// notifyIdle hands an idle queue over to one waiter after a job was taken out
// of it.
func (b *Backend) notifyIdle(name string) {
	b.idleMu.Lock()
	defer b.idleMu.Unlock()
	poller := b.idlePollers[name]
	if poller == nil {
		return
	}
	if poller.leader != nil || len(poller.waiters) > 0 {
		poller.leader = nil
		poller.leaderWake = nil
		b.wakeWaiterLocked(poller)
	}
}

// pollNow makes a leader that waits for its poll interval ask the queue at
// once after a local write made a job available.
func (b *Backend) pollNow(name string) {
	b.idleMu.Lock()
	defer b.idleMu.Unlock()
	poller := b.idlePollers[name]
	if poller == nil {
		return
	}
	if poller.leaderWake != nil {
		close(poller.leaderWake)
		poller.leaderWake = nil
		return
	}
	poller.pending = true
}

// recordActive counts a job that became active.
func (b *Backend) recordActive(name string) {
	b.activeMu.Lock()
	if b.activeSince == nil {
		b.activeSince = map[string]int{}
	}
	b.activeSince[name]++
	b.activeMu.Unlock()
}

// ActiveSincePrevTick returns the number of the jobs of a queue that became
// active since the previous call, and it resets the count.
func (b *Backend) ActiveSincePrevTick(name string) int {
	b.activeMu.Lock()
	defer b.activeMu.Unlock()
	count := b.activeSince[name]
	delete(b.activeSince, name)
	return count
}

// The claim and its heartbeat are recorded together. Redis time makes the
// lease independent of clock differences between worker hosts.
const redisNow = `
local time = redis.call('TIME')
local now = time[1] * 1000 + math.floor(time[2] / 1000)
`

var claimJob = redis.NewScript(redisNow + `
if redis.call('EXISTS', KEYS[1]) ~= 0 then
	return {}
end
local due = redis.call('ZRANGEBYSCORE', KEYS[2], '-inf', now, 'LIMIT', 0, ARGV[3])
for _, id in ipairs(due) do
	redis.call('ZREM', KEYS[2], id)
	redis.call('LPUSH', KEYS[3], id)
end
for _ = 1, tonumber(ARGV[3]) do
	local id = redis.call('RPOP', KEYS[3])
	if not id then
		return {}
	end
	local job = ARGV[1] .. id
	if redis.call('EXISTS', job) ~= 0 then
		redis.call('HSET', job, 'processedOn', now, 'hb', now, 'lease', ARGV[2])
		redis.call('LPUSH', KEYS[4], id)
		local fields = redis.call('HGETALL', job)
		table.insert(fields, 1, id)
		return fields
	end
end
return {}
`)

// takePlace reserves the identifier of a job for the caller that writes it, and
// it answers with the job that holds the identifier when the job is there
// already.
//
// The write of the mark of the job is the reservation rather than a read before
// it: two requests that archive the same announcement at the same moment both
// read a queue that holds nothing, and only the one whose write came first may
// push the job into the list. A job of the identifier that is already done is a
// job of a past run of the work and it is taken away, because a caller that
// names an identifier asks for the work to be done rather than for the answer of
// the run before it.
func (b *Backend) takePlace(ctx context.Context, name, jobID, jobName string) (*queue.Job, error) {
	applied, err := b.client.HSetNX(ctx, b.key(name, jobID), fieldName, jobName).Result()
	if err != nil {
		return nil, fmt.Errorf("queue: take the place of the job %s: %w", jobID, err)
	}
	if applied {
		// The place is the caller's, and the rest of the job is written by
		// the caller.
		return nil, nil
	}

	existing, err := b.load(ctx, name, jobID)
	if err != nil || existing == nil {
		return existing, err
	}

	state, err := b.stateOf(ctx, name, jobID)
	if err != nil {
		return nil, err
	}
	existing.State = state

	if state == queue.StateCompleted || state == queue.StateFailed {
		if err := b.Remove(ctx, name, jobID); err != nil {
			return nil, err
		}
		return nil, nil
	}

	return existing, nil
}

// stateOf returns the state of a job of a queue.
//
// A job that is in none of the states of the queue is a job that was finished
// and taken away, and the answer is the empty state rather than an error: the
// identifier of a job that is gone is the identifier of a job that may be used
// again.
func (b *Backend) stateOf(ctx context.Context, name, jobID string) (queue.State, error) {
	pipe := b.client.Pipeline()
	delayed := pipe.ZScore(ctx, b.key(name, "delayed"), jobID)
	completed := pipe.ZScore(ctx, b.key(name, "completed"), jobID)
	failed := pipe.ZScore(ctx, b.key(name, "failed"), jobID)
	waiting := pipe.LPos(ctx, b.key(name, "wait"), jobID, redis.LPosArgs{})
	active := pipe.LPos(ctx, b.key(name, "active"), jobID, redis.LPosArgs{})

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return "", fmt.Errorf("queue: read the state of the job %s: %w", jobID, err)
	}

	switch {
	case completed.Err() == nil:
		return queue.StateCompleted, nil
	case failed.Err() == nil:
		return queue.StateFailed, nil
	case active.Err() == nil:
		return queue.StateActive, nil
	case waiting.Err() == nil:
		return queue.StateWaiting, nil
	case delayed.Err() == nil:
		return queue.StateDelayed, nil
	}
	return "", nil
}

// Pause stops a queue from handing its jobs out.
//
// The rules are the ones of the upstream BullMQ: the mark of the pause lives
// in a key of its own (`bull:${queue}:paused`), the jobs stay where they
// are, and the workers of the queue stand down while the mark is there.
func (b *Backend) Pause(ctx context.Context, name string) error {
	if err := b.client.Set(ctx, b.key(name, "paused"), "1", 0).Err(); err != nil {
		return fmt.Errorf("queue: stop the queue: %w", err)
	}
	return nil
}

// Resume starts a queue again.
func (b *Backend) Resume(ctx context.Context, name string) error {
	if err := b.client.Del(ctx, b.key(name, "paused")).Err(); err != nil {
		return fmt.Errorf("queue: start the queue: %w", err)
	}
	b.pollNow(name)
	return nil
}

// IsPaused reports whether the queue is stopped.
func (b *Backend) IsPaused(ctx context.Context, name string) (bool, error) {
	n, err := b.client.Exists(ctx, b.key(name, "paused")).Result()
	if err != nil {
		return false, fmt.Errorf("queue: read the mark of the pause: %w", err)
	}
	return n > 0, nil
}

// PromoteJobs makes every job of the set of the delayed jobs wait no longer.
//
// The rules are the ones of the upstream BullMQ (`Queue.promoteJobs`): the
// whole set of the delayed jobs goes into the waiting list, whatever moment
// the jobs wait for, and the set is emptied.
//
// The read of the jobs and the move of them are one command, because the
// polls of the workers promote the jobs that came due at the same moment: a
// promotion that read the set and moved what it read put the jobs that a poll
// moved between the two into the waiting list a second time, and every place
// of a job is a take of it and a delivery of its activity.
func (b *Backend) PromoteJobs(ctx context.Context, name string) error {
	for {
		moved, err := promoteAllScript.Run(ctx, b.client,
			[]string{b.key(name, "delayed"), b.key(name, "wait")},
			b.key(name, ""), promoteBatch).Int()
		if err != nil {
			return fmt.Errorf("queue: promote the delayed jobs: %w", err)
		}
		if moved == 0 {
			b.pollNow(name)
			return nil
		}
	}
}

// promoteAllScript moves a batch of the delayed jobs of a queue into the
// waiting list, whatever moment they wait for.
//
// The rules are the ones of the upstream BullMQ (`Queue.promoteJobs`), which
// moves the whole set and takes the wait of the jobs off them.
var promoteAllScript = redis.NewScript(`
local ids = redis.call('ZRANGE', KEYS[1], 0, tonumber(ARGV[2]) - 1)
if #ids == 0 then
  return 0
end
for _, id in ipairs(ids) do
  redis.call('ZREM', KEYS[1], id)
  redis.call('LPUSH', KEYS[2], id)
  redis.call('HDEL', ARGV[1] .. id, 'delay')
end
return #ids
`)

// promoteBatch bounds the work of one delayed-job promotion.
const promoteBatch = 500

// load reads a job out of Redis.
//
// It reports that the job is gone when the key of the job is not there.
func (b *Backend) load(ctx context.Context, name, jobID string) (*queue.Job, error) {
	fields, err := b.client.HGetAll(ctx, b.key(name, jobID)).Result()
	if err != nil {
		return nil, fmt.Errorf("queue: read the job: %w", err)
	}
	if len(fields) == 0 {
		return nil, nil
	}

	return jobOf(jobID, fields), nil
}

func jobOf(jobID string, fields map[string]string) *queue.Job {
	attempts, delay := jobOptionsOf(fields[fieldOpts])
	job := &queue.Job{
		ID:           jobID,
		Name:         fields[fieldName],
		Data:         json.RawMessage(fields[fieldData]),
		FailedReason: fields[fieldFailed],
		ReturnValue:  fields[fieldReturn],
		MaxAttempts:  attempts,
		Delay:        delay,
		Stacktrace:   jobStacktraceOf(fields[fieldStacktrace]),
	}

	if v, err := strconv.ParseFloat(fields[fieldProgress], 64); err == nil {
		job.Progress = v
	}
	if v, err := strconv.ParseInt(fields[fieldTimestamp], 10, 64); err == nil {
		job.Timestamp = v
	}
	if v, err := strconv.ParseInt(fields[fieldProcessedOn], 10, 64); err == nil {
		job.ProcessedOn = v
	}
	if v, err := strconv.ParseInt(fields[fieldFinishedOn], 10, 64); err == nil {
		job.FinishedOn = v
	}
	if v, err := strconv.Atoi(fields[fieldAttempts]); err == nil {
		job.AttemptsMade = v
	}

	return job
}

// jobOptionsOf reads the attempts and the delay out of the options of a job.
//
// The rules are the ones of the upstream BullMQ, which holds the number of
// the attempts and the delay in the options of the job.
func jobOptionsOf(raw string) (attempts int, delay int) {
	attempts = 1
	if raw == "" {
		return attempts, 0
	}

	var opts struct {
		Attempts int `json:"attempts"`
		Delay    int `json:"delay"`
	}
	if err := json.Unmarshal([]byte(raw), &opts); err != nil {
		return attempts, 0
	}
	if opts.Attempts >= 1 {
		attempts = opts.Attempts
	}
	if opts.Delay > 0 {
		delay = opts.Delay
	}
	return attempts, delay
}

// jobStacktraceOf reads the failures that a job recorded.
func jobStacktraceOf(raw string) []string {
	if raw == "" {
		return nil
	}
	var lines []string
	if err := json.Unmarshal([]byte(raw), &lines); err != nil {
		return []string{raw}
	}
	return lines
}

// Done records that a job was carried out.
//
// The rules are the ones of the upstream BullMQ: the job leaves the list of
// the active jobs and comes into the set of the completed jobs, and it is
// kept for a week, while at most thirty of the jobs that were carried out are
// kept.
func (b *Backend) Done(ctx context.Context, name string, job *queue.Job, result string) error {
	if err := b.finish(ctx, name, job, "completed", result, time.Now().UnixMilli(), 0); err != nil {
		return err
	}
	b.prune(ctx, name, "completed", keepCompleted)
	return nil
}

var finishJob = redis.NewScript(`
if ARGV[2] == '' or redis.call('HGET', KEYS[2], 'lease') ~= ARGV[2] then
	return 0
end
redis.call('LREM', KEYS[1], 0, ARGV[1])
redis.call('HDEL', KEYS[2], 'lease', 'hb')
if ARGV[3] == 'completed' then
	redis.call('HSET', KEYS[2], 'returnValue', ARGV[4], 'finishedOn', ARGV[5])
else
	redis.call('HSET', KEYS[2], 'failedReason', ARGV[4], 'ats', ARGV[6])
	if ARGV[3] == 'failed' then
		redis.call('HSET', KEYS[2], 'finishedOn', ARGV[5])
		redis.call('ZREM', KEYS[4], ARGV[1])
	end
end
redis.call('ZADD', KEYS[3], ARGV[5], ARGV[1])
return 1
`)

func (b *Backend) finish(ctx context.Context, name string, job *queue.Job, state, result string, score int64, attempts int) error {
	written, err := finishJob.Run(ctx, b.client, []string{
		b.key(name, "active"), b.key(name, job.ID), b.key(name, state), b.key(name, "delayed"),
	}, job.ID, job.Lease, state, result, score, attempts).Int()
	if err != nil {
		return fmt.Errorf("queue: record job %s: %w", job.ID, err)
	}
	if written == 0 {
		return queue.ErrLeaseLost
	}
	return nil
}

// prune takes the jobs that are kept for too long away.
//
// The rules are the ones of the upstream BullMQ: the jobs that were carried
// out or given up are kept for a week, and at most a fixed number of them is
// kept.
var pruneJobs = redis.NewScript(`
local jobs = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, 200)
if #jobs == 0 then
  local excess = redis.call('ZCARD', KEYS[1]) - tonumber(ARGV[2])
  if excess > 0 then jobs = redis.call('ZRANGE', KEYS[1], 0, math.min(excess, 200) - 1) end
end
for _, id in ipairs(jobs) do
  redis.call('ZREM', KEYS[1], id)
  redis.call('DEL', ARGV[3] .. id)
end
return #jobs
`)

func (b *Backend) prune(ctx context.Context, name, part string, count int64) {
	now := time.Now()
	stateKey := name + ":" + part
	b.pruneMu.Lock()
	if b.pruned != nil {
		if last, ok := b.pruned[stateKey]; ok && now.Sub(last) < pruneInterval {
			b.pruneMu.Unlock()
			return
		}
	} else {
		b.pruned = map[string]time.Time{}
	}
	b.pruned[stateKey] = now
	b.pruneMu.Unlock()

	old := now.Add(-keepAge).UnixMilli()
	for {
		removed, err := pruneJobs.Run(ctx, b.client, []string{b.key(name, part)}, old, count, b.key(name, "")).Int()
		if err != nil {
			slog.Default().Warn("the jobs of a queue were not pruned", "queue", name, "part", part, "error", err)
			return
		}
		if removed == 0 {
			return
		}
	}
}

// Fail records that a job failed, and it either lets the job wait for its
// next attempt or gives it up.
//
// The rules are the ones of the upstream BullMQ: a job that is to be tried
// again waits in the set of the delayed jobs for the delay of the backoff,
// and a job that is given up comes into the set of the failed jobs, which is
// the dead letter of the queue.
func (b *Backend) Fail(ctx context.Context, name string, job *queue.Job, reason string, unrecoverable bool) (bool, error) {
	attempts := max(job.MaxAttempts, 1)
	retry := queue.ShouldRetry(attempts, job.AttemptsMade, unrecoverable)
	attemptsMade := job.AttemptsMade + 1
	state := "failed"
	at := time.Now()
	if retry {
		state = "delayed"
		at = at.Add(queue.Backoff(attemptsMade))
	}
	if err := b.finish(ctx, name, job, state, reason, at.UnixMilli(), attemptsMade); err != nil {
		return false, err
	}
	b.prune(ctx, name, "failed", keepFailed)
	return retry, nil
}

// ReclaimOrphans handles expired leases at startup, using the same rules as
// the periodic sweep because other worker hosts may already be running.
func (b *Backend) ReclaimOrphans(ctx context.Context) (queue.Reclaim, error) {
	return b.ReclaimStalled(ctx, queue.StalledQuiet)
}

var reclaimStalledScript = redis.NewScript(redisNow + `
local active, wait, failed = KEYS[1], KEYS[2], KEYS[3]
local quiet, maxStalled, failedReason = tonumber(ARGV[1]), tonumber(ARGV[2]), ARGV[3]
local base = string.sub(active, 1, #active - 6)
local requeued, abandoned = 0, 0
for _, id in ipairs(redis.call('LRANGE', active, 0, -1)) do
	local job = base .. id
	local heartbeat = tonumber(redis.call('HGET', job, 'hb'))
		or tonumber(redis.call('HGET', job, 'processedOn'))
	if not heartbeat or heartbeat <= now - quiet then
		if redis.call('LREM', active, 0, id) ~= 0 and redis.call('EXISTS', job) ~= 0 then
			redis.call('HDEL', job, 'lease', 'hb')
			local stalled = redis.call('HINCRBY', job, 'stc', 1)
			if stalled > maxStalled then
				redis.call('HSET', job, 'failedReason', failedReason, 'finishedOn', now)
				redis.call('ZADD', failed, now, id)
				abandoned = abandoned + 1
			else
				redis.call('RPUSH', wait, id)
				requeued = requeued + 1
			end
		end
	end
end
return {requeued, abandoned}
`)

var renewLease = redis.NewScript(redisNow + `
if ARGV[1] == '' or redis.call('HGET', KEYS[1], 'lease') ~= ARGV[1] then
	return 0
end
redis.call('HSET', KEYS[1], 'hb', now)
return 1
`)

// KeepLease refreshes the heartbeat of the current owner of a job.
func (b *Backend) KeepLease(ctx context.Context, name string, job *queue.Job) error {
	written, err := renewLease.Run(ctx, b.client, []string{b.key(name, job.ID)}, job.Lease).Int()
	if err != nil {
		return fmt.Errorf("queue: keep the lease of the job %s: %w", job.ID, err)
	}
	if written == 0 {
		return queue.ErrLeaseLost
	}
	return nil
}

// ReclaimStalled checks the heartbeats and moves the stalled jobs of a queue
// in a single command. A legacy claim without a heartbeat uses its start time.
// A claim with neither timestamp was left halfway through a legacy take.
func (b *Backend) ReclaimStalled(ctx context.Context, quietFor time.Duration) (queue.Reclaim, error) {
	var result queue.Reclaim
	for _, name := range queue.Types {
		counts, err := reclaimStalledScript.Run(ctx, b.client,
			[]string{b.key(name, "active"), b.key(name, "wait"), b.key(name, "failed")},
			quietFor.Milliseconds(), queue.MaxStalledCount, "job stalled more than allowable limit").Slice()
		if err != nil {
			return result, fmt.Errorf("queue: take back the jobs of %s whose workers stopped: %w", name, err)
		}
		if len(counts) == 2 {
			if requeued, ok := counts[0].(int64); ok {
				result.Requeued += int(requeued)
			}
			if abandoned, ok := counts[1].(int64); ok {
				result.Abandoned += int(abandoned)
			}
		}
	}
	return result, nil
}

// Counts returns the numbers of the jobs of a queue in every state.
//
// The rules are the ones of the upstream BullMQ: the waiting jobs and the
// active jobs are counted in their lists, and the delayed jobs, the completed
// jobs and the failed jobs are counted in their sets.
//
// The five numbers are asked in one round trip rather than in five: the counts
// are read by the measures of the instance at every scrape, and a round trip of
// Redis that the loopback of the machine carries out in twenty milliseconds is
// a hundred milliseconds for a queue on the machine of the operator, which is
// the budget of a whole scrape for ten queues. A transaction of the pipeline of
// the client is what the other writes of this backend use, and the read takes
// the shape of them.
func (b *Backend) Counts(ctx context.Context, name string) (queue.Counts, error) {
	pipe := b.client.TxPipeline()
	waiting := pipe.LLen(ctx, b.key(name, "wait"))
	active := pipe.LLen(ctx, b.key(name, "active"))
	delayed := pipe.ZCard(ctx, b.key(name, "delayed"))
	completed := pipe.ZCard(ctx, b.key(name, "completed"))
	failed := pipe.ZCard(ctx, b.key(name, "failed"))

	if _, err := pipe.Exec(ctx); err != nil {
		return queue.Counts{}, fmt.Errorf("queue: count the jobs of %s: %w", name, err)
	}

	return queue.Counts{
		Waiting:   int(waiting.Val()),
		Active:    int(active.Val()),
		Delayed:   int(delayed.Val()),
		Completed: int(completed.Val()),
		Failed:    int(failed.Val()),
	}, nil
}

// Jobs returns the jobs of a queue in the given states.
//
// The rules are the ones of the upstream BullMQ: the answer holds at most the
// given number of jobs.
func (b *Backend) Jobs(ctx context.Context, name string, states []queue.State, limit int) ([]*queue.Job, error) {
	if limit <= 0 {
		limit = 100
	}

	var ids []string
	var jobStates []queue.State
	for _, state := range states {
		found, err := b.idsOf(ctx, name, state, limit)
		if err != nil {
			return nil, err
		}
		for range found {
			jobStates = append(jobStates, state)
		}
		ids = append(ids, found...)
	}

	if len(ids) > limit {
		ids = ids[:limit]
		jobStates = jobStates[:limit]
	}

	jobs := make([]*queue.Job, 0, len(ids))
	for i, id := range ids {
		job, err := b.load(ctx, name, id)
		if err != nil {
			return nil, err
		}
		if job == nil {
			continue
		}
		job.State = jobStates[i]
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// Job returns the job of a queue with the given identifier.
//
// It answers with a nil job when the job is gone, the way the upstream BullMQ
// answers with an undefined one.
func (b *Backend) Job(ctx context.Context, name string, jobID string) (*queue.Job, error) {
	job, err := b.load(ctx, name, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, nil
	}

	// The state of the job is the one of the list it waits in, and the job
	// that is in none of them is a job that was carried out or given up.
	for _, state := range []queue.State{
		queue.StateWaiting,
		queue.StateActive,
		queue.StateDelayed,
		queue.StateCompleted,
		queue.StateFailed,
	} {
		found, err := b.idsOf(ctx, name, state, 1000)
		if err != nil {
			return nil, err
		}
		for _, id := range found {
			if id == jobID {
				job.State = state
				return job, nil
			}
		}
	}

	return job, nil
}

// idsOf returns the identifiers of the jobs of a queue in one state.
//
// The rules are the ones of the upstream BullMQ: the waiting jobs and the
// active jobs are read from their lists, and the other jobs from their sets.
func (b *Backend) idsOf(ctx context.Context, name string, state queue.State, limit int) ([]string, error) {
	switch state {
	case queue.StateWaiting, queue.StateWait:
		ids, err := b.client.LRange(ctx, b.key(name, "wait"), 0, int64(limit-1)).Result()
		if err != nil {
			return nil, fmt.Errorf("queue: read the waiting jobs: %w", err)
		}
		return ids, nil
	case queue.StateActive:
		ids, err := b.client.LRange(ctx, b.key(name, "active"), 0, int64(limit-1)).Result()
		if err != nil {
			return nil, fmt.Errorf("queue: read the active jobs: %w", err)
		}
		return ids, nil
	case queue.StateDelayed:
		ids, err := b.client.ZRange(ctx, b.key(name, "delayed"), 0, int64(limit-1)).Result()
		if err != nil {
			return nil, fmt.Errorf("queue: read the delayed jobs: %w", err)
		}
		return ids, nil
	case queue.StateCompleted:
		ids, err := b.client.ZRange(ctx, b.key(name, "completed"), 0, int64(limit-1)).Result()
		if err != nil {
			return nil, fmt.Errorf("queue: read the completed jobs: %w", err)
		}
		return ids, nil
	case queue.StateFailed:
		ids, err := b.client.ZRange(ctx, b.key(name, "failed"), 0, int64(limit-1)).Result()
		if err != nil {
			return nil, fmt.Errorf("queue: read the failed jobs: %w", err)
		}
		return ids, nil
	}
	return nil, nil
}

// RetryJob puts one job of a queue back into the waiting list of it.
//
// The job goes to the head of the waiting list, the way the upstream BullMQ
// moves a job that its `Job.retry` asks for. A job of the dead letter or of
// the completed set has its attempts reset and the marks of its end removed,
// and a job that waits for its moment loses its delay, so that the job reads
// as a job that waits rather than as a job that was given up or carried out.
func (b *Backend) RetryJob(ctx context.Context, name, jobID string) error {
	moved, err := retryJobScript.Run(ctx, b.client, []string{
		b.key(name, "wait"), b.key(name, "active"), b.key(name, "delayed"),
		b.key(name, "completed"), b.key(name, "failed"), b.key(name, jobID),
	}, jobID).Int()
	if err != nil {
		return fmt.Errorf("queue: put the job back into the queue: %w", err)
	}
	if moved == 0 {
		return fmt.Errorf("%w: %s of %s", queue.ErrNotFound, jobID, name)
	}
	b.pollNow(name)

	return nil
}

// retryJobScript moves one job of a queue back into the waiting list of it.
//
// It answers with the number of the jobs that it moved.
var retryJobScript = redis.NewScript(`
local wait, active, delayed, completed, failed, job = KEYS[1], KEYS[2], KEYS[3], KEYS[4], KEYS[5], KEYS[6]
local id = ARGV[1]
if redis.call('ZSCORE', failed, id) then
	redis.call('ZREM', failed, id)
	redis.call('HDEL', job, 'failedReason', 'finishedOn', 'lease', 'hb', 'stc')
	redis.call('HSET', job, 'ats', 0)
	redis.call('LPUSH', wait, id)
	return 1
end
if redis.call('ZSCORE', completed, id) then
	redis.call('ZREM', completed, id)
	redis.call('HDEL', job, 'finishedOn', 'returnValue', 'lease', 'hb', 'stc')
	redis.call('HSET', job, 'ats', 0)
	redis.call('LPUSH', wait, id)
	return 1
end
if redis.call('ZSCORE', delayed, id) then
	redis.call('ZREM', delayed, id)
	redis.call('LPUSH', wait, id)
	return 1
end
return 0
`)

// The span of the metrics of a queue and the width of one bucket of them.
const (
	metricsBuckets = 20
	metricsBucket  = time.Minute
)

// JobMetrics returns the completed or failed jobs of a queue over the last
// twenty minutes, counted in one-minute buckets.
func (b *Backend) JobMetrics(ctx context.Context, name string, state queue.State) (queue.Metrics, error) {
	out := queue.Metrics{Data: make([]int, metricsBuckets)}
	var part string
	switch state {
	case queue.StateCompleted:
		part = "completed"
	case queue.StateFailed:
		part = "failed"
	default:
		return out, nil
	}

	bucketMillis := metricsBucket.Milliseconds()
	now := time.Now().UnixMilli()
	start := now - int64(metricsBuckets)*bucketMillis
	entries, err := b.client.ZRangeByScoreWithScores(ctx, b.key(name, part), &redis.ZRangeBy{
		Min: strconv.FormatInt(start, 10),
		Max: "+inf",
	}).Result()
	if err != nil {
		return out, fmt.Errorf("queue: read the %s metrics of %s: %w", part, name, err)
	}

	total := 0
	prevCount := 0
	for _, entry := range entries {
		score := int64(entry.Score)
		bucket := int((score - start) / bucketMillis)
		if bucket < 0 || bucket >= metricsBuckets {
			continue
		}
		if bucket < metricsBuckets-1 {
			prevCount++
		}
		out.Data[bucket]++
		total++
	}
	out.Count = total
	out.Meta = queue.MetricsMeta{Count: total, PrevTS: start, PrevCount: prevCount}
	return out, nil
}

// Info returns the state of the Redis server of the queues.
func (b *Backend) Info(ctx context.Context) (queue.DBInfo, error) {
	raw, err := b.client.Info(ctx, "all").Result()
	if err != nil {
		return queue.DBInfo{Mode: "standalone"}, fmt.Errorf("queue: read the state of the storage: %w", err)
	}
	info := parseRedisInfo(raw)
	infoInt := func(key string) int64 {
		value, _ := strconv.ParseInt(info[key], 10, 64)
		return value
	}
	infoInt32 := func(key string) int {
		value, _ := strconv.ParseInt(info[key], 10, 32)
		return int(value)
	}
	infoFloat := func(key string) float64 {
		value, _ := strconv.ParseFloat(info[key], 64)
		return value
	}

	mode := info["redis_mode"]
	switch mode {
	case "cluster", "standalone", "sentinel":
	default:
		mode = "standalone"
	}
	total := infoInt("total_system_memory")
	if total == 0 {
		total = infoInt("used_memory_rss")
	}
	if total == 0 {
		total = infoInt("used_memory")
	}

	return queue.DBInfo{
		Version:                  info["redis_version"],
		Mode:                     mode,
		RunID:                    info["run_id"],
		ProcessID:                info["process_id"],
		Port:                     infoInt32("tcp_port"),
		OS:                       info["os"],
		Uptime:                   infoInt("uptime_in_seconds"),
		MemoryTotal:              total,
		MemoryUsed:               infoInt("used_memory"),
		MemoryFragmentationRatio: infoFloat("mem_fragmentation_ratio"),
		MemoryPeak:               infoInt("used_memory_peak"),
		ClientsConnected:         infoInt32("connected_clients"),
		ClientsBlocked:           infoInt32("blocked_clients"),
	}, nil
}

// parseRedisInfo turns the answer of the INFO command of Redis into its
// fields.
func parseRedisInfo(raw string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		out[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return out
}

// Remove takes a job away.
//
// The rules are the ones of the upstream BullMQ: the job leaves the list it
// is in and its key is taken away.
func (b *Backend) Remove(ctx context.Context, name, jobID string) error {
	pipe := b.client.TxPipeline()
	pipe.LRem(ctx, b.key(name, "wait"), 0, jobID)
	pipe.LRem(ctx, b.key(name, "active"), 0, jobID)
	pipe.ZRem(ctx, b.key(name, "delayed"), jobID)
	pipe.ZRem(ctx, b.key(name, "completed"), jobID)
	pipe.ZRem(ctx, b.key(name, "failed"), jobID)
	pipe.Del(ctx, b.key(name, jobID))
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("queue: take the job away: %w", err)
	}
	return nil
}

// Clear takes the jobs of a queue in the given states away.
//
// The rules are the ones of the upstream BullMQ: the jobs of the waiting list
// and of the list of the active jobs are taken away, and the jobs of the
// other sets are taken away as well.
var clearJobs = redis.NewScript(`
local jobs
local limit = math.min(tonumber(ARGV[3]), 200)
if ARGV[1] == 'list' then
  jobs = redis.call('LRANGE', KEYS[1], 0, limit - 1)
  redis.call('LTRIM', KEYS[1], #jobs, -1)
else
  jobs = redis.call('ZRANGE', KEYS[1], 0, limit - 1)
  for _, id in ipairs(jobs) do redis.call('ZREM', KEYS[1], id) end
end
for _, id in ipairs(jobs) do redis.call('DEL', ARGV[2] .. id) end
return #jobs
`)

func (b *Backend) Clear(ctx context.Context, name string, states []queue.State) error {
	if len(states) == 0 {
		states = []queue.State{
			queue.StateWaiting,
			queue.StateActive,
			queue.StateDelayed,
			queue.StateCompleted,
			queue.StateFailed,
		}
	}

	for _, state := range states {
		part, kind := "", "set"
		switch state {
		case queue.StateWaiting, queue.StateWait:
			part, kind = "wait", "list"
		case queue.StateActive:
			part, kind = "active", "list"
		case queue.StateDelayed:
			part = "delayed"
		case queue.StateCompleted:
			part = "completed"
		case queue.StateFailed:
			part = "failed"
		default:
			continue
		}
		var remaining int64
		var err error
		if kind == "list" {
			remaining, err = b.client.LLen(ctx, b.key(name, part)).Result()
		} else {
			remaining, err = b.client.ZCard(ctx, b.key(name, part)).Result()
		}
		if err != nil {
			return fmt.Errorf("queue: count the %s jobs: %w", part, err)
		}
		// Do not keep chasing jobs added while an administrator clears a busy queue.
		for remaining > 0 {
			removed, err := clearJobs.Run(ctx, b.client, []string{b.key(name, part)}, kind, b.key(name, ""), remaining).Int64()
			if err != nil {
				return fmt.Errorf("queue: take the %s jobs away: %w", part, err)
			}
			if removed == 0 {
				break
			}
			remaining -= removed
		}
	}

	return nil
}

// mustJSON renders a value as JSON.
//
// The values it is given hold nothing that cannot be rendered, so that a
// failure would be a fault of the caller.
func mustJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}
