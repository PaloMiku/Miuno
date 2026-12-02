/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package webfinger reads the addresses of the accounts of the other
// instances out of their WebFinger.
//
// The upstream backend reads them with the service `WebfingerService`, which
// asks the other instance for the document of the WebFinger of an account and
// reads the link of it that names the account.
//
// Source: packages/backend/src/core/WebfingerService.ts
package webfinger

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// The rules of the reading of the WebFinger of an account.
//
// The upstream backend asks for the vocabulary of the document of the WebFinger
// first and for the plain JSON as well.
//
// Source: packages/backend/src/core/HttpRequestService.ts
const acceptHeader = "application/jrd+json, application/json"

// Link is one link of a document of the WebFinger.
type Link struct {
	// HREF is the address the link names.
	HREF string `json:"href"`
	// Rel names the kind of the link.
	Rel string `json:"rel,omitempty"`
}

// Document is a document of the WebFinger.
type Document struct {
	// Links are the links of the document.
	Links []Link `json:"links"`
	// Subject is the account the document is about.
	Subject string `json:"subject,omitempty"`
}

// Client reads the documents of the WebFinger of the other instances.
type Client struct {
	// HTTP sends the requests to the other instances.
	HTTP *http.Client

	// AllowHTTP reads the documents over the plain web as well.
	//
	// The upstream backend reads the variable `MISSKEY_WEBFINGER_USE_HTTP`
	// for it: an instance of a machine of a local network, or of a test, has
	// no certificate that the instances of the network trust, and the
	// WebFinger of it can only be read over the plain web. The port reads
	// the setting of its configuration for it, which is off until the
	// operator turns it on.
	//
	// Source: packages/backend/src/core/WebfingerService.ts
	AllowHTTP bool
}

// NewClient returns a client that reads the documents of the WebFinger.
//
// The flag tells whether the documents may be read over the plain web, which
// the configuration of the instance decides. A caller that holds no
// configuration of an instance passes false, which reads the signed web only.
func NewClient(httpClient *http.Client, allowHTTP bool) *Client {
	return &Client{HTTP: httpClient, AllowHTTP: allowHTTP}
}

// WebFinger reads the document of the WebFinger of the account with the given
// address.
//
// The address is either the address of the account of another instance, which
// begins with the name of the account and holds the name of the instance
// after an `@`, or the address of the account in the web.
//
// The upstream backend refuses an address that is neither of the two.
//
// Source: packages/backend/src/core/WebfingerService.ts
func (c *Client) WebFinger(ctx context.Context, query string) (*Document, error) {
	address, err := c.addressOf(query)
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("webfinger: make the request: %w", err)
	}
	request.Header.Set("Accept", acceptHeader)

	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, fmt.Errorf("webfinger: read the document: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("webfinger: the instance answered with %d", response.StatusCode)
	}

	var document Document
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		return nil, fmt.Errorf("webfinger: read the document: %w", err)
	}

	return &document, nil
}

// SelfLink returns the link of the document of the WebFinger that names the
// account of the instance of the document.
//
// The upstream backend looks for the link whose kind is `self`, because that
// link is the address of the account in the vocabulary of the federation.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (d *Document) SelfLink() (Link, bool) {
	for _, link := range d.Links {
		if strings.EqualFold(link.Rel, "self") {
			return link, true
		}
	}
	return Link{}, false
}

// addressOf builds the address of the document of the WebFinger of the account
// with the given address.
//
// The rules are the ones of the upstream WebfingerService.genUrl: an address
// that lies in the web keeps its own origin, and an address of an account
// names the document of the WebFinger of the instance of the account.
//
// Source: packages/backend/src/core/WebfingerService.ts
func (c *Client) addressOf(query string) (string, error) {
	if strings.HasPrefix(query, "http://") || strings.HasPrefix(query, "https://") {
		parsed, err := url.Parse(query)
		if err != nil {
			return "", fmt.Errorf("webfinger: read the address: %w", err)
		}
		if parsed.Hostname() == "" {
			return "", fmt.Errorf("webfinger: the address holds no host")
		}
		return fmt.Sprintf("%s//%s/.well-known/webfinger?%s",
			c.scheme(), parsed.Hostname(), url.Values{"resource": []string{query}}.Encode()), nil
	}

	name, host, found := strings.Cut(query, "@")
	if !found || name == "" || host == "" {
		return "", fmt.Errorf("webfinger: the address names no account")
	}

	return fmt.Sprintf("%s//%s/.well-known/webfinger?%s",
		c.scheme(), host, url.Values{"resource": []string{"acct:" + query}}.Encode()), nil
}

// scheme returns the scheme of the address of the document of the WebFinger.
//
// The upstream backend reads it out of the variable of the environment on
// every call; the port reads the setting of the instance, which the command
// of the instance hands to the client.
func (c *Client) scheme() string {
	if c.AllowHTTP {
		return "http:"
	}
	return "https:"
}
