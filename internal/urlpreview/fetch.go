/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html/charset"

	"github.com/PaloMiku/miuno/internal/netguard"
)

// The headers the upstream library sends.
const (
	// htmlAccept is the header of the pages the upstream library reads.
	htmlAccept = "text/html,application/xhtml+xml"
	// anyAccept is the header of the things the upstream library reads besides
	// the pages.
	anyAccept = "*/*"
)

// htmlTypeFilter is the filter of the type of the pages.
//
// The upstream library holds it in a regular expression, and it keeps the
// value of the header of the type of the answer as it is, so that a server
// that writes the name of the type with other letters than the others is
// refused, the way the upstream library refuses it.
var htmlTypeFilter = regexp.MustCompile(`^(text/html|application/xhtml\+xml)`)

// response is the answer of a server of the web.
type response struct {
	// URL is the address the answer came from, after the redirections.
	URL *url.URL
	// StatusCode is the status of the answer.
	StatusCode int
	// Status is the description of the status of the answer.
	Status string
	// Header holds the headers of the answer.
	Header http.Header
	// Body holds the bytes of the answer.
	Body []byte
}

// fetcher reads the pages of the web.
type fetcher struct {
	client *http.Client
	// guard refuses the addresses of the private networks.
	//
	// It is nil when the caller brings its own transport: the caller knows
	// the addresses that the instance may read.
	guard *netguard.Guard
	opts  Options
	limit int64
}

// newFetcher returns the reader of the pages of the web.
func newFetcher(opts Options) *fetcher {
	var guard *netguard.Guard
	transport := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   opts.ResponseTimeout,
		ResponseHeaderTimeout: opts.ResponseTimeout,
		ExpectContinueTimeout: time.Second,
	}

	switch {
	case opts.Transport != nil:
		// The caller knows the addresses that the instance may read, and the
		// transport of the caller is the one that knows them.
		transport = nil
	case opts.Proxy != "":
		if parsed, err := url.Parse(opts.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(parsed)
		}
	}
	if transport != nil {
		guard = netguard.New(opts.AllowedPrivateNetworks)
		if transport.Proxy == nil {
			// The upstream backend destroys the connection of a server of a
			// private address when it opens it.
			transport.DialContext = guard.DialContext
		}
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   opts.OperationTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if !opts.FollowRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) >= 10 {
				return errors.New("urlpreview: too many redirections")
			}
			// A proxy follows the redirect itself, so the guard of the
			// transport cannot see the address of the new request there.
			if guard != nil {
				return guard.ValidateURL(req.Context(), req.URL)
			}
			return nil
		},
	}

	if opts.Transport != nil {
		client.Transport = opts.Transport
	}

	return &fetcher{client: client, guard: guard, opts: opts, limit: opts.ContentLengthLimit}
}

// with returns a reader that sends its requests with the given options.
//
// The upstream plugin of the site of Amazon sends the agent of the library of
// the upstream project and it follows the redirections of the servers in any
// case, whatever the caller asked for.
func (f *fetcher) with(opts Options) *fetcher {
	opts.Transport = f.opts.Transport
	opts.Proxy = f.opts.Proxy
	opts.AllowedPrivateNetworks = f.opts.AllowedPrivateNetworks
	return newFetcher(opts)
}

// resolve asks a server for the address the page has after the redirections.
//
// The upstream library sends a request of the method HEAD with the header of
// the pages, and it keeps the address of the answer when the request succeeds.
//
// The request of the upstream library holds no limit of the size of the
// answer, because the answer of the method HEAD holds no body at all.
func (f *fetcher) resolve(ctx context.Context, rawURL string) (string, error) {
	res, err := f.do(ctx, request{
		method:  http.MethodHead,
		url:     rawURL,
		accept:  htmlAccept,
		lang:    f.opts.Lang,
		browser: true,
		limit:   defaultContentLengthLimit,
	})
	if err != nil {
		return "", err
	}
	if res.URL == nil {
		return rawURL, nil
	}
	return res.URL.String(), nil
}

// get reads a thing of the web.
//
// The upstream library sends the header of the type of the thing only, and it
// sends no agent of its own. The request of the upstream library holds no
// limit of the size of the answer and no demand that the server names the
// length of it.
func (f *fetcher) get(ctx context.Context, rawURL, accept string) (*response, error) {
	return f.do(ctx, request{
		method: http.MethodGet,
		url:    rawURL,
		accept: accept,
		limit:  defaultContentLengthLimit,
	})
}

// scraping reads a page of the web.
//
// The upstream library refuses the answers that are not pages, and it reads
// the pages in the encoding they name.
func (f *fetcher) scraping(ctx context.Context, rawURL, lang string) (*response, string, error) {
	res, err := f.do(ctx, request{
		method:                http.MethodGet,
		url:                   rawURL,
		accept:                htmlAccept,
		lang:                  lang,
		browser:               true,
		typeFilter:            true,
		limit:                 f.limit,
		contentLengthRequired: f.opts.ContentLengthRequired,
	})
	if err != nil {
		return nil, "", err
	}

	body, err := decodeBody(res.Body, res.Header.Get("Content-Type"))
	if err != nil {
		return nil, "", err
	}
	return res, body, nil
}

// head asks a server for the headers of a page only.
//
// The upstream library sends the header of the type of the page only, and it
// sends no agent of its own.
func (f *fetcher) head(ctx context.Context, rawURL string) (*response, error) {
	return f.do(ctx, request{
		method: http.MethodHead,
		url:    rawURL,
		accept: anyAccept,
		limit:  defaultContentLengthLimit,
	})
}

// request is a request to a server of the web.
type request struct {
	// method is the method of the request.
	method string
	// url is the address the request is sent to.
	url string
	// accept is the header of the type of the thing the caller wants.
	accept string
	// lang is the header of the language the caller wants.
	lang string
	// browser tells whether the request names the agent of the port and the
	// language of the caller.
	browser bool
	// typeFilter tells whether the answer must be a page of the web.
	typeFilter bool
	// limit is the number of the bytes the answer may hold.
	limit int64
	// contentLengthRequired tells whether the server must name the length of
	// the answer it sends.
	contentLengthRequired bool
}

// do sends a request to a server of the web and reads its answer.
func (f *fetcher) do(ctx context.Context, req request) (*response, error) {
	httpReq, err := http.NewRequestWithContext(ctx, req.method, req.url, nil)
	if err != nil {
		return nil, err
	}
	if f.guard != nil {
		if err := f.guard.ValidateURL(ctx, httpReq.URL); err != nil {
			return nil, err
		}
	}

	httpReq.Header.Set("accept", req.accept)
	if req.browser {
		httpReq.Header.Set("user-agent", f.opts.UserAgent)
		if req.lang != "" {
			httpReq.Header.Set("accept-language", req.lang)
		}
	}

	res, err := f.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode >= 400 {
		return nil, &StatusError{
			Message:       res.Status,
			StatusCode:    res.StatusCode,
			StatusMessage: statusMessage(res),
		}
	}

	if req.typeFilter {
		contentType := res.Header.Get("Content-Type")
		if !htmlTypeFilter.MatchString(contentType) {
			return nil, fmt.Errorf("%w: %s", ErrRejectedByType, contentType)
		}
	}

	if length := res.Header.Get("Content-Length"); length != "" {
		if size, err := strconv.ParseInt(length, 10, 64); err == nil && size > req.limit {
			return nil, fmt.Errorf("maxSize exceeded (%d > %d) on response", size, req.limit)
		}
	} else if req.contentLengthRequired {
		return nil, ErrContentLengthRequired
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, req.limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > req.limit {
		return nil, fmt.Errorf("maxSize exceeded (%d > %d) on response", len(body), req.limit)
	}

	return &response{
		URL:        res.Request.URL,
		StatusCode: res.StatusCode,
		Status:     res.Status,
		Header:     res.Header,
		Body:       body,
	}, nil
}

// statusMessage reads the description of the status of an answer.
func statusMessage(res *http.Response) string {
	return strings.TrimPrefix(res.Status, strconv.Itoa(res.StatusCode)+" ")
}

// decodeBody reads the bytes of a page in the encoding they name.
//
// The upstream library guesses the encoding of a page with the library chardet
// of Node, and it falls back to the name of the encoding that the page
// declares when the library names none. The port reads the name of the
// encoding that the page declares and the name that the server sends, and it
// falls back to the encoding of the upstream library when neither of them
// names one.
func decodeBody(body []byte, contentType string) (string, error) {
	_, name, certain := charset.DetermineEncoding(body, contentType)
	if !certain {
		name = "utf-8"
	}

	if strings.EqualFold(name, "utf-8") {
		return strings.ToValidUTF8(string(body), "�"), nil
	}

	reader, err := charset.NewReaderLabel(name, bytes.NewReader(body))
	if err != nil {
		return strings.ToValidUTF8(string(body), "�"), nil
	}

	decoded, err := io.ReadAll(reader)
	if err != nil {
		return strings.ToValidUTF8(string(body), "�"), nil
	}
	return string(decoded), nil
}
