/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/dbqueue"
	"github.com/PaloMiku/miuno/internal/core/draft"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/objectstoragequeue"
	"github.com/PaloMiku/miuno/internal/core/pollqueue"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/relationshipqueue"
	"github.com/PaloMiku/miuno/internal/core/remoteuser"
	"github.com/PaloMiku/miuno/internal/core/schedulqueue"
	"github.com/PaloMiku/miuno/internal/core/systemqueue"
	"github.com/PaloMiku/miuno/internal/core/webfinger"
	"github.com/PaloMiku/miuno/internal/core/webhookqueue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The time that the worker of the delivery waits for the answer of the other
// instance.
//
// The upstream backend sends the requests of the federation with the service
// `HttpRequestService`, which waits thirty seconds for the answer of the
// other instance.
//
// Source: packages/backend/src/core/HttpRequestService.ts
const deliveryTimeout = 30 * time.Second

// Workers holds the workers of the queues of the instance.
//
// The upstream backend holds the workers of the queues in the service
// `QueueProcessorService`, and the port holds them in the service of the
// federation of it, because the workers of the federation need the service of
// the inbox of the instance and the key of the accounts of it.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
type Workers struct {
	// host carries out the jobs of the queues of the instance.
	host *queue.Host

	// logger writes the notices of the workers.
	logger     *slog.Logger
	federation *Service
}

// WorkerOptions are the choices of a caller that starts the workers of the
// queues of the instance.
type WorkerOptions struct {
	// Config is the configuration of the instance.
	Config *config.Config

	// Backend holds the jobs of the queues of the instance.
	Backend queue.Backend

	// Logger writes the notices of the workers.
	Logger *slog.Logger
}

// NewWorkers returns the workers of the queues of the instance.
//
// The upstream backend starts the workers of all the queues of it when the
// backend starts, and the port starts the workers of the queues of the
// federation with it.
//
// The workers hold no worker at all when the instance names no Redis for the
// queues, because the queues of the instance live in the Redis of the
// setting `redisForJobQueue`.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
func (s *Service) NewWorkers(opts WorkerOptions) *Workers {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	w := &Workers{
		logger: logger,
	}

	pool := s.database()
	if opts.Backend == nil || pool == nil || opts.Config == nil {
		return w
	}

	// The queries of the compiler are the ones of the composition root, so
	// that a worker of the federation and an endpoint of the port reach one
	// object when they ask the same question.
	queries := s.deps.Queries
	if queries == nil {
		return w
	}

	policy := &activitypub.SQLDeliveryPolicy{
		Pool:    pool,
		Queries: queries,
		Host:    hostOf(opts.Config),
	}

	requests := &activitypub.RequestService{
		InstanceURL: instanceURL(opts.Config),
		Keys:        &keyStore{pool: pool},
		Client:      s.federationClient(deliveryTimeout),
		Logger:      activitypub.NewLogger(logger),
	}

	metadata := s.metadata
	if metadata == nil {
		metadata = &activitypub.SQLInstanceMetadata{
			Pool:        pool,
			Queries:     queries,
			Client:      s.federationClient(deliveryTimeout),
			InstanceURL: instanceURL(opts.Config),
			Logger:      activitypub.NewLogger(logger),
		}
		s.metadata = metadata
	}
	if s.deps != nil && s.deps.FederatedInstances != nil {
		s.deps.FederatedInstances.WithMetadataRefresher(metadata)
	}

	delivery := &activitypub.DeliveryProcessor{
		Policy:   policy,
		Metadata: metadata,
		Requests: requests,
		Logger:   activitypub.NewLogger(logger),
	}

	// The deliverer of the instance is made before the service of the inbox
	// of the instance, because the actions of the inbox of it deliver the
	// acceptance of a following to the other instance.
	s.deliverer = &activitypub.Deliverer{
		Manager: &activitypub.DeliverManagerService{
			Followers: &activitypub.SQLFollowerStore{Pool: pool, Queries: queries},
			Queue: &activitypub.QueueDeliveryQueue{
				Backend:  opts.Backend,
				Attempts: opts.Config.DeliverJobAttempts(),
			},
		},
		Renderer: &activitypub.Renderer{
			InstanceURL: instanceURL(opts.Config),
			Host:        hostOf(opts.Config),
		},
	}

	// The service of the federation holds the storage of the jobs of the
	// queues, so that the routes of the inbox of the instance put the
	// activities that they receive into the queue of the inbox of it.
	s.backend = opts.Backend

	inbox := &activitypub.InboxProcessor{
		Inbox:    s.inboxService(),
		Policy:   policy,
		Keys:     &activitypub.SQLPublicKeyStore{Pool: pool, Queries: queries},
		Persons:  s.personService(),
		Metadata: metadata,
		Logger:   activitypub.NewLogger(logger),
	}

	w.host = queue.NewHost(opts.Backend, queue.HostOptions{
		Deliver: delivery.Handle,
		Inbox:   inbox.Handle,
		DB: (&dbqueue.Processor{
			Pool:    pool,
			Queries: queries,
			Config:  opts.Config,
			Backups: s.deps.Backups,
		}).Handle,
		Relationship: (&relationshipqueue.Processor{
			Pool:      pool,
			Queries:   queries,
			Config:    opts.Config,
			Deliverer: s,
			Queue:     opts.Backend,
		}).Handle,

		UserWebhookDeliver:   (&webhookqueue.Processor{Pool: pool, Queries: queries, Config: opts.Config}).Handle,
		SystemWebhookDeliver: (&webhookqueue.Processor{Pool: pool, Queries: queries, Config: opts.Config}).Handle,
		PostScheduledNote: (&schedulqueue.Processor{
			Pool:    pool,
			Queries: queries,
			Config:  opts.Config,
			Publish: publishScheduledNote(s.deps.Drafts),
		}).Handle,

		EndedPollNotification: (&pollqueue.Processor{
			Pool:    pool,
			Queries: queries,
			Config:  opts.Config,
			Notify:  notifyOfEndedPoll(s.deps.Notifications),
		}).Handle,

		System: (&systemqueue.Handler{
			Run: runSystemJobOfInstance(pool, queries, opts.Config, logger),
		}).Handle,

		ObjectStorage:      objectstoragequeue.Handle,
		DeliverConcurrency: opts.Config.DeliverJobConcurrency,
		DeliverPerSec:      opts.Config.DeliverJobPerSec,
		InboxConcurrency:   opts.Config.InboxJobConcurrency,
		InboxPerSec:        opts.Config.InboxJobPerSec,
		Logger:             logger,
	})

	// The service of the federation holds the workers of the queues, so that
	// a caller of it may start them and stop them.
	s.workers = w
	w.federation = s

	return w
}

// Workers returns the workers of the queues of the instance.
//
// It answers with nothing when the instance names no Redis for the queues,
// and the instance runs no worker of the queues then.
func (s *Service) Workers() *Workers {
	if s == nil || s.workers == nil {
		return &Workers{}
	}
	return s.workers
}

// queueBackend returns the storage of the jobs of the queues of the instance.
//
// The upstream backend keeps the jobs of the queues in the Redis of the
// setting `redisForJobQueue`, and the port keeps them there too.
//
// It answers with nothing when the instance names no Redis for the queues,
// and the queues of the instance hold no job then.
//
// Source: packages/backend/src/core/QueueService.ts
func (s *Service) queueBackend() queue.Backend {
	if s.backend == nil {
		return nil
	}
	return s.backend
}

// inboxAttempts returns the number of the attempts that may be made for a
// job of the inbox of the instance.
//
// The rules are the ones of the upstream QueueService: the setting
// `inboxJobMaxAttempts` names the number of the attempts, and it is eight
// when the configuration names none.
//
// Source: packages/backend/src/core/QueueService.ts
func (s *Service) inboxAttempts() int {
	if s.cfg == nil {
		return 8
	}
	return s.cfg.InboxJobAttempts()
}

// deliverToRelaysUnconditional delivers the activity to the relay servers
// that accepted the activities of the instance, whatever the visibility of
// the document in it is.
//
// The callers of it name the visibility themselves: the upstream backend
// hands the activity of a change of an account, of a pin of a note and of
// the taking away of a note to the relays without the gate of the
// visibility of a note, because the document in the activity holds no text
// that the visibility of a note would keep back.
//
// Source: packages/backend/src/core/RelayService.ts (deliverToRelays)
func (s *Service) deliverToRelaysUnconditional(ctx context.Context, authorID string, activity activitypub.IObject) error {
	// The relays of the instance are read out of the database of the instance,
	// and the delivery is the work of the queue of it.
	inboxes, err := s.deps.FederatedInstances.AcceptedRelayInboxes(ctx)
	if err != nil {
		return err
	}

	return s.deliverer.DeliverToRelays(ctx, authorID, activity, inboxes)
}

// deletionActivityOf builds the activity that tells the other instances that
// a note of the instance is gone.
//
// The upstream backend wraps the taking back of the sharing into the undo of
// the announce of the note that was shared, and it wraps the taking away of
// any other note into the deletion with the tombstone of the note in it. The
// identifier of a note of this instance is the address of the page of it,
// because the note of this instance holds no address of its own.
//
// Source: packages/backend/src/core/NoteDeleteService.ts
func (s *Service) deletionActivityOf(n *sqlc.Note, renote *sqlc.Note) (activitypub.IObject, error) {
	if isPureRenote(n) && renote != nil {
		uri := instanceURL(s.cfg) + "/notes/" + renote.ID
		if renote.URI != nil && *renote.URI != "" {
			uri = *renote.URI
		}

		announce, err := s.renderer.RenderAnnounce(uri, &activitypub.Note{ID: n.ID, UserID: n.UserID, Visibility: string(n.Visibility)})
		if err != nil {
			return nil, err
		}
		return s.renderer.AddContext(s.renderer.RenderUndo(announce, n.UserID)), nil
	}

	return s.renderer.AddContext(s.renderer.RenderDelete(s.renderer.RenderTombstone(instanceURL(s.cfg)+"/notes/"+n.ID), n.UserID)), nil
}

// remoteTargetIDs returns the IDs of the accounts of the other instances that the
// activity of a note is delivered to.
//
// The upstream backend delivers the activity of a note to the accounts that
// the note mentions, and to the account that wrote the note that it answers
// or that it renotes.
//
// Source: packages/backend/src/core/NoteCreateService.ts
func remoteTargetIDs(mentioned []string, reply, renote *sqlc.Note) []string {
	ids := make([]string, 0, len(mentioned)+2)
	ids = append(ids, mentioned...)

	if reply != nil && reply.UserHost != nil {
		ids = append(ids, reply.UserID)
	}
	if renote != nil && renote.UserHost != nil {
		ids = append(ids, renote.UserID)
	}

	return ids
}

// uniqueTargetIDs drops the empty identifiers and the identifiers that
// repeat, so that an account that is both mentioned and an interactor of a
// note is handed the activity once.
func uniqueTargetIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func remoteTargetsOf(ctx context.Context, q *sqlc.Queries, ids []string) ([]*activitypub.RemoteAccount, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := q.FederationRemoteUsersOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("federation: read the accounts of the other instances: %w", err)
	}

	out := make([]*activitypub.RemoteAccount, 0, len(rows))
	for i := range rows {
		out = append(out, remoteAccountOf(&rows[i]))
	}

	return out, nil
}

// Run carries out the jobs of the queues of the instance until the context is
// done.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
func (w *Workers) Run(ctx context.Context) error {
	if w == nil || w.host == nil {
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var background sync.WaitGroup
	if s := w.federation; s != nil {
		background.Go(func() {
			s.runFederationEvents(runCtx, "note", time.Second, s.processNoteDeliveries)
		})
	}
	err := w.host.Run(runCtx)
	cancel()
	background.Wait()
	return err
}

func (s *Service) runFederationEvents(ctx context.Context, kind string, idle time.Duration, process func(context.Context) (bool, error)) {
	for ctx.Err() == nil {
		attemptCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		processed, err := process(attemptCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			s.logger.Error("deliver federation event", "kind", kind, "error", err)
		}
		if processed {
			continue
		}
		timer := time.NewTimer(idle)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// HostWorkers returns the workers of the host of the queues.
//
// It answers with nothing when the instance names no Redis for the queues,
// and the instance runs no worker of the queues then.
func (w *Workers) HostWorkers() []*queue.Worker {
	if w == nil {
		return nil
	}
	return w.host.Workers()
}

// SetLogger sets the logger of the workers.
//
// The workers of the queues of the instance write their notices through the
// logger of the instance.
func (w *Workers) SetLogger(logger *slog.Logger) {
	if w == nil || logger == nil {
		return
	}
	w.logger = logger
}

// Stop carries out the jobs of the queues of the instance no more.
//
// Source: packages/backend/src/queue/QueueProcessorService.ts
func (w *Workers) Stop(ctx context.Context) error {
	if w == nil || w.host == nil {
		return nil
	}
	return w.host.Stop(ctx)
}

// runSystemJobOfInstance returns the function that carries out the jobs of
// the system of the instance.
//
// The upstream backend has a processor for every job of the system, and the
// port carries out the jobs that it knows and refuses the ones that it does
// not know, the way the workers of the other queues do. The work itself is the
// one of the package of the queue of the system, because a job is a habit of
// the instance rather than a rule of the federation of it.
func runSystemJobOfInstance(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, logger *slog.Logger) func(ctx context.Context, name string) error {
	if logger == nil {
		logger = slog.Default()
	}

	return func(ctx context.Context, name string) error {
		result, err := systemqueue.Run(ctx, pool, queries, cfg, name)
		if err != nil {
			return err
		}

		// The log of a job that touched no row is the only sign of a job
		// that stopped working, so it is written with the reason that it
		// reports rather than nothing.
		if result.Rows > 0 || result.Notified > 0 {
			logger.Info("the job of the system ran", "job", name, "rows", result.Rows, "notified", result.Notified)
		} else {
			logger.Debug("the job of the system touched no row", "job", name, "note", result.Note)
		}
		return nil
	}
}

// notifyOfEndedPoll returns the function that tells the accounts that voted
// for the poll of a note that the poll is over.
//
// The upstream backend tells them with the service of the notifications of
// it, and the port does the same.
func notifyOfEndedPoll(notes *notification.Service) func(ctx context.Context, noteID string) error {
	return func(ctx context.Context, noteID string) error {
		return notes.NotifyOfEndedPoll(ctx, noteID)
	}
}

// publishScheduledNote returns the function that publishes the note of a
// scheduled draft.
//
// The upstream backend publishes it with the service of the drafts of it, and
// the port does the same. The drafts publish through the service of the notes
// of the instance, so that a scheduled note joins the timelines of the
// instance and not the timelines of the process.
func publishScheduledNote(drafts *draft.Service) func(ctx context.Context, draftID string) error {
	return func(ctx context.Context, draftID string) error {
		return drafts.Publish(ctx, draftID)
	}
}

// remoteUserResolver returns the service that resolves the accounts of the
// other instances for the imports of the backups.
//
// The upstream backend resolves them with the service
// `RemoteUserResolveService` in the workers of the import, and the account
// of the instance signs the documents it reads.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) remoteUserResolver() *remoteuser.Service {
	if s == nil || s.cfg == nil {
		return nil
	}

	return &remoteuser.Service{
		Pool:        s.database(),
		Queries:     s.queries(),
		Host:        hostOf(s.cfg),
		InstanceURL: instanceURL(s.cfg),
		WebFinger:   webfinger.NewClient(s.federationClient(deliveryTimeout).client, s.cfg.FederationAllowHTTP),
		Persons:     s.personService(),
	}
}
