/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/PaloMiku/miuno/internal/core/rss"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoint that reads the feeds of the
// news.
//
// The upstream backend declares them in the meta of the endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDRSSInvalidURL  = "89b7ee05-ccfc-4bdd-9b13-61172fd1e06c"
	errIDRSSFailed      = "8db5d3d8-31d7-452f-b0cc-ca3b8925de12"
	errIDRSSUnavailable = "91e6ff44-c63f-4725-9ad0-b7a40d7f7655"
)

// fetchRSS reads the feed of an address.
//
// The rules are the ones of the upstream fetch-rss endpoint: the address holds
// no more than a certain number of characters, it is of the web, and it holds
// no account of a user.
func fetchRSS(ctx context.Context, req *api.Request) (any, error) {
	address, ok := req.Params.String("url")
	if !ok {
		// The upstream backend refuses the call before it reaches the endpoint,
		// because the address of the feed is a parameter that must be there.
		return nil, apierr.NewInvalidParam()
	}

	var allowed []string
	if req.Deps.Config != nil {
		allowed = req.Deps.Config.AllowedPrivateNetworks
	}

	service := rssServiceOf(allowed)

	feed, err := service.Fetch(ctx, address)
	if err != nil {
		switch {
		case rss.IsInvalidURL(err):
			return nil, newRSSError("Invalid URL.", "INVALID_URL",
				errIDRSSInvalidURL, apierr.KindClient, http.StatusBadRequest)
		case rss.IsUnavailable(err):
			return nil, newRSSError("RSS fetching is temporarily unavailable.", "FETCH_RSS_UNAVAILABLE",
				errIDRSSUnavailable, apierr.KindServer, http.StatusServiceUnavailable)
		default:
			return nil, newRSSError("Failed to fetch RSS.", "FETCH_RSS_FAILED",
				errIDRSSFailed, apierr.KindServer, http.StatusUnprocessableEntity)
		}
	}

	return feed, nil
}

// newRSSError renders an error of the endpoint that reads the feeds of the
// news.
func newRSSError(message, code, id string, kind apierr.ErrorKind, status int) *apierr.APIError {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           kind,
		HTTPStatusCode: status,
	}
}

// The services that read the feeds of the news.
//
// The upstream backend keeps the service in the endpoint itself, so that the
// callers of the same feed wait for the answer of the first one, and so that
// the instance reads no more than a certain number of feeds at the same time.
// The port keeps one service for each set of the networks that the instance
// may read a feed of.
var (
	rssServicesMutex sync.Mutex
	rssServices      = map[string]*rss.Service{}
)

// rssServiceOf returns the service that reads the feeds of the news.
func rssServiceOf(allowed []string) *rss.Service {
	key := strings.Join(allowed, ",")

	rssServicesMutex.Lock()
	defer rssServicesMutex.Unlock()

	service, ok := rssServices[key]
	if !ok {
		service = rss.NewService(allowed)
		rssServices[key] = service
	}

	return service
}
