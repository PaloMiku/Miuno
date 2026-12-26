/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package sw holds the subscriptions of the service worker.
//
// The upstream backend holds them in the SwSubscriptionsRepository and sends
// the notifications of the browser with the service of the push notifications.
// This port holds the subscriptions and sends the notifications as well, in
// the new package internal/webpush.
package sw

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/webpush"
)

// Service reads and writes the subscriptions of the service worker.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	// sender sends the messages of the browser to the services of the push.
	sender *webpush.Sender
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		sender:  webpush.NewSender(nil, allowedNetworks(cfg)),
	}
}

// allowedNetworks returns the networks the configuration of the instance lets
// through the guard of the addresses of the private networks.
func allowedNetworks(cfg *config.Config) []string {
	if cfg == nil {
		return nil
	}
	return cfg.AllowedPrivateNetworks
}

// Find returns the subscription of an account for an address and its secrets.
//
// It returns nil when there is no such subscription.
//
// The rules are the ones of the upstream sw/register endpoint.
func (s *Service) Find(ctx context.Context, userID, endpoint, auth, publicKey string) (*sqlc.SwSubscription, error) {
	row, err := s.queries.SwSubscriptionOf(ctx, sqlc.SwSubscriptionOfParams{
		UserID:    userID,
		Endpoint:  endpoint,
		Auth:      auth,
		PublicKey: publicKey,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sw: look up the subscription: %w", err)
	}
	return &row, nil
}

// FindByEndpoint returns the subscription of an account for an address.
//
// It returns nil when there is no such subscription.
//
// The rules are the ones of the upstream sw/show-registration and
// sw/update-registration endpoints.
func (s *Service) FindByEndpoint(ctx context.Context, userID, endpoint, accessTokenID string) (*sqlc.SwSubscription, error) {
	var token *string
	if accessTokenID != "" {
		token = &accessTokenID
	}
	row, err := s.queries.SwSubscriptionOfEndpoint(ctx, sqlc.SwSubscriptionOfEndpointParams{
		UserID:        userID,
		Endpoint:      endpoint,
		AccessTokenID: token,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sw: look up the subscription: %w", err)
	}
	return &row, nil
}

// FindAll returns the subscriptions of an address and its secrets.
//
// The account is only used when it is not empty, the way the upstream
// sw/unregister endpoint does, so that a browser may take the subscriptions of
// every account it holds away.
func (s *Service) FindAll(ctx context.Context, userID, endpoint, auth, publicKey string) ([]sqlc.SwSubscription, error) {
	params := sqlc.SwSubscriptionAllParams{
		Endpoint:  endpoint,
		Auth:      auth,
		PublicKey: publicKey,
	}
	if userID != "" {
		params.UserID = &userID
	}

	rows, err := s.queries.SwSubscriptionAll(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("sw: read the subscriptions: %w", err)
	}
	return rows, nil
}

// Create adds a subscription.
//
// The rules are the ones of the upstream sw/register endpoint.
func (s *Service) Create(ctx context.Context, userID, endpoint, auth, publicKey string, sendReadMessage bool, accessTokenID string) (*sqlc.SwSubscription, error) {
	var token *string
	if accessTokenID != "" {
		token = &accessTokenID
	}
	subscription := &sqlc.SwSubscription{
		ID:              mid.AID(time.Now()),
		UserID:          userID,
		Endpoint:        endpoint,
		Auth:            auth,
		PublicKey:       publicKey,
		SendReadMessage: sendReadMessage,
		AccessTokenID:   token,
	}

	err := s.queries.SwSubscriptionCreate(ctx, sqlc.SwSubscriptionCreateParams{
		ID:              subscription.ID,
		UserID:          subscription.UserID,
		Endpoint:        subscription.Endpoint,
		Auth:            subscription.Auth,
		PublicKey:       subscription.PublicKey,
		SendReadMessage: subscription.SendReadMessage,
		AccessTokenID:   token,
	})
	if err != nil {
		return nil, fmt.Errorf("sw: write the subscription: %w", err)
	}

	return subscription, nil
}

// SetAccessToken records the access token that owns a subscription.
//
// The rules are the ones of the upstream sw/register endpoint, which moves
// an existing registration to the token that registers it again.
func (s *Service) SetAccessToken(ctx context.Context, id, accessTokenID string) error {
	if err := s.queries.SwSubscriptionAccessTokenSet(ctx, sqlc.SwSubscriptionAccessTokenSetParams{
		ID:            id,
		AccessTokenID: &accessTokenID,
	}); err != nil {
		return fmt.Errorf("sw: write the access token of the subscription: %w", err)
	}
	return nil
}

// Update changes the setting of a subscription.
//
// The rules are the ones of the upstream sw/update-registration endpoint: the
// value that is not given stays as it is.
func (s *Service) Update(ctx context.Context, subscription *sqlc.SwSubscription, sendReadMessage *bool) error {
	if sendReadMessage != nil {
		subscription.SendReadMessage = *sendReadMessage
	}

	err := s.queries.SwSubscriptionUpdate(ctx, sqlc.SwSubscriptionUpdateParams{
		SendReadMessage: subscription.SendReadMessage,
		ID:              subscription.ID,
	})
	if err != nil {
		return fmt.Errorf("sw: write the subscription: %w", err)
	}
	return nil
}

// Delete takes the subscriptions away.
//
// The rules are the ones of the upstream sw/unregister endpoint.
func (s *Service) Delete(ctx context.Context, subscriptions []sqlc.SwSubscription) error {
	if len(subscriptions) == 0 {
		return nil
	}

	ids := make([]string, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		ids = append(ids, subscription.ID)
	}

	if err := s.queries.SwSubscriptionDelete(ctx, ids); err != nil {
		return fmt.Errorf("sw: delete the subscriptions: %w", err)
	}
	return nil
}

// IsValidEndpoint reports whether the address may receive the notifications.
//
// The rules are the ones of the upstream PushNotificationService.isValidEndpoint:
// the address must be an address of the web over a secure connection, and it
// must not hold the name of an account.
func IsValidEndpoint(endpoint string) bool {
	address, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	if address.Scheme != "https" {
		return false
	}
	if address.User != nil {
		return false
	}
	return true
}
