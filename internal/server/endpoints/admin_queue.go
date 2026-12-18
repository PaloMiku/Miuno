/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// adminQueueJobs lists the jobs of a queue.
//
// The rules are the ones of the upstream admin/queue/jobs endpoint. The jobs
// of the queues of the instance live in the Redis of the setting
// `redisForJobQueue`, and a queue that has no storage holds no job at all.
func adminQueueJobs(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	states, err := readQueueStateParams(req)
	if err != nil {
		return nil, err
	}

	search, err := readQueueSearchParam(req)
	if err != nil {
		return nil, err
	}

	return queueService(ctx, req).JobsInStates(name, states, search), nil
}

// adminQueueQueues lists the queues of the instance.
//
// The rules are the ones of the upstream admin/queue/queues endpoint: every
// kind of the queues of the upstream backend is a queue of the instance.
func adminQueueQueues(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	return queueService(ctx, req).Queues(), nil
}

// adminQueueQueueStats shows one queue of the instance.
//
// The rules are the ones of the upstream admin/queue/queue-stats endpoint.
func adminQueueQueueStats(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	return queueService(ctx, req).Queue(name), nil
}

// adminQueueStats shows the number of the jobs of the queues of the instance.
//
// The rules are the ones of the upstream admin/queue/stats endpoint.
func adminQueueStats(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	return queueService(ctx, req).Stats(), nil
}

// adminQueueShowJob shows one job of a queue.
//
// The rules are the ones of the upstream admin/queue/show-job endpoint: the
// upstream backend throws an error that its web framework answers with an
// internal error when there is no such job.
func adminQueueShowJob(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	jobID, err := readQueueJobIDParam(req)
	if err != nil {
		return nil, err
	}

	// The rules are the ones of the upstream QueueService.queueGetJob: a job
	// that is gone is answered with an internal error, the way the upstream
	// backend answers with the error of an undefined job.
	job, found := queueService(ctx, req).Job(name, jobID)
	if !found {
		return nil, apierr.NewInternalError()
	}

	return job, nil
}

// adminQueueShowJobLogs shows the log of one job of a queue.
//
// The rules are the ones of the upstream admin/queue/show-job-logs endpoint.
func adminQueueShowJobLogs(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	jobID, err := readQueueJobIDParam(req)
	if err != nil {
		return nil, err
	}

	return queueService(ctx, req).JobLogs(name, jobID), nil
}

// adminQueueClear takes the jobs of a queue away.
//
// The rules are the ones of the upstream admin/queue/clear endpoint. The jobs
// of the queues of the instance live in the Redis of the setting
// `redisForJobQueue`, and a queue that has no storage holds no job at all.
func adminQueueClear(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	state, err := readQueueClearStateParam(req)
	if err != nil {
		return nil, err
	}

	if err := queueService(ctx, req).Clear(name, state); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "clearQueue", map[string]any{}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminQueuePause stops a queue.
//
// The rules are the ones of the upstream admin/queue/pause endpoint
// (QueueService.queuePause): the mark of the pause lives in the queue, the
// jobs stay where they are, and the workers of the queue stand down.
func adminQueuePause(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	if err := queueService(ctx, req).Pause(name); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "pauseQueue", map[string]any{}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminQueueResume starts a queue again.
//
// The rules are the ones of the upstream admin/queue/resume endpoint.
func adminQueueResume(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	if err := queueService(ctx, req).Resume(name); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "resumeQueue", map[string]any{}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminQueuePromoteJobs makes the jobs of a queue wait no longer.
//
// The rules are the ones of the upstream admin/queue/promote-jobs endpoint
// (QueueService.queuePromoteJobs): every job of the set of the delayed jobs
// goes into the waiting list, whatever moment it waits for.
func adminQueuePromoteJobs(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	if err := queueService(ctx, req).PromoteJobs(name); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "promoteQueue", map[string]any{}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminQueueRetryJob tries a job of a queue again.
//
// The rules are the ones of the upstream admin/queue/retry-job endpoint
// (QueueService.queueRetryJob): a job that ran to its end is put back into the
// waiting list of the queue, and a job that only waits for its moment is
// promoted. A job of the dead letter or of the completed set is put back into
// the waiting list with the marks of its end taken off it. The upstream
// backend writes nothing in the log of the moderators, and so does the port.
func adminQueueRetryJob(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	jobID, err := readQueueJobIDParam(req)
	if err != nil {
		return nil, err
	}

	backend := queueBackend(req)
	retrier, ok := backend.(queue.JobRetrier)
	if !ok || retrier == nil {
		// The instance names no Redis for the queues: there is no job to
		// put back, and the answer says what the operator would find out
		// otherwise.
		return nil, apierr.NewInternalError()
	}

	if err := retrier.RetryJob(ctx, name, jobID); err != nil {
		if errors.Is(err, queue.ErrNotFound) {
			// The queue holds no job that may be tried again: the job was
			// taken away, never was, or waits in a state that is not a
			// finished or delayed one.
			return nil, apierr.NewInvalidParamWithReason("no such job in the queue that can be tried again")
		}
		return nil, err
	}

	return nil, nil
}

// adminQueueRemoveJob takes a job of a queue away.
//
// The rules are the ones of the upstream admin/queue/remove-job endpoint
// (QueueService.queueRemoveJob): the job leaves the list it is in and its
// key is taken away. A job that the queue does not hold is not an error, the
// way the upstream backend keeps silent when BullMQ holds no job of the
// identifier. The upstream backend writes nothing in the log of the
// moderators, and so does the port.
func adminQueueRemoveJob(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	name, err := readQueueNameParam(req)
	if err != nil {
		return nil, err
	}

	jobID, err := readQueueJobIDParam(req)
	if err != nil {
		return nil, err
	}

	if err := queueBackend(req).Remove(ctx, name, jobID); err != nil {
		return nil, err
	}

	return nil, nil
}

// readQueueNameParam reads the name of a queue.
//
// The rules are the ones of the upstream param definitions: the name must be
// the name of a kind of the queues of the upstream backend.
func readQueueNameParam(req *api.Request) (string, error) {
	raw, present := req.Params["queue"]
	if !present {
		return "", apierr.NewInvalidParam()
	}

	name, ok := raw.(string)
	if !ok || !queue.IsType(name) {
		return "", apierr.NewInvalidParam()
	}
	return name, nil
}

// readQueueJobIDParam reads the identifier of a job of a queue.
func readQueueJobIDParam(req *api.Request) (string, error) {
	raw, present := req.Params["jobId"]
	if !present {
		return "", apierr.NewInvalidParam()
	}

	id, ok := raw.(string)
	if !ok || id == "" {
		return "", apierr.NewInvalidParam()
	}
	return id, nil
}

// readQueueSearchParam reads the search text of a list of jobs.
func readQueueSearchParam(req *api.Request) (string, error) {
	raw, present := req.Params["search"]
	if !present || raw == nil {
		return "", nil
	}

	search, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	return search, nil
}

// readQueueStateParams reads the states of the jobs of a queue.
//
// The rules are the ones of the upstream param definition of the
// admin/queue/jobs endpoint: the states are a list of the states of the jobs.
//
// The upstream backend takes the names of the states as the names that its
// own package of the queues uses, and the port takes them with the helper of
// the package of the queues, which knows the names of the states of the
// upstream BullMQ.
func readQueueStateParams(req *api.Request) ([]queue.State, error) {
	raw, present := req.Params["state"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}

	values, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]queue.State, 0, len(values))
	for _, value := range values {
		name, ok := value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		state, ok := queue.StateByName(name)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, state)
	}
	return out, nil
}

// readQueueClearStateParam reads the state of the jobs that the caller takes
// away.
//
// The rules are the ones of the upstream param definition of the
// admin/queue/clear endpoint.
func readQueueClearStateParam(req *api.Request) (string, error) {
	raw, present := req.Params["state"]
	if !present {
		return "", apierr.NewInvalidParam()
	}

	state, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}

	switch state {
	case "*", "completed", "wait", "active", "paused", "prioritized", "delayed", "failed":
		return state, nil
	default:
		return "", apierr.NewInvalidParam()
	}
}
