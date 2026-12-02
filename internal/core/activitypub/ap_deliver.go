/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/core/queue"
)

// DeliverQueue is the name of the queue of the delivery.
//
// The upstream backend holds the deliveries of the instance in the queue of
// BullMQ that it names `deliver`, and the port keeps the name, so that a
// client of the upstream backend may ask for the queue of it.
//
// Source: packages/backend/src/core/QueueService.ts
const DeliverQueue = "deliver"

// DeliverJobMaxAttempts is the number of the attempts that a delivery may be
// made.
//
// The upstream backend holds the number of the attempts of the delivery in
// the setting `deliverJobMaxAttempts`, and it falls back to twelve when the
// setting holds none.
//
// Source: packages/backend/src/core/QueueService.ts
const DeliverJobMaxAttempts = 12

// DeliverJobData is the work of one delivery.
//
// The upstream backend holds it as the type `DeliverJobData`, and it puts it
// into the queue of the delivery.
//
// Source: packages/backend/src/queue/types.ts
type DeliverJobData struct {
	// UserID is the identifier of the account of the instance that sends the
	// activity.
	//
	// The upstream backend holds the account of the sender as the thin user
	// of it, which holds the identifier of it alone, because the account is
	// read out of the database of the instance again when the delivery is
	// made.
	UserID string `json:"userId"`

	// Content is the body of the activity, as the text of the JSON of it.
	//
	// The upstream backend writes the activity into the data of the job as
	// the text of the JSON of it, and it writes it again into the body of
	// the request, so that the two of them are the same.
	Content string `json:"content"`

	// Digest is the digest of the body of the activity.
	//
	// The upstream backend writes the digest of the body into the data of
	// the job, so that the worker of the queue does not have to read the
	// body again to compute it.
	Digest string `json:"digest"`

	// To is the address of the inbox of the other instance.
	To string `json:"to"`

	// IsSharedInbox tells that the inbox is the shared inbox of the
	// instance of the other instance.
	IsSharedInbox bool `json:"isSharedInbox"`
}

// FollowerInbox is the inbox of a remote account that follows an account of
// the instance.
//
// The upstream backend reads it out of the table of the relations of the
// instance, and it reads the shared inbox of it as well, because the shared
// inbox of an instance serves the activities of all of its accounts.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type FollowerInbox struct {
	// Inbox is the address of the inbox of the follower.
	Inbox string

	// SharedInbox is the address of the shared inbox of the instance of the
	// follower, and it holds nothing when the instance of the follower has
	// no shared inbox.
	SharedInbox *string
}

// FollowerStore reads the inboxes of the accounts of the other instances that
// follow an account of the instance.
//
// The upstream backend reads them out of the table of the relations of the
// instance, and it keeps them beside the relation, so that a query may read
// them without joining the table of the accounts.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type FollowerStore interface {
	// FindFollowerInboxes returns the inboxes of the accounts of the other
	// instances that follow the account with the identifier.
	FindFollowerInboxes(ctx context.Context, followeeID string) ([]FollowerInbox, error)
}

// DeliveryQueue puts the deliveries of the instance into the queue of the
// delivery.
//
// The upstream backend puts them into the queue of BullMQ of it with the
// service `QueueService`, and the port takes the queue of the instance, so
// that the worker of the delivery signs the request and sends it.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type DeliveryQueue interface {
	// AddDelivery puts one delivery into the queue of the delivery.
	AddDelivery(ctx context.Context, data DeliverJobData) error
	// AddDeliveries puts a list of deliveries into the queue of the
	// delivery. The caller that holds more than one delivery asks for the
	// list, and the queue that takes a list takes it in one round trip to
	// the storage.
	AddDeliveries(ctx context.Context, jobs []DeliverJobData) error
}

// QueueDeliveryQueue puts the deliveries into the queue of the instance.
//
// The upstream backend puts them into the queue of BullMQ of it, and the port
// uses the queue of the instance, which holds the jobs of the queues in
// Redis.
//
// Source: packages/backend/src/core/QueueService.ts
type QueueDeliveryQueue struct {
	// Backend holds the jobs of the queues of the instance.
	Backend queue.Backend

	// Attempts is the number of the attempts that a delivery may be made.
	Attempts int

	eventID string
}

// AddDelivery puts one delivery into the queue of the delivery.
//
// The upstream backend names the job of the delivery after the host it
// delivers to, so that an operator may tell the deliveries of the hosts from
// each other in the list of the jobs of the queue.
//
// Source: packages/backend/src/core/QueueService.ts
func (q *QueueDeliveryQueue) AddDelivery(ctx context.Context, data DeliverJobData) error {
	if q == nil || q.Backend == nil {
		return newAPError("the queue of the instance is missing")
	}

	attempts := q.Attempts
	if attempts <= 0 {
		attempts = DeliverJobMaxAttempts
	}

	_, err := q.Backend.Add(ctx, DeliverQueue, deliveryJobName(data.To), data, queue.Options{
		Attempts: attempts,
	})
	return err
}

// AddDeliveries puts a list of deliveries into the queue of the delivery.
//
// The deliveries of one activity go to one inbox each, and a queue that
// takes a list takes them in one round trip to the storage rather than in
// one round trip each: a note that reaches a hundred instances is one ask
// of the storage instead of a hundred of them.
func (q *QueueDeliveryQueue) AddDeliveries(ctx context.Context, jobs []DeliverJobData) error {
	if q == nil || q.Backend == nil {
		return newAPError("the queue of the instance is missing")
	}
	if len(jobs) == 0 {
		return nil
	}

	attempts := q.Attempts
	if attempts <= 0 {
		attempts = DeliverJobMaxAttempts
	}

	if batcher, ok := q.Backend.(queue.BatchAdder); ok {
		batch := make([]queue.Batch, len(jobs))
		for i, data := range jobs {
			batch[i] = queue.Batch{Name: deliveryJobName(data.To), Data: data}
			if q.eventID != "" {
				batch[i].DeduplicationKey = q.eventID + ":" + digestOfContent(data.To+"\n"+data.Digest)
			}
		}
		return batcher.AddMany(ctx, DeliverQueue, batch, queue.Options{Attempts: attempts})
	}

	for _, data := range jobs {
		if _, err := q.Backend.Add(ctx, DeliverQueue, deliveryJobName(data.To), data, queue.Options{
			Attempts: attempts,
		}); err != nil {
			return err
		}
	}
	return nil
}

// deliveryJobName returns the name of the job of a delivery.
//
// The upstream backend takes the scheme and the path of the inbox off the
// name of the job, so that the name of it is the host of the inbox.
//
// Source: packages/backend/src/core/QueueService.ts
func deliveryJobName(to string) string {
	return strings.ReplaceAll(strings.ReplaceAll(to, "https://", ""), "/inbox", "")
}

// digestOfContent returns the digest of the body of a delivery.
//
// The upstream backend writes the digest of the body into the data of the
// job of the delivery, so that the worker of the queue does not have to read
// the body again to compute it.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func digestOfContent(content string) string {
	return httpsig.Digest([]byte(content))
}

// DeliverManager collects the inboxes that an activity is delivered to.
//
// The upstream backend holds it as the class `DeliverManager` of the service
// `ApDeliverManagerService`, and it collects the recipes of the delivery in
// it, so that a caller may add the followers of an account and the accounts
// that an activity names, and let it work out the inboxes.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type DeliverManager struct {
	// actor is the identifier of the account of the instance that sends the
	// activity.
	actor string

	// activity is the activity that is delivered, and it holds nothing when
	// the delivery is of nothing.
	activity IActivity

	// recipes are the ways the activity is delivered.
	recipes []deliverRecipe

	// followers reads the inboxes of the accounts of the other instances
	// that follow the account of the sender.
	followers FollowerStore

	// queue puts the deliveries into the queue of the delivery.
	queue DeliveryQueue
}

// deliverRecipe is one way the activity is delivered.
//
// The upstream backend holds the recipes in the type `IRecipe`, and it has
// two kinds of them: the delivery to the followers of the account of the
// sender, and the delivery to a named account.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type deliverRecipe struct {
	// kind tells which kind of the recipe this is.
	kind string

	// to is the account that the activity is delivered to, and it holds
	// nothing when the recipe is the delivery to the followers.
	to *RemoteAccount
}

// The kinds of the recipes of the delivery.
//
// The upstream backend writes them as the names of the kinds of the recipes,
// and it tells them apart by the name of the kind.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
const (
	// deliverRecipeFollowers is the delivery to the followers of the
	// account of the sender.
	deliverRecipeFollowers = "Followers"

	// deliverRecipeDirect is the delivery to a named account.
	deliverRecipeDirect = "Direct"
)

// DeliverManagerService delivers the activities of the instance to the other
// instances.
//
// The upstream backend delivers them with the service
// `ApDeliverManagerService`, which collects the inboxes of the delivery and
// puts the deliveries into the queue of the instance.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type DeliverManagerService struct {
	// Followers reads the inboxes of the accounts of the other instances
	// that follow an account of the instance.
	Followers FollowerStore

	// Queue puts the deliveries into the queue of the delivery.
	Queue DeliveryQueue
}

// DeliverToFollowers delivers an activity to the followers of an account of
// the instance.
//
// The upstream backend reads the inboxes of the followers out of the table of
// the relations of the instance, and it prefers the shared inbox of the
// instance of the follower over the inbox of the account of it.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (s *DeliverManagerService) DeliverToFollowers(ctx context.Context, actor string, activity IActivity) error {
	manager := s.createManager(actor, activity)
	manager.AddFollowersRecipe()
	return manager.Execute(ctx)
}

// DeliverToUser delivers an activity to an account of another instance.
//
// The upstream backend delivers it to the shared inbox of the instance of the
// account when the account has one, and it delivers it to the inbox of the
// account otherwise.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (s *DeliverManagerService) DeliverToUser(ctx context.Context, actor string, activity IActivity, to *RemoteAccount) error {
	manager := s.createManager(actor, activity)
	manager.AddDirectRecipe(to)
	return manager.Execute(ctx)
}

// DeliverToUsers delivers an activity to the accounts of the other instances.
//
// The upstream backend adds a recipe for every account of the list, and the
// manager of it removes the duplicates.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (s *DeliverManagerService) DeliverToUsers(ctx context.Context, actor string, activity IActivity, targets []*RemoteAccount) error {
	manager := s.createManager(actor, activity)
	for _, to := range targets {
		manager.AddDirectRecipe(to)
	}
	return manager.Execute(ctx)
}

// createManager returns a manager of the delivery of an activity.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (s *DeliverManagerService) createManager(actor string, activity IActivity) *DeliverManager {
	return &DeliverManager{
		actor:     actor,
		activity:  activity,
		followers: s.Followers,
		queue:     s.Queue,
	}
}

// AddFollowersRecipe adds the delivery to the followers of the account of
// the sender.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (m *DeliverManager) AddFollowersRecipe() {
	m.AddRecipe(deliverRecipe{kind: deliverRecipeFollowers})
}

// AddDirectRecipe adds the delivery to an account of another instance.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (m *DeliverManager) AddDirectRecipe(to *RemoteAccount) {
	if to == nil {
		return
	}
	m.AddRecipe(deliverRecipe{kind: deliverRecipeDirect, to: to})
}

// AddRecipe adds a recipe of the delivery.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (m *DeliverManager) AddRecipe(recipe deliverRecipe) {
	m.recipes = append(m.recipes, recipe)
}

// Execute puts the deliveries of the manager into the queue of the delivery.
//
// The upstream backend works out the inboxes of the delivery out of the
// recipes of it, and it puts one delivery into the queue for every inbox.
//
// The upstream backend works out the recipes of the followers first, so that
// the shared inbox of an instance is not delivered to twice when one of the
// accounts of the instance is named by a recipe of a named account.
//
// The upstream backend prefers the shared inbox of the instance of a
// follower over the inbox of the account of it, and it marks the shared
// inbox in the list of the inboxes.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (m *DeliverManager) Execute(ctx context.Context) error {
	if m.queue == nil {
		return newAPError("the queue of the delivery is missing")
	}

	inboxes := map[string]bool{}

	if m.hasFollowersRecipe() {
		if m.followers == nil {
			return newAPError("the store of the followers is missing")
		}

		followers, err := m.followers.FindFollowerInboxes(ctx, m.actor)
		if err != nil {
			return err
		}

		for _, follower := range followers {
			inbox := follower.Inbox
			shared := false
			if follower.SharedInbox != nil && *follower.SharedInbox != "" {
				inbox = *follower.SharedInbox
				shared = true
			}
			if inbox == "" {
				continue
			}
			inboxes[inbox] = shared
		}
	}

	for _, recipe := range m.recipes {
		if recipe.kind != deliverRecipeDirect || recipe.to == nil {
			continue
		}

		// The upstream backend does not deliver to the inbox of an account
		// of an instance that it already delivered to through the shared
		// inbox of that instance.
		if recipe.to.SharedInbox != nil && *recipe.to.SharedInbox != "" {
			if _, found := inboxes[*recipe.to.SharedInbox]; found {
				continue
			}
		}

		if recipe.to.Inbox == "" {
			continue
		}

		inboxes[recipe.to.Inbox] = false
	}

	content, err := m.content()
	if err != nil {
		return err
	}
	if content == "" {
		return nil
	}

	digest := digestOfContent(content)

	// The deliveries are put into the queue together: the queue of the
	// instance takes a list of them in one round trip to the storage, and
	// the caller that holds one delivery holds the ask of it alone.
	jobs := make([]DeliverJobData, 0, len(inboxes))
	for inbox, shared := range inboxes {
		jobs = append(jobs, DeliverJobData{
			UserID:        m.actor,
			Content:       content,
			Digest:        digest,
			To:            inbox,
			IsSharedInbox: shared,
		})
	}
	return m.queue.AddDeliveries(ctx, jobs)
}

// hasFollowersRecipe reports whether the manager has a recipe of the
// delivery to the followers of the account of the sender.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (m *DeliverManager) hasFollowersRecipe() bool {
	for _, recipe := range m.recipes {
		if recipe.kind == deliverRecipeFollowers {
			return true
		}
	}
	return false
}

// content returns the body of the activity of the delivery.
//
// The upstream backend writes the activity into the body of the delivery as
// the text of the JSON of it.
//
// Source: packages/backend/src/core/QueueService.ts
func (m *DeliverManager) content() (string, error) {
	if m.activity == nil {
		return "", nil
	}

	raw, err := json.Marshal(m.activity)
	if err != nil {
		return "", err
	}

	return string(raw), nil
}
