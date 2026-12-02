/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package rss

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// The limits of the request of a feed.
//
// The rules are the ones of the fetch-rss endpoint of the upstream backend.
const (
	// MaxURLLength is the number of the characters the address of a feed may
	// hold.
	MaxURLLength = 8192
	// MaxResponseSize is the number of the bytes a feed may hold.
	MaxResponseSize = 1024 * 1024
	// MaxConcurrentRequests is the number of the feeds that the instance
	// reads at the same time.
	MaxConcurrentRequests = 32
	// RequestTimeout is the time the address of a feed may take to answer.
	RequestTimeout = 5 * time.Second
)

// The failures that the reading of a feed may end in.
//
// The upstream backend names them in the meta of the endpoint.
var (
	// ErrInvalidURL is returned when the address of a feed may not be read.
	ErrInvalidURL = errors.New("rss: invalid URL")
	// ErrFailed is returned when the feed may not be read.
	ErrFailed = errors.New("rss: failed to fetch RSS")
	// ErrUnavailable is returned when the instance reads too many feeds at
	// the same time.
	ErrUnavailable = errors.New("rss: RSS fetching is temporarily unavailable")
)

// Service reads the feeds of the news of the instance.
//
// The upstream backend reads them in the endpoint itself, and it keeps the
// feeds that run right now, so that a caller of the same feed waits for the
// answer of the first one. The port does the same.
type Service struct {
	// mu guards the fields below.
	mu sync.Mutex
	// inFlight holds the feeds that run right now.
	inFlight map[string]*call
	// active is the number of the feeds that run right now.
	active int
	// guard keeps the instance away from the addresses of the private networks.
	guard *netguard.Guard
}

// call is a feed that runs right now.
type call struct {
	// done tells that the feed is over.
	done chan struct{}
	// feed holds the feed that was read.
	feed map[string]any
	// err holds the failure of the feed.
	err error
}

// NewService returns a Service that reads the feeds of the instance.
//
// The allowed networks are the networks of the instance that the service may
// read a feed of. The upstream backend names them the same way, and it keeps
// the feeds of the other networks away from the instance.
func NewService(allowed []string) *Service {
	return &Service{
		inFlight: map[string]*call{},
		guard:    netguard.New(allowed),
	}
}

// NormalizeURL reads the address of a feed.
//
// The rules are the ones of the normalizeUrl of the fetch-rss endpoint of the
// upstream backend: the address holds no more than a certain number of
// characters, it is of the web, and it holds no account of a user.
func NormalizeURL(input string) (string, error) {
	if len(input) == 0 || len(input) > MaxURLLength {
		return "", ErrInvalidURL
	}

	address, err := url.Parse(input)
	if err != nil {
		return "", ErrInvalidURL
	}
	if address.Scheme != "http" && address.Scheme != "https" {
		return "", ErrInvalidURL
	}
	if address.Host == "" {
		return "", ErrInvalidURL
	}
	if address.User != nil {
		if address.User.Username() != "" {
			return "", ErrInvalidURL
		}
		if password, ok := address.User.Password(); ok && password != "" {
			return "", ErrInvalidURL
		}
	}

	address.Fragment = ""
	address.RawFragment = ""

	// The runtime of the upstream backend writes the address of a feed with
	// the path of it, even when the path is empty.
	if address.Path == "" {
		address.Path = "/"
	}

	return address.String(), nil
}

// Fetch reads the feed of an address.
//
// The rules are the ones of the fetch-rss endpoint of the upstream backend: a
// caller of a feed that runs right now waits for its answer, and the instance
// reads no more than a certain number of feeds at the same time.
func (s *Service) Fetch(ctx context.Context, address string) (map[string]any, error) {
	normalized, err := NormalizeURL(address)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if running, ok := s.inFlight[normalized]; ok {
		s.mu.Unlock()
		select {
		case <-running.done:
			return running.feed, running.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if s.active >= MaxConcurrentRequests {
		s.mu.Unlock()
		return nil, ErrUnavailable
	}
	running := &call{done: make(chan struct{})}
	s.inFlight[normalized] = running
	s.active++
	s.mu.Unlock()

	running.feed, running.err = s.read(ctx, normalized)
	close(running.done)

	s.mu.Lock()
	delete(s.inFlight, normalized)
	s.active--
	s.mu.Unlock()

	return running.feed, running.err
}

// read reads the feed of an address.
func (s *Service) read(ctx context.Context, address string) (map[string]any, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, ErrFailed
	}
	request.Header.Set("Accept", "application/rss+xml, */*")
	request.Header.Set("User-Agent", appinfo.UserAgent(""))

	client := &http.Client{
		Timeout: RequestTimeout,
		Transport: &http.Transport{
			DialContext: s.guard.DialContext,
		},
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("rss: the address of a feed is not of the web")
			}
			return nil
		},
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, ErrFailed
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, ErrFailed
	}

	// The address the feed came from may not be of another kind either.
	if response.Request != nil && response.Request.URL != nil {
		if scheme := response.Request.URL.Scheme; scheme != "http" && scheme != "https" {
			return nil, ErrFailed
		}
	}

	content, err := io.ReadAll(io.LimitReader(response.Body, MaxResponseSize+1))
	if err != nil {
		return nil, ErrFailed
	}
	if len(content) > MaxResponseSize {
		return nil, ErrFailed
	}

	feed, err := Parse(content)
	if err != nil {
		return nil, ErrFailed
	}

	return feed, nil
}

// IsInvalidURL reports whether the failure is the one of an address that may
// not be read.
func IsInvalidURL(err error) bool {
	return errors.Is(err, ErrInvalidURL)
}

// IsUnavailable reports whether the failure is the one of an instance that
// reads too many feeds at the same time.
func IsUnavailable(err error) bool {
	return errors.Is(err, ErrUnavailable)
}

// IsFailed reports whether the failure is the one of a feed that may not be
// read.
func IsFailed(err error) bool {
	return errors.Is(err, ErrFailed)
}
