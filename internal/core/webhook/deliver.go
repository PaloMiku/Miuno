/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// deliveryTimeout is the time the instance waits for the answer of a webhook.
//
// The upstream backend hands the request to a queue, so the caller of the
// endpoint never waits for it. The port sends the request right away, so it
// has to give up at some point.
const deliveryTimeout = 10 * time.Second

// Deliver sends an event to a webhook.
//
// The rules are the ones of the upstream UserWebhookDeliverProcessorService:
// the request is a post that holds the event, and it names the instance, the
// webhook and the secret of the webhook.
//
// The moment of the last request and its status are written to the webhook,
// which is what the upstream backend does as well.
func (s *Service) Deliver(ctx context.Context, target *sqlc.Webhook, eventType string, content map[string]any) error {
	now := time.Now()
	eventID := mid.AID(now)

	payload := map[string]any{
		"server":    s.cfg.URL,
		"hookId":    target.ID,
		"userId":    target.UserID,
		"eventId":   eventID,
		"createdAt": now.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"type":      eventType,
		"body":      content,
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("webhook: encode the event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.URL, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("webhook: build the request: %w", err)
	}
	req.Header.Set("User-Agent", "Misskey-Hooks")
	req.Header.Set("X-Misskey-Host", s.cfg.Host)
	req.Header.Set("X-Misskey-Hook-Id", target.ID)
	req.Header.Set("X-Misskey-Hook-Secret", target.Secret)
	req.Header.Set("Content-Type", "application/json")

	// The address of the webhook is written by the account, so the request
	// is sent through the guard of the private networks: a webhook that names
	// the address of a service of the machine, or of the network of it, is a
	// webhook that reaches that service.
	allowed := []string{}
	if s.cfg != nil {
		allowed = s.cfg.AllowedPrivateNetworks
	}
	client := &http.Client{
		Timeout: deliveryTimeout,
		Transport: &http.Transport{
			DialContext: netguard.New(allowed).DialContext,
		},
	}
	res, err := client.Do(req)
	if err != nil {
		s.recordDelivery(ctx, target.ID, now, 1)
		// The error of the transport names the address of the webhook, and
		// the address is a secret of the account: the caller hears the
		// reason rather than the address.
		return fmt.Errorf("webhook: send the event: %w", deliveryError(err))
	}
	defer res.Body.Close()
	// The body of the answer is of no use, but it has to be read, so that the
	// connection may be reused.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))

	s.recordDelivery(ctx, target.ID, now, res.StatusCode)

	// The upstream backend takes any answer as a delivery, so a status that
	// is not a success is a notice rather than a failure of the delivery.
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		slog.Default().Warn("a webhook answered with a status that is not a success", "webhookId", target.ID, "event", eventType, "status", res.StatusCode)
	}
	return nil
}

// deliveryError takes the address of the webhook out of the error of a
// request.
func deliveryError(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	return err
}

// DeliverTest sends a test event to a webhook.
//
// The rules are the ones of the upstream WebhookTestService: the body holds a
// note for the events of a note, and a user for the events of a user. The
// values are dummies, which are not in the database.
//
// The upstream backend sends nothing for the events it has not implemented yet.
func (s *Service) DeliverTest(ctx context.Context, target *sqlc.Webhook, eventType string) error {
	content, ok := testContent(eventType)
	if !ok {
		return nil
	}

	return s.Deliver(ctx, target, eventType, content)
}

// recordDelivery writes the moment of the last request and its status to a
// webhook.
//
// The upstream backend writes them as well, even when the request failed.
func (s *Service) recordDelivery(ctx context.Context, webhookID string, sentAt time.Time, status int) {
	code := int32(status)
	err := s.queries.WebhookRecordDelivery(ctx, sqlc.WebhookRecordDeliveryParams{
		ID:           webhookID,
		LatestSentAt: sqlc.At(sentAt),
		LatestStatus: &code,
	})
	if err != nil {
		// The upstream backend writes the moment of the last request in a
		// queue, so a failure of the write does not fail the delivery.
		slog.Default().Warn("the delivery of a webhook was not recorded", "webhookId", webhookID, "error", err)
		return
	}
}

// testContent builds the body of a test event.
//
// The rules are the ones of the upstream WebhookTestService: the body holds a
// note for the events of a note, and a user for the events of a user. The
// values are dummies, which are not in the database.
//
// The second answer tells whether the event has a body at all. The upstream
// backend sends nothing for the events it has not implemented yet.
func testContent(eventType string) (map[string]any, bool) {
	switch eventType {
	case "note":
		return map[string]any{"note": dummyNote(nil)}, true
	case "reply":
		return map[string]any{"note": dummyNote(map[string]any{
			"id":      "dummy-reply-1",
			"replyId": "dummy-note-1",
		})}, true
	case "renote":
		return map[string]any{"note": dummyNote(map[string]any{
			"id":       "dummy-renote-1",
			"renoteId": "dummy-note-1",
			"userId":   "dummy-user-2",
			"text":     nil,
		})}, true
	case "mention":
		return map[string]any{"note": dummyNote(map[string]any{
			"id":       "dummy-mention-1",
			"text":     "@dummy2 This is a mention to you.",
			"mentions": []string{"dummy-user-2"},
		})}, true
	case "follow":
		return map[string]any{"user": dummyUserDetailed("dummy-user-1", "dummy1", "DummyUser1")}, true
	case "followed":
		return map[string]any{"user": dummyUserLite("dummy-user-2", "dummy2", "DummyUser2")}, true
	case "unfollow":
		return map[string]any{"user": dummyUserDetailed("dummy-user-3", "dummy3", "DummyUser3")}, true
	case "channelThreadStatus":
		return map[string]any{
			"channel":  dummyChannel(),
			"note":     dummyNote(nil),
			"operator": dummyUserLite("dummy-user-1", "dummy1", "DummyUser1"),
			"isClosed": true,
		}, true
	case "channelThreadAnswer":
		return map[string]any{
			"channel":  dummyChannel(),
			"note":     dummyNote(nil),
			"operator": dummyUserLite("dummy-user-1", "dummy1", "DummyUser1"),
			"answerId": "dummy-reply-1",
		}, true
	default:
		return nil, false
	}
}

// dummyChannel builds the channel of a test event of a thread.
func dummyChannel() map[string]any {
	return map[string]any{
		"id":                    "dummy-channel-1",
		"name":                  "DummyChannel",
		"color":                 "#86b300",
		"isSensitive":           false,
		"allowRenoteToExternal": true,
		"userId":                "dummy-user-1",
	}
}

// dummyNote builds the note of a test event.
//
// The rules are the ones of the upstream WebhookTestService.
func dummyNote(override map[string]any) map[string]any {
	out := map[string]any{
		"id":                       "dummy-note-1",
		"createdAt":                time.Now().UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"deletedAt":                nil,
		"text":                     "This is a dummy note for testing purposes.",
		"cw":                       nil,
		"userId":                   "dummy-user-1",
		"user":                     dummyUserLite("dummy-user-1", "dummy1", "DummyUser1"),
		"replyId":                  nil,
		"renoteId":                 nil,
		"isHidden":                 false,
		"visibility":               "public",
		"mentions":                 []string{},
		"visibleUserIds":           []string{},
		"fileIds":                  []string{},
		"files":                    []any{},
		"tags":                     []string{},
		"poll":                     nil,
		"emojis":                   []any{},
		"channelId":                nil,
		"channel":                  nil,
		"localOnly":                true,
		"reactionAcceptance":       "likeOnly",
		"reactionEmojis":           map[string]any{},
		"reactions":                map[string]any{},
		"reactionCount":            0,
		"renoteCount":              10,
		"repliesCount":             5,
		"uri":                      nil,
		"url":                      nil,
		"reactionAndUserPairCache": []string{},
		"reply":                    nil,
		"renote":                   nil,
		"myReaction":               nil,
	}
	for key, value := range override {
		out[key] = value
	}
	return out
}

// dummyUserLite builds the user of a test event.
//
// The rules are the ones of the upstream WebhookTestService.
func dummyUserLite(id, username, name string) map[string]any {
	return map[string]any{
		"id":                id,
		"name":              name,
		"username":          username,
		"host":              nil,
		"avatarUrl":         "",
		"avatarBlurhash":    nil,
		"avatarDecorations": []any{},
		"isBot":             false,
		"isCat":             true,
		"emojis":            []any{},
		"onlineStatus":      "active",
		"badgeRoles":        []any{},
	}
}

// dummyUserDetailed builds the user of a test event that holds more fields.
//
// The rules are the ones of the upstream WebhookTestService.
func dummyUserDetailed(id, username, name string) map[string]any {
	out := dummyUserLite(id, username, name)
	out["url"] = nil
	out["uri"] = nil
	out["movedTo"] = nil
	out["alsoKnownAs"] = []string{}
	out["createdAt"] = time.Now().UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
	out["updatedAt"] = nil
	out["lastFetchedAt"] = nil
	out["bannerUrl"] = nil
	out["bannerBlurhash"] = nil
	out["isLocked"] = false
	out["isSilenced"] = false
	out["isSuspended"] = false
	out["description"] = nil
	out["location"] = nil
	out["birthday"] = nil
	out["lang"] = nil
	out["fields"] = []any{}
	out["verifiedLinks"] = []string{}
	out["followersCount"] = 10
	out["followingCount"] = 5
	out["notesCount"] = 30
	out["pinnedNoteIds"] = []string{}
	out["pinnedNotes"] = []any{}
	out["publicReactions"] = true
	out["followersVisibility"] = "public"
	out["followingVisibility"] = "public"
	out["twoFactorEnabled"] = false
	out["usePasswordLessLogin"] = false
	out["securityKeys"] = false
	out["roles"] = []any{}
	out["memo"] = nil
	out["isFollowing"] = false
	out["isFollowed"] = false
	out["hasPendingFollowRequestFromYou"] = false
	out["hasPendingFollowRequestToYou"] = false
	out["isBlocking"] = false
	out["isBlocked"] = false
	out["isMuted"] = false
	out["isRenoteMuted"] = false
	out["notify"] = "none"
	out["withReplies"] = true
	return out
}
