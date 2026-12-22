/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package urlpreview summarizes the pages of the web.
//
// The package is the port of the library @misskey-dev/summaly, which the
// upstream backend uses to answer the frontend that shows the preview of a
// link. The rules of the library are kept as they are, so that the preview of
// a page is the preview that the upstream backend shows.
//
// The library of the upstream backend sends its requests through the agents of
// the HttpRequestService, and those agents refuse the addresses of the private
// networks. The port refuses them as well, and it keeps the networks that the
// instance allows in the setting of the same name.
package urlpreview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Version is the version of the upstream library the port follows.
const Version = "5.5.2"

// DefaultUserAgent is the agent the upstream library sends when the caller
// names none.
const DefaultUserAgent = "SummalyBot/" + Version + " (+https://github.com/misskey-dev/summaly/blob/master/README.md)"

// The limits of the upstream library.
const (
	// defaultResponseTimeout is the time a server may take to send its
	// answer.
	defaultResponseTimeout = 20 * time.Second
	// defaultOperationTimeout is the time a whole request may take.
	defaultOperationTimeout = 60 * time.Second
	// defaultContentLengthLimit is the number of the bytes a page may hold.
	defaultContentLengthLimit = 10 * 1024 * 1024
)

// Options are the options of a summary.
type Options struct {
	// Lang is the language of the answer of the servers, in the form of the
	// header accept-language.
	Lang string
	// FollowRedirects tells whether the port may follow the redirections of
	// the servers.
	FollowRedirects bool
	// UserAgent is the agent the port sends to the servers.
	UserAgent string
	// ResponseTimeout is the time a server may take to send its answer.
	ResponseTimeout time.Duration
	// OperationTimeout is the time a whole request may take.
	OperationTimeout time.Duration
	// ContentLengthLimit is the number of the bytes a page may hold.
	ContentLengthLimit int64
	// ContentLengthRequired tells whether the servers must name the length of
	// the pages they send.
	ContentLengthRequired bool
	// Proxy is the address of the proxy the port sends its requests through.
	//
	// The proxy makes the connection to the server, so the guard of the
	// transport cannot read the address of the connection then. The port
	// checks the address of every request and of every redirect itself
	// instead, so the addresses of the private networks are refused in the
	// proxy mode as well.
	Proxy string
	// AllowedPrivateNetworks holds the networks the instance may read the
	// pages of.
	AllowedPrivateNetworks []string
	// Transport sends the requests of the port.
	//
	// The upstream library accepts the agents of the caller, and the caller
	// is the one who knows the addresses that the instance may read. The port
	// uses the transport of the caller as it is then, and it does not refuse
	// the addresses of the private networks itself.
	Transport http.RoundTripper
}

// withDefaults fills in the values the upstream library defaults.
func (o Options) withDefaults() Options {
	if o.UserAgent == "" {
		o.UserAgent = DefaultUserAgent
	}
	if o.ResponseTimeout <= 0 {
		o.ResponseTimeout = defaultResponseTimeout
	}
	if o.OperationTimeout <= 0 {
		o.OperationTimeout = defaultOperationTimeout
	}
	if o.ContentLengthLimit <= 0 {
		o.ContentLengthLimit = defaultContentLengthLimit
	}
	return o
}

// Player is the player of a summary.
type Player struct {
	// URL is the address of the player.
	URL *string `json:"url"`
	// Width is the width of the player.
	Width *int `json:"width"`
	// Height is the height of the player.
	Height *int `json:"height"`
	// Allow holds the powers the player is given.
	Allow []string `json:"allow"`
}

// Result is the summary of a page of the web.
//
// The fields are the fields of the answer of the upstream library, and the
// names of them are the names that the frontend of the upstream project
// expects.
type Result struct {
	// Title is the title of the page.
	Title *string `json:"title"`
	// Icon is the address of the icon of the site.
	Icon *string `json:"icon"`
	// Description is the description of the page.
	Description *string `json:"description"`
	// Thumbnail is the address of the picture of the page.
	Thumbnail *string `json:"thumbnail"`
	// ThumbnailStyle is the shape of the picture of the page.
	ThumbnailStyle *string `json:"thumbnailStyle"`
	// Player is the player of the page.
	Player Player `json:"player"`
	// Sitename is the name of the site.
	Sitename *string `json:"sitename"`
	// Sensitive tells whether the page holds a picture that the people may
	// not see by accident.
	Sensitive bool `json:"sensitive"`
	// ActivityPub is the address of the account of the site in the network of
	// the federation.
	ActivityPub *string `json:"activityPub"`
	// FediverseCreator is the account of the author of the page.
	FediverseCreator *string `json:"fediverseCreator"`
	// URL is the address of the page, after the redirections.
	URL string `json:"url"`
}

// ErrNoSummary reports that the page holds nothing that may be summarized.
var ErrNoSummary = errors.New("urlpreview: the page holds nothing to summarize")

// Summaly summarizes the page at the given address.
//
// The rules are the rules of the upstream library: the address is resolved
// with a request of the method HEAD when the port may follow the redirections,
// the plugin of the site is used when there is one, and the page is read and
// parsed when there is none.
func Summaly(ctx context.Context, rawURL string, opts Options) (*Result, error) {
	opts = opts.withDefaults()

	// Some sites name the page in the fragment of the address. Lift the route
	// into the path before the address is resolved, so that the page the
	// instance reads is the one the client shows.
	rawURL = NormalizeHashRoute(rawURL)

	f := newFetcher(opts)

	target, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("urlpreview: the address is not a valid one: %w", err)
	}

	// A HEAD request can redirect a Bilibili video to a verification page
	// and lose the ID needed for the metadata request. It can redirect a
	// Bangumi subject to a page without the ID as well.
	actualURL := rawURL
	if opts.FollowRedirects && !testBilibili(target) && !testBangumi(target) {
		if resolved, err := f.resolve(ctx, rawURL); err == nil && resolved != rawURL {
			target, err = url.Parse(resolved)
			if err != nil {
				return nil, fmt.Errorf("urlpreview: invalid redirect URL: %w", err)
			}
			actualURL = resolved
		}
	}

	summary, err := summarize(ctx, f, target, opts)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		return nil, ErrNoSummary
	}

	summary.URL = actualURL
	return summary, nil
}

// SummalyFromProxy asks a service that holds the summaries of the pages of the
// web for the summary of a page.
//
// The upstream backend uses this path when the instance names a service of
// summaries, and the answer of the service is the answer of the port, without
// a change.
func SummalyFromProxy(ctx context.Context, proxy, rawURL string, opts Options) (*Result, error) {
	opts = opts.withDefaults()

	// The service of summaries reads the page at the address it is given, so
	// the route of a fragment has to be lifted here as well.
	rawURL = NormalizeHashRoute(rawURL)

	lang := opts.Lang
	if lang == "" {
		lang = "ja-JP"
	}

	query := []string{
		"url=" + encodeURIComponent(rawURL),
		"lang=" + encodeURIComponent(lang),
		"followRedirects=" + encodeURIComponent(boolText(opts.FollowRedirects)),
		"userAgent=" + encodeURIComponent(opts.UserAgent),
		"operationTimeout=" + encodeURIComponent(fmt.Sprintf("%d", opts.OperationTimeout.Milliseconds())),
		"contentLengthLimit=" + encodeURIComponent(fmt.Sprintf("%d", opts.ContentLengthLimit)),
		"contentLengthRequired=" + encodeURIComponent(boolText(opts.ContentLengthRequired)),
	}

	target := proxy + "?" + strings.Join(query, "&")

	f := newFetcher(opts)
	res, err := f.get(ctx, target, "application/json, */*")
	if err != nil {
		return nil, err
	}

	result := &Result{}
	if err := json.Unmarshal(res.Body, result); err != nil {
		return nil, fmt.Errorf("urlpreview: the answer of the service is not a summary: %w", err)
	}
	return result, nil
}

// boolText writes the value of a flag the way the language of the scripts
// writes it.
func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// summarize reads the page and hands it to the plugin of its site, or to the
// general parser when the site has no plugin.
func summarize(ctx context.Context, f *fetcher, target *url.URL, opts Options) (*Result, error) {
	for _, plugin := range plugins {
		if !plugin.test(target) {
			continue
		}
		return plugin.summarize(ctx, f, target, opts)
	}
	return general(ctx, f, target, opts)
}

// The plugin of a site reads the page in the way the site of it wants.
type plugin struct {
	// test tells whether the plugin is the one of the site of the address.
	test func(*url.URL) bool
	// summarize reads the page and answers the summary of it.
	summarize func(context.Context, *fetcher, *url.URL, Options) (*Result, error)
}

// Site-specific parsers run before the general HTML parser.
var plugins = []plugin{
	{test: testBilibili, summarize: summarizeBilibili},
	{test: testBangumi, summarize: summarizeBangumi},
	{test: testAmazon, summarize: summarizeAmazon},
	{test: testBluesky, summarize: summarizeBluesky},
	{test: testWikipedia, summarize: summarizeWikipedia},
	{test: testBranchioDeeplinks, summarize: summarizeBranchioDeeplinks},
}

// StatusError is the error of a server that answered with a status of failure.
//
// The upstream library names the status of the answer in it, so that the
// caller may know whether the failure is worth another try.
type StatusError struct {
	// Message is the description of the failure.
	Message string
	// StatusCode is the status of the answer.
	StatusCode int
	// StatusMessage is the description of the status of the answer.
	StatusMessage string
}

// Error implements the error interface.
func (e *StatusError) Error() string { return e.Message }

// IsPermanent reports whether the status of the failure is the one of a client.
func (e *StatusError) IsPermanent() bool {
	return e.StatusCode >= 400 && e.StatusCode < 500
}

// The status of the failure of a request of the port.
var (
	// ErrRejectedByType reports that the server sent something else than a
	// page of the web.
	ErrRejectedByType = errors.New("urlpreview: rejected by the type of the answer")
	// ErrContentLengthRequired reports that the server did not name the
	// length of the page it sent.
	ErrContentLengthRequired = errors.New("urlpreview: content-length required")
)
