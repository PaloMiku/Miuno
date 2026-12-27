/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

type noteDelivery struct {
	AuthorID   string              `json:"authorId"`
	Visibility string              `json:"visibility"`
	Activity   activitypub.IObject `json:"activity"`
	TargetIDs  []string            `json:"targetIds"`
	Relay      bool                `json:"relay"`
}

// RecordNoteDelivery snapshots the activity before the note transaction commits.
// In particular, a retry can still read the original activity after an edit or
// deletion of the note, attachments or poll.
func (s *Service) RecordNoteDelivery(ctx context.Context, q *sqlc.Queries, n *sqlc.Note, change note.FederationChange) error {
	var reply, renote *sqlc.Note
	var err error
	if n.ReplyID != nil {
		reply, err = findNote(ctx, q, *n.ReplyID)
		if err != nil {
			return err
		}
	}
	if n.RenoteID != nil {
		renote, err = findNote(ctx, q, *n.RenoteID)
		if err != nil {
			return err
		}
	}

	activity, err := s.noteDeliveryActivity(ctx, q, n, renote, change)
	if err != nil {
		return err
	}

	targetIDs := remoteTargetIDs(n.Mentions, reply, renote)
	if change == note.FederationUpdate && (n.Visibility == "public" || n.Visibility == "home") {
		interactors, err := q.NoteRemoteInteractors(ctx, sqlc.NoteRemoteInteractorsParams{
			NoteID: n.ID,
			UserID: n.UserID,
		})
		if err != nil {
			return fmt.Errorf("federation: read the accounts that interacted with the note: %w", err)
		}
		targetIDs = uniqueTargetIDs(append(targetIDs, interactors...))
	}

	payload, err := json.Marshal(noteDelivery{
		AuthorID:   n.UserID,
		Visibility: string(n.Visibility),
		Activity:   activity,
		TargetIDs:  targetIDs,
		Relay:      change == note.FederationDelete || n.Visibility == "public",
	})
	if err != nil {
		return fmt.Errorf("federation: encode note delivery: %w", err)
	}
	if err := q.NoteFederationEventCreate(ctx, sqlc.NoteFederationEventCreateParams{NoteID: n.ID, Payload: payload}); err != nil {
		return fmt.Errorf("federation: record note delivery: %w", err)
	}
	return nil
}

func (s *Service) noteDeliveryActivity(ctx context.Context, q *sqlc.Queries, n, renote *sqlc.Note, change note.FederationChange) (activitypub.IObject, error) {
	if change == note.FederationDelete {
		return s.deletionActivityOf(n, renote)
	}
	shape, err := s.noteShape(ctx, q, n)
	if err != nil {
		return nil, err
	}
	if change == note.FederationCreate && isPureRenote(n) {
		if renote == nil {
			return nil, errors.New("federation: the renoted note is not there")
		}
		uri := instanceURL(s.cfg) + "/notes/" + renote.ID
		if renote.URI != nil && *renote.URI != "" {
			uri = *renote.URI
		}
		announce, err := s.renderer.RenderAnnounce(uri, shape)
		if err != nil {
			return nil, err
		}
		return s.renderer.AddContext(announce), nil
	}
	document, err := s.renderer.RenderNote(shape, true)
	if err != nil {
		return nil, err
	}
	if change == note.FederationUpdate {
		return s.renderer.AddContext(s.renderer.RenderUpdate(document, n.UserID)), nil
	}
	return s.renderer.AddContext(s.renderer.RenderCreate(document, shape)), nil
}

// noteDeliveryBatch is the number of the events of one claim.
//
// A claim and the acknowledgement of it are two statements for the page
// rather than two for the event, and the accounts the page names are read in
// one query, so the delivery of the notes of the instance goes at the page.
// The number is bounded, so that a page fits in the time the loop gives an
// attempt even when every event of it reaches a slow instance.
const noteDeliveryBatch = 64

// processNoteDeliveries hands the deliveries of the notes that wait to the
// deliverer, and answers whether the queue held any.
//
// The events of one note are ordered: a note that was written and then edited
// or withdrawn is delivered in that order. The claim takes the oldest event of
// every note, so a page never holds two of them.
func (s *Service) processNoteDeliveries(ctx context.Context) (bool, error) {
	token, err := newNoteDeliveryLease()
	if err != nil {
		return false, err
	}

	q := s.queries()
	events, err := q.NoteFederationEventClaim(ctx, sqlc.NoteFederationEventClaimParams{
		LeaseToken: &token,
		Batch:      noteDeliveryBatch,
	})
	if err != nil {
		return false, fmt.Errorf("federation: claim the note deliveries: %w", err)
	}
	if len(events) == 0 {
		return false, nil
	}

	// The work of the page is read before any of it is handed over: the
	// accounts the page names are read in one query, and an event whose work
	// cannot be read is left for another attempt rather than holding the
	// page.
	payloads := make([]noteDelivery, len(events))
	readable := make([]bool, len(events))
	named := make([]string, 0, len(events))

	for i, event := range events {
		if err := json.Unmarshal(event.Payload, &payloads[i]); err != nil {
			s.logger.Error("read the work of a note delivery", "event", event.ID, "error", err)
			continue
		}
		readable[i] = true
		named = append(named, payloads[i].TargetIDs...)
	}

	targets, err := remoteTargetsOf(ctx, q, named)
	if err != nil {
		ids := make([]int64, 0, len(events))
		for _, event := range events {
			ids = append(ids, event.ID)
		}
		s.releaseNoteDeliveries(ctx, q, ids, token)
		return true, fmt.Errorf("federation: read the accounts of the note deliveries: %w", err)
	}
	accounts := make(map[string]*activitypub.RemoteAccount, len(targets))
	for _, target := range targets {
		accounts[target.ID] = target
	}

	delivered := make([]int64, 0, len(events))
	var failure error

	for i, event := range events {
		if !readable[i] {
			s.releaseNoteDeliveries(ctx, q, []int64{event.ID}, token)
			if failure == nil {
				failure = fmt.Errorf("federation: the work of the note delivery %d cannot be read", event.ID)
			}
			continue
		}

		if err := s.enqueueNoteDelivery(ctx, event.ID, payloads[i], accounts); err != nil {
			s.releaseNoteDeliveries(ctx, q, []int64{event.ID}, token)
			if failure == nil {
				failure = fmt.Errorf("federation: queue the note delivery %d: %w", event.ID, err)
			}
			continue
		}

		delivered = append(delivered, event.ID)
	}

	if len(delivered) == 0 {
		return true, failure
	}

	written, err := q.NoteFederationEventAck(ctx, sqlc.NoteFederationEventAckParams{
		IDs:        delivered,
		LeaseToken: &token,
	})
	switch {
	case err != nil:
		if failure == nil {
			failure = fmt.Errorf("federation: acknowledge %d note deliveries: %w", len(delivered), err)
		}
	case written != int64(len(delivered)):
		// A lease that ran out is a delivery that another process makes
		// again; the ones that were written are gone from the table.
		if failure == nil {
			failure = fmt.Errorf("federation: %d of the %d note deliveries were acknowledged", written, len(delivered))
		}
	}

	return true, failure
}

// newNoteDeliveryLease mints the token that tells the events of one claim
// apart from the events of another.
func newNoteDeliveryLease() (string, error) {
	var lease [16]byte
	if _, err := rand.Read(lease[:]); err != nil {
		return "", fmt.Errorf("federation: create note delivery lease: %w", err)
	}
	return hex.EncodeToString(lease[:]), nil
}

// releaseNoteDeliveries puts events that could not be handed over back into
// the queue of the events, so that the loop of the deliveries takes them
// again.
//
// The release is made on a context of its own: the reason an event was not
// handed over is often the end of the time of the attempt, and a release on a
// context that is over releases nothing.
func (s *Service) releaseNoteDeliveries(ctx context.Context, q *sqlc.Queries, ids []int64, token string) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()

	if err := q.NoteFederationEventRelease(releaseCtx, sqlc.NoteFederationEventReleaseParams{
		IDs:        ids,
		LeaseToken: &token,
	}); err != nil {
		s.logger.Error("release the note deliveries", "events", ids, "error", err)
	}
}

// enqueueNoteDelivery hands one event over, with the accounts of the page it
// belongs to read by the caller.
func (s *Service) enqueueNoteDelivery(ctx context.Context, id int64, payload noteDelivery, accounts map[string]*activitypub.RemoteAccount) error {
	targets := make([]*activitypub.RemoteAccount, 0, len(payload.TargetIDs))
	for _, targetID := range payload.TargetIDs {
		if account, ok := accounts[targetID]; ok {
			targets = append(targets, account)
		}
	}

	scope := "note-" + strconv.FormatInt(id, 10)
	if err := s.deliverer.ForEvent(scope).DeliverNote(ctx, payload.AuthorID, payload.Activity, targets, payload.Visibility); err != nil {
		return err
	}
	if !payload.Relay {
		return nil
	}
	inboxes, err := s.deps.FederatedInstances.AcceptedRelayInboxes(ctx)
	if err != nil {
		return err
	}
	return s.deliverer.ForEvent(scope+"-relay").DeliverToRelays(ctx, payload.AuthorID, payload.Activity, inboxes)
}
