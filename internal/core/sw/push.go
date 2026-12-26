/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package sw

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/notesummary"
	"github.com/PaloMiku/miuno/internal/webpush"
)

// The kinds of the messages of the browser.
//
// The rules are the ones of the upstream PushNotificationService, which sends
// the notifications of the accounts and the news that they read them all.
const (
	// KindNotification is the message of a notification.
	KindNotification = "notification"
	// KindNewChatMessage is the message of a chat message that stayed
	// unread.
	KindNewChatMessage = "newChatMessage"
	// KindReadAllNotifications is the message that tells the browser that the
	// account read all of its notifications.
	KindReadAllNotifications = "readAllNotifications"
)

// The sender of the messages of the browser.
//
// The services of the instance hold a sender of their own, built with the
// networks the configuration of the instance allows through the guard. A
// sender that the tests set with SetSender takes the place of the one the
// service holds, for the messages of the browser go to a server of their own.
var (
	// senderMu keeps the sender of the tests safe.
	senderMu sync.RWMutex
	// senderOfTheTests sends the messages of the browser in the place of the
	// sender the service holds, and it is nil when no test set it.
	senderOfTheTests *webpush.Sender
)

// currentSender returns the sender of the messages of the browser.
func currentSender(own *webpush.Sender) *webpush.Sender {
	senderMu.RLock()
	defer senderMu.RUnlock()

	if senderOfTheTests != nil {
		return senderOfTheTests
	}
	return own
}

// FindByUser returns the subscriptions of an account.
//
// The rules are the ones of the upstream PushNotificationService, which sends
// the messages of the browser to every subscription of the account.
func (s *Service) FindByUser(ctx context.Context, userID string) ([]sqlc.SwSubscription, error) {
	rows, err := s.queries.SwSubscriptionOfUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("sw: read the subscriptions: %w", err)
	}
	return rows, nil
}

// presenceQuietsPush answers whether the presence the account chose holds
// the messages of the notifications back.
//
// The account that chose 请勿打扰 asked for the silence of the push and of
// the sound, with the notifications of its list untouched. The account that
// hid itself is quiet for the same reason a sleeping browser is: a push that
// wakes a device tells the world the account is there.
func (s *Service) presenceQuietsPush(ctx context.Context, userID string) (bool, error) {
	presence, err := s.queries.UserStatusPresence(ctx, userID)
	if err != nil {
		return false, err
	}
	switch presence {
	case sqlc.PresenceDND, sqlc.PresenceInvisibility:
		return true, nil
	}
	return false, nil
}

// Push sends a message to the browsers of an account.
//
// The rules are the ones of the upstream PushNotificationService.pushNotification:
// the service worker of the instance must be on, the instance must name the
// keys of the application, and every subscription of the account that is an
// address of the web gets the message.
//
// A browser that is gone takes its subscription away.
//
// An account that chose the presence 请勿打扰 receives no message of a
// notification: the notification still lands in its list, only the push of
// it is held back. An account that hid itself is held back the same way, for
// a browser that wakes up on a push betrays the account that hid itself.
func (s *Service) Push(ctx context.Context, userID, kind string, body any) error {
	if kind == KindNotification {
		quiet, err := s.presenceQuietsPush(ctx, userID)
		if err != nil {
			// A read that fails holds no account back: the failure of the
			// status is not a wish of the account.
			quiet = false
		}
		if quiet {
			return nil
		}
	}
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return err
	}

	// The upstream backend sends no message at all when the service worker
	// of the instance is off or when the instance names no key of the
	// application.
	if !instance.EnableServiceWorker || instance.SwPublicKey == nil || instance.SwPrivateKey == nil {
		return nil
	}

	subscriptions, err := s.FindByUser(ctx, userID)
	if err != nil {
		return err
	}
	if len(subscriptions) == 0 {
		return nil
	}

	// The permissions of the access tokens that own subscriptions decide
	// which messages those subscriptions receive.
	tokenIDs := make([]string, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		if subscription.AccessTokenID != nil {
			tokenIDs = append(tokenIDs, *subscription.AccessTokenID)
		}
	}
	permissions := map[string][]string{}
	if len(tokenIDs) > 0 {
		rows, err := s.queries.AccessTokenPushPermissions(ctx, tokenIDs)
		if err != nil {
			return fmt.Errorf("sw: read the permissions of the access tokens: %w", err)
		}
		for _, row := range rows {
			if row.AppID != nil {
				permissions[row.ID] = row.AppPermission
			} else {
				permissions[row.ID] = row.Permission
			}
		}
	}
	required := requiredPushPermission(kind)

	message := map[string]any{
		"type":     kind,
		"userId":   userID,
		"dateTime": time.Now().UnixMilli(),
	}
	if kind == KindNotification || kind == KindNewChatMessage {
		message["body"] = truncate(body)
	}

	raw, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("sw: write the message of the browser: %w", err)
	}

	keys := webpush.Keys{
		PublicKey:  *instance.SwPublicKey,
		PrivateKey: *instance.SwPrivateKey,
	}

	for _, subscription := range subscriptions {
		if subscription.AccessTokenID != nil && required != "" &&
			!slices.Contains(permissions[*subscription.AccessTokenID], required) {
			continue
		}
		// The upstream backend sends the news that the account read all of
		// its notifications only to the browsers that asked for it.
		if kind == KindReadAllNotifications && !subscription.SendReadMessage {
			continue
		}
		if !IsValidEndpoint(subscription.Endpoint) {
			continue
		}

		err := currentSender(s.sender).Send(ctx, keys, webpush.Subscription{
			Endpoint:  subscription.Endpoint,
			Auth:      subscription.Auth,
			PublicKey: subscription.PublicKey,
		}, s.cfg.URL, raw)
		if err != nil {
			if errors.Is(err, webpush.ErrGone) {
				// The browser is gone, so the subscription of it is of no
				// use.
				_ = s.Delete(ctx, []sqlc.SwSubscription{subscription})
			}
			// The failure of one browser does not stop the others.
			continue
		}
	}

	return nil
}

// requiredPushPermission returns the permission a token needs to receive a
// kind of push message.
//
// The rules are the ones of the upstream PushNotificationService: the
// subscriptions of an access token receive only the messages that the token
// is permitted to read.
func requiredPushPermission(kind string) string {
	switch kind {
	case KindNotification, KindReadAllNotifications:
		return "read:notifications"
	case KindNewChatMessage:
		return "read:chat"
	case "unreadAntennaNote":
		return "read:account"
	default:
		return ""
	}
}

// truncate shortens the note of a notification for the browser.
//
// The rules are the ones of the upstream PushNotificationService.truncateBody:
// the text of the note is the summary of it, and the parts of it that the
// browser does not need are left out.
func truncate(body any) any {
	packed, ok := body.(map[string]any)
	if !ok {
		return body
	}

	note, ok := packed["note"].(map[string]any)
	if !ok || note == nil {
		return body
	}

	out := map[string]any{}
	for key, value := range packed {
		out[key] = value
	}

	shortened := map[string]any{}
	for key, value := range note {
		shortened[key] = value
	}

	// The summary of the note of a renote is the summary of the note it
	// quotes.
	target := note
	if kind, _ := packed["type"].(string); kind == "renote" {
		if renote, ok := note["renote"].(map[string]any); ok && renote != nil {
			target = renote
		}
	}

	shortened["text"] = notesummary.Summary(target)
	delete(shortened, "cw")
	delete(shortened, "reply")
	delete(shortened, "renote")
	delete(shortened, "user")

	out["note"] = shortened
	return out
}
