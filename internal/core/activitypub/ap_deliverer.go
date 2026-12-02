/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"encoding/json"
	"fmt"
)

// Deliverer delivers the activities of the instance to the other instances.
//
// The upstream backend delivers them with the service
// `ApDeliverManagerService`, which collects the inboxes of the delivery and
// puts the deliveries into the queue of the delivery.
//
// The port holds the manager of the delivery in the service of it, so that
// the callers of it need not know of the manager.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
type Deliverer struct {
	// Manager collects the inboxes of the delivery and puts the deliveries
	// into the queue of the delivery.
	Manager *DeliverManagerService

	// Renderer builds the activities of the delivery.
	Renderer *Renderer
}

// ForEvent scopes enqueue deduplication to one persisted activity and its
// recipients. The shared deliverer is unchanged for other activities.
func (d *Deliverer) ForEvent(eventID string) *Deliverer {
	if d == nil || d.Manager == nil {
		return d
	}
	queue, ok := d.Manager.Queue.(*QueueDeliveryQueue)
	if !ok {
		return d
	}
	scoped := *queue
	scoped.eventID = eventID
	manager := *d.Manager
	manager.Queue = &scoped
	return &Deliverer{Manager: &manager, Renderer: d.Renderer}
}

// DeliverToFollowers delivers an activity to the followers of an account of
// the instance.
//
// The upstream backend delivers it to the shared inbox of the instance of the
// follower when the follower has one, and to the inbox of the follower
// otherwise.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (d *Deliverer) DeliverToFollowers(ctx context.Context, actor string, activity IObject) error {
	if d == nil || d.Manager == nil {
		return newAPError("the manager of the delivery is missing")
	}
	return d.Manager.DeliverToFollowers(ctx, actor, activity)
}

// DeliverToUser delivers an activity to an account of another instance.
//
// The upstream backend delivers it to the shared inbox of the instance of the
// account when the account has one, and to the inbox of the account
// otherwise.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (d *Deliverer) DeliverToUser(ctx context.Context, actor string, activity IObject, to *RemoteAccount) error {
	if d == nil || d.Manager == nil {
		return newAPError("the manager of the delivery is missing")
	}
	return d.Manager.DeliverToUser(ctx, actor, activity, to)
}

// DeliverToUsers delivers an activity to the accounts of the other instances.
//
// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
func (d *Deliverer) DeliverToUsers(ctx context.Context, actor string, activity IObject, targets []*RemoteAccount) error {
	if d == nil || d.Manager == nil {
		return newAPError("the manager of the delivery is missing")
	}
	return d.Manager.DeliverToUsers(ctx, actor, activity, targets)
}

// DeliverAccept delivers the acceptance of the following of an account of
// another instance.
//
// The upstream backend accepts the following of an account of another
// instance with the activity of the accepting, and it delivers it to the
// inbox of the account.
//
// Source: packages/backend/src/core/UserFollowingService.ts
func (d *Deliverer) DeliverAccept(ctx context.Context, follower *RemoteAccount, followeeID string, requestID string) error {
	if d == nil || d.Manager == nil || d.Renderer == nil {
		return newAPError("the manager of the delivery is missing")
	}
	if follower == nil || follower.Inbox == "" {
		return newAPError("the account of the other instance holds no inbox")
	}

	// The upstream backend renders the acceptance with the following in it,
	// so that the other instance knows which following was accepted.
	follow := d.Renderer.RenderFollow(follower.ID, follower.URI, followeeID, d.Renderer.userURI(followeeID), requestID)
	accept := d.Renderer.RenderAccept(follow, followeeID)

	document := d.Renderer.AddContext(accept)

	body, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("activitypub: read the activity of the acceptance: %w", err)
	}

	return d.Manager.Queue.AddDelivery(ctx, DeliverJobData{
		UserID:        followeeID,
		Content:       string(body),
		Digest:        digestOfContent(string(body)),
		To:            follower.Inbox,
		IsSharedInbox: false,
	})
}

// DeliverVote delivers the vote of a question to the account that wrote the
// question.
//
// The upstream backend writes the vote of a question as the creation of a
// note that answers the question, because the instances of the other
// networks read a vote of a question as a note that answers it, and it
// delivers it to the inbox of the account that wrote the question alone.
//
// Source: packages/backend/src/server/api/endpoints/notes/polls/vote.ts
func (d *Deliverer) DeliverVote(ctx context.Context, voterID string, voteID string, choice int,
	choices []string, noteURI string, ownerURI string, ownerInbox string) error {
	if d == nil || d.Manager == nil || d.Manager.Queue == nil || d.Renderer == nil {
		return newAPError("the manager of the delivery is missing")
	}
	if ownerInbox == "" {
		return newAPError("the account that wrote the question holds no inbox")
	}

	activity := d.Renderer.RenderVote(voterID, voteID, choice, &Poll{Choices: choices}, noteURI, ownerURI)
	document := d.Renderer.AddContext(activity)

	body, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("activitypub: read the activity of the vote: %w", err)
	}

	// The upstream backend delivers the vote to the inbox of the account
	// that wrote the question, and it names the inbox as an inbox of an
	// account rather than the inbox that an instance shares.
	return d.Manager.Queue.AddDelivery(ctx, DeliverJobData{
		UserID:        voterID,
		Content:       string(body),
		Digest:        digestOfContent(string(body)),
		To:            ownerInbox,
		IsSharedInbox: false,
	})
}

// DeliverToRelays delivers an activity to the relay servers that accepted the
// activities of the instance.
//
// The upstream backend copies the activity, gives the copy the audience of the
// public when it holds none, signs it with the account of the sender, and
// delivers it to the inbox of every relay of the list. The inbox of a relay is
// an inbox of its own rather than the inbox of an account, so the delivery is
// not the shared inbox of an instance.
//
// The upstream backend delivers the same body to every relay, and so does the
// port: the relays are read for every delivery because a relay that answered
// late must not wait for the next note.
//
// Source: packages/backend/src/core/RelayService.ts (deliverToRelays)
func (d *Deliverer) DeliverToRelays(ctx context.Context, senderID string, activity IObject, inboxes []string) error {
	if d == nil || d.Manager == nil || d.Manager.Queue == nil {
		return newAPError("the manager of the delivery is missing")
	}
	if len(inboxes) == 0 {
		return nil
	}

	// The upstream backend gives the activity the audience of the public when
	// it holds none, because a relay that is sent an activity without an
	// audience reads it as an activity for nobody.
	delivery := IObject{}
	for key, value := range activity {
		delivery[key] = value
	}
	if delivery["to"] == nil {
		delivery["to"] = []any{PublicCollection}
	}

	body, err := json.Marshal(delivery)
	if err != nil {
		return fmt.Errorf("activitypub: read the activity of the relay: %w", err)
	}

	jobs := make([]DeliverJobData, 0, len(inboxes))
	for _, inbox := range inboxes {
		if inbox == "" {
			continue
		}
		jobs = append(jobs, DeliverJobData{
			UserID:        senderID,
			Content:       string(body),
			Digest:        digestOfContent(string(body)),
			To:            inbox,
			IsSharedInbox: false,
		})
	}
	return d.Manager.Queue.AddDeliveries(ctx, jobs)
}

// DeliverReject delivers the refusal of the following of an account of
// another instance.
//
// The upstream backend refuses the follow of an account of another instance
// with the activity of the refusal, and it delivers it to the inbox of the
// account, so that the other instance stops asking.
//
// Source: packages/backend/src/core/UserFollowingService.ts (deliverReject)
func (d *Deliverer) DeliverReject(ctx context.Context, follower *RemoteAccount, followeeID string, requestID string) error {
	if d == nil || d.Manager == nil || d.Renderer == nil {
		return newAPError("the manager of the delivery is missing")
	}
	if follower == nil || follower.Inbox == "" {
		return newAPError("the account of the other instance holds no inbox")
	}

	// The upstream backend renders the refusal with the following in it, so
	// that the other instance knows which following was refused.
	follow := d.Renderer.RenderFollow(follower.ID, follower.URI, followeeID, d.Renderer.userURI(followeeID), requestID)
	reject := d.Renderer.RenderReject(follow, followeeID)

	document := d.Renderer.AddContext(reject)

	body, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("activitypub: read the activity of the refusal: %w", err)
	}

	return d.Manager.Queue.AddDelivery(ctx, DeliverJobData{
		UserID:        followeeID,
		Content:       string(body),
		Digest:        digestOfContent(string(body)),
		To:            follower.Inbox,
		IsSharedInbox: false,
	})
}
