/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package relationshipqueue carries out the jobs of the instance that change
// the relations of the accounts of it.
//
// The upstream backend puts the jobs of the follows and of the unfollows into
// the queue of the relations, and it carries them out with the worker of that
// queue. The port puts them into the same queue, and it carries them out
// with the same worker.
//
// The rules are the ones of the upstream RelationshipProcessorService
// (packages/backend/src/queue/processors/RelationshipProcessorService.ts).
package relationshipqueue

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The names of the jobs that the queue of the relations carries out.
//
// The names are the names of the upstream backend, so that a caller of the
// upstream backend may ask for a job that the port does not have.
const (
	// JobFollow makes an account follow another one.
	JobFollow = "follow"

	// JobUnfollow makes an account stop following another one.
	JobUnfollow = "unfollow"
)

// jobData is the work of the job of the queue of the relations.
//
// The rules are the ones of the upstream generateRelationshipJobData of the
// service `QueueService`.
type jobData struct {
	// From holds the account that follows.
	From struct {
		// ID is the identifier of the account.
		ID string `json:"id"`
	} `json:"from"`
	// To holds the account that is followed.
	To struct {
		// ID is the identifier of the account.
		ID string `json:"id"`
	} `json:"to"`
	// RequestID is the identifier of the request of the follow, and it is
	// empty when the follow needs no approval.
	RequestID *string `json:"requestId"`
	// Silent keeps the events of the stream quiet.
	Silent bool `json:"silent"`
	// WithReplies tells whether the follower wants the replies of the
	// followee as well.
	WithReplies *bool `json:"withReplies"`
}

// Processor carries out the jobs of the queue of the relations.
type Processor struct {
	// Pool is the pool of the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Config is the configuration of the instance.
	Config *config.Config

	// Deliverer delivers the activities of the relations, and Queue holds
	// the jobs of the hooks of them. Both are handed by the workers of the
	// federation, which are the only caller of the processor.
	Deliverer following.Deliverer
	Queue     queue.Backend
}

// Handle carries out one job of the queue of the relations.
//
// The rules are the ones of the upstream worker of the queue of the
// relations: it carries out the jobs that it knows and it refuses the ones
// that it does not know, so that a job of another version of the port does
// not make it fail again and again.
func (p *Processor) Handle(ctx context.Context, job *queue.Job) (string, error) {
	if p.Pool == nil {
		return "", fmt.Errorf("relationshipqueue: the database of the instance is missing")
	}

	switch job.Name {
	case JobFollow:
		return p.follow(ctx, job)
	case JobUnfollow:
		return p.unfollow(ctx, job)
	}
	return "", fmt.Errorf("relationshipqueue: the job %q is not one of the jobs of the queue of the relations", job.Name)
}

// follow makes an account follow another one.
//
// The rules are the ones of the upstream processFollow of the service
// `RelationshipProcessorService`.
func (p *Processor) follow(ctx context.Context, job *queue.Job) (string, error) {
	var data jobData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		return "", fmt.Errorf("relationshipqueue: read the work of the job: %w", err)
	}

	accounts := user.NewService(p.Pool, p.Queries, p.Config)

	follower, err := accounts.FindByID(ctx, data.From.ID)
	if err != nil {
		return "", fmt.Errorf("relationshipqueue: read the account that follows: %w", err)
	}
	if follower == nil {
		return "", fmt.Errorf("relationshipqueue: the account that follows is not there")
	}

	followee, err := accounts.FindByID(ctx, data.To.ID)
	if err != nil {
		return "", fmt.Errorf("relationshipqueue: read the account that is followed: %w", err)
	}
	if followee == nil {
		return "", fmt.Errorf("relationshipqueue: the account that is followed is not there")
	}

	service := following.NewService(p.Pool, p.Queries, p.Config, following.WithDeliverer(p.Deliverer), following.WithQueue(p.Queue))
	if _, err := service.Follow(ctx, follower, followee, following.FollowOptions{
		WithReplies: data.WithReplies,
		Silent:      data.Silent,
	}); err != nil {
		return "", fmt.Errorf("relationshipqueue: follow: %w", err)
	}
	return "ok", nil
}

// unfollow makes an account stop following another one.
//
// The rules are the ones of the upstream processUnfollow of the service
// `RelationshipProcessorService`.
func (p *Processor) unfollow(ctx context.Context, job *queue.Job) (string, error) {
	var data jobData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		return "", fmt.Errorf("relationshipqueue: read the work of the job: %w", err)
	}

	accounts := user.NewService(p.Pool, p.Queries, p.Config)

	follower, err := accounts.FindByID(ctx, data.From.ID)
	if err != nil {
		return "", fmt.Errorf("relationshipqueue: read the account that follows: %w", err)
	}
	if follower == nil {
		return "", fmt.Errorf("relationshipqueue: the account that follows is not there")
	}

	followee, err := accounts.FindByID(ctx, data.To.ID)
	if err != nil {
		return "", fmt.Errorf("relationshipqueue: read the account that is followed: %w", err)
	}
	if followee == nil {
		return "", fmt.Errorf("relationshipqueue: the account that is followed is not there")
	}

	service := following.NewService(p.Pool, p.Queries, p.Config, following.WithDeliverer(p.Deliverer), following.WithQueue(p.Queue))
	if err := service.Unfollow(ctx, follower, followee, data.Silent); err != nil {
		return "", fmt.Errorf("relationshipqueue: unfollow: %w", err)
	}
	return "ok", nil
}
