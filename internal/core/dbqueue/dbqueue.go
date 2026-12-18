/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package dbqueue carries out the jobs of the instance that write into the
// database of it.
//
// The upstream backend puts the jobs of the deletion of the accounts and of
// the import and of the export of them into the queue of the database, and
// it carries them out with the worker of that queue. The port puts them into
// the same queue, and it carries them out with the same worker.
//
// The rules are the ones of the upstream QueueProcessorService
// (packages/backend/src/queue/QueueProcessorService.ts).
package dbqueue

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/backup"
	"github.com/PaloMiku/miuno/internal/core/deleteaccount"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The names of the jobs that the queue of the database carries out.
//
// The names are the names of the upstream backend, so that a caller of the
// upstream backend may ask for a job that the port does not have.
const (
	// JobDeleteAccount deletes an account of the instance.
	JobDeleteAccount = "deleteAccount"
)

// deleteAccountData is the work of the job that deletes an account.
//
// The rules are the ones of the upstream createDeleteAccountJob of the
// service `QueueService`.
type deleteAccountData struct {
	// User holds the account to delete.
	User struct {
		// ID is the identifier of the account.
		ID string `json:"id"`
	} `json:"user"`
	// Soft tells whether the account is only marked as deleted.
	//
	// The upstream backend deletes the accounts of the other instances
	// softly, because an account that is taken away for good comes back
	// when the other instance federates with the instance again.
	Soft bool `json:"soft"`
}

// Processor carries out the jobs of the queue of the database.
type Processor struct {
	// Pool is the pool of the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Config is the configuration of the instance.
	Config *config.Config

	// Backups carries out the exports and the imports of the accounts.
	Backups *backup.Service
}

// Handle carries out one job of the queue of the database.
//
// The rules are the ones of the upstream worker of the queue of the database:
// it carries out the jobs that it knows and it refuses the ones that it does
// not know, so that a job of another version of the port does not make it
// fail again and again.
func (p *Processor) Handle(ctx context.Context, job *queue.Job) (string, error) {
	if job.Name == JobDeleteAccount {
		if p.Pool == nil {
			return "", fmt.Errorf("dbqueue: the database of the instance is missing")
		}
		return p.deleteAccount(ctx, job)
	}
	if backup.IsJobName(job.Name) {
		return p.backups().HandleJob(ctx, job)
	}
	return "", fmt.Errorf("dbqueue: the job %q is not one of the jobs of the queue of the database", job.Name)
}

// backups returns the service that carries out the exports and the imports.
func (p *Processor) backups() *backup.Service {
	if p.Backups != nil {
		return p.Backups
	}
	return backup.NewService(p.Pool, p.Queries, p.Config)
}

// deleteAccount deletes an account of the instance.
//
// The rules are the ones of the upstream DeleteAccountProcessorService.
func (p *Processor) deleteAccount(ctx context.Context, job *queue.Job) (string, error) {
	var data deleteAccountData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		return "", fmt.Errorf("dbqueue: read the work of the job: %w", err)
	}
	if data.User.ID == "" {
		return "", fmt.Errorf("dbqueue: the job names no account")
	}

	target, err := user.NewService(p.Pool, p.Queries, p.Config).FindByID(ctx, data.User.ID)
	if err != nil {
		return "", fmt.Errorf("dbqueue: read the account of the job: %w", err)
	}
	if target == nil {
		// The account is already gone, so the job has nothing to do.
		return "the account is already gone", nil
	}

	if data.Soft {
		if target.IsDeleted {
			return "the account is already deleted", nil
		}
		if err := p.Queries.UserMarkDeleted(ctx, target.ID); err != nil {
			return "", fmt.Errorf("dbqueue: mark the account as deleted: %w", err)
		}
		return "the account is marked as deleted", nil
	}

	service := deleteaccount.NewService(p.Pool, p.Queries, p.Config)
	if err := service.Purge(ctx, target); err != nil {
		return "", fmt.Errorf("dbqueue: delete the account: %w", err)
	}
	return "the account is deleted", nil
}
