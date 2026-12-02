/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package proxy reads the pictures of the web and makes them smaller.
//
// The upstream backend serves the pictures of the outside through the proxy of
// the media of the instance, and it makes them smaller on the way, so that the
// browser of the reader of a note holds less of them.
//
// The rules of the package are the ones of the FileServerProxyHandler of the
// upstream backend: the address of the picture is named in the query of the
// call or in the path of it, the kind of the contents of the answer is told by
// the bytes at the beginning of it, and the picture is made smaller when the
// caller asks for it.
package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/filetype"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// The limits of the reading of a picture.
//
// The rules are the ones of the DownloadService of the upstream backend.
const (
	// DefaultMaxFileSize is the number of the bytes a picture may hold.
	DefaultMaxFileSize = 262144000
	// DefaultTimeout is the time the reading of a picture may take.
	DefaultTimeout = 60 * time.Second
	// DefaultResponseTimeout is the time a server of the web may take to
	// answer.
	DefaultResponseTimeout = 30 * time.Second
)

// The failures that the reading of a picture may end in.
var (
	// ErrTooLarge is the failure of a picture that holds more bytes than the
	// instance allows.
	ErrTooLarge = errors.New("proxy: the picture is too large")
	// ErrUnreadable is the failure of a picture that may not be read.
	ErrUnreadable = errors.New("proxy: the picture may not be read")
)

// StatusError is the failure of a picture that the server of the web refused.
//
// The rules are the ones of the StatusError of the upstream backend: the
// status of the answer of the server is the status of the failure, and a
// failure of the client is told apart from a failure of the server.
type StatusError struct {
	// StatusCode is the status of the answer of the server.
	StatusCode int
	// Message is the description of the failure.
	Message string
}

// Error returns the description of the failure.
func (e *StatusError) Error() string {
	return fmt.Sprintf("proxy: %s", e.Message)
}

// IsClientError reports whether the failure is the one of the client.
//
// The rules are the ones of the isClientError of the StatusError of the
// upstream backend: a failure of the client is a failure of the status of the
// fourth hundred.
func (e *StatusError) IsClientError() bool {
	return e.StatusCode >= 400 && e.StatusCode < 500
}

// Options are the settings of the service.
type Options struct {
	// UserAgent is the agent the service sends to the servers of the web.
	//
	// The upstream backend sends the agent of the instance, the way the
	// DownloadService of it does.
	UserAgent string
	// Proxy is the address of the proxy of the web.
	Proxy string
	// AllowedPrivateNetworks holds the networks the instance may read the
	// addresses of.
	AllowedPrivateNetworks []string
	// MaxFileSize is the number of the bytes a picture may hold.
	MaxFileSize int64
	// Timeout is the time the reading of a picture may take.
	Timeout time.Duration
	// ResponseTimeout is the time a server of the web may take to answer.
	ResponseTimeout time.Duration
	// Transport is the way the service sends its requests.
	//
	// The service uses the transport of the caller when it is set, and the
	// tests of the port set it.
	Transport http.RoundTripper
}

// File is a picture that the service read.
type File struct {
	// Name is the name of the file.
	Name string
	// Mime is the kind of the contents of the file.
	Mime string
	// Ext is the extension of the file, or an empty string when the kind of
	// the contents of it has no extension.
	Ext string
	// Data holds the bytes of the file.
	Data []byte
}

// Service reads the pictures of the web.
type Service struct {
	// client sends the requests to the servers of the web.
	client *http.Client
	// guard refuses the addresses of the private networks.
	//
	// It is nil when the caller brings its own transport: the caller knows
	// the addresses that the instance may read.
	guard *netguard.Guard
	// opts holds the settings of the service.
	opts Options
}

// NewService returns the service that reads the pictures of the web.
func NewService(opts Options) *Service {
	if opts.MaxFileSize <= 0 {
		opts.MaxFileSize = DefaultMaxFileSize
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.ResponseTimeout <= 0 {
		opts.ResponseTimeout = DefaultResponseTimeout
	}

	client := &http.Client{Timeout: opts.Timeout}
	var guard *netguard.Guard

	switch {
	case opts.Transport != nil:
		// The caller knows the addresses that the instance may read, and the
		// transport of the caller is the one that knows them.
		client.Transport = opts.Transport
	default:
		guard = netguard.New(opts.AllowedPrivateNetworks)

		transport := &http.Transport{
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   opts.ResponseTimeout,
			ResponseHeaderTimeout: opts.ResponseTimeout,
			ExpectContinueTimeout: time.Second,
		}

		if opts.Proxy != "" {
			if parsed, err := url.Parse(opts.Proxy); err == nil {
				transport.Proxy = http.ProxyURL(parsed)
			}
		}
		if transport.Proxy == nil {
			// The upstream backend destroys the connection of a server of a
			// private address when it opens it.
			transport.DialContext = guard.DialContext
		}

		client.Transport = transport
	}

	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("proxy: too many redirections")
		}
		// A proxy follows the redirect itself, so the guard of the transport
		// cannot see the address of the new request there.
		if guard != nil {
			return guard.ValidateURL(req.Context(), req.URL)
		}
		return nil
	}

	return &Service{client: client, guard: guard, opts: opts}
}

// Fetch reads the picture of an address.
//
// The rules are the ones of the DownloadService of the upstream backend: the
// request names the agent of the instance, the answer may not hold more bytes
// than the instance allows, and the kind of the contents of the answer is
// told by the bytes at the beginning of it.
func (s *Service) Fetch(ctx context.Context, address string) (*File, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if s.guard != nil {
		if err := s.guard.ValidateURL(ctx, request.URL); err != nil {
			return nil, err
		}
	}
	if s.opts.UserAgent != "" {
		request.Header.Set("User-Agent", s.opts.UserAgent)
	}

	response, err := s.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &StatusError{
			StatusCode: response.StatusCode,
			Message:    strings.TrimPrefix(response.Status, strconv.Itoa(response.StatusCode)+" "),
		}
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, s.opts.MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > s.opts.MaxFileSize {
		return nil, ErrTooLarge
	}

	mime, ext := detectType(data)

	return &File{
		Name: nameOf(address, response.Header.Get("Content-Disposition")),
		Mime: mime,
		Ext:  ext,
		Data: data,
	}, nil
}

// DetectType tells the kind of the contents of a picture.
//
// The rules are the ones of the detectType of the FileInfoService of the
// upstream backend: the kind is told by the bytes at the beginning of the
// file, a file of XML may be a drawing of the vector, and a file of a kind
// that is not known is a stream of bytes.
func DetectType(data []byte) (string, string) {
	return detectType(data)
}

// detectType tells the kind of the contents of a picture.
//
// The rules are the ones of the detectType of the FileInfoService of the
// upstream backend: the kind is told by the bytes at the beginning of the
// file, a file of XML may be a drawing of the vector, and a file of a kind
// that is not known is a stream of bytes.
func detectType(data []byte) (string, string) {
	if len(data) == 0 {
		return "application/octet-stream", ""
	}

	head := data
	if len(head) > 4101 {
		head = head[:4101]
	}

	kind, ok := filetype.Detect(head, bytes.NewReader(data), int64(len(data)))
	if ok {
		if kind.Mime == "application/xml" && filetype.IsSVG(data) {
			return "image/svg+xml", "svg"
		}
		return fixMime(kind.Mime), kind.Ext
	}

	if filetype.IsSVG(data) {
		return "image/svg+xml", "svg"
	}

	return "application/octet-stream", ""
}

// FixMime fixes the kind of the contents of a file.
//
// The rules are the ones of the fixMime of the FileInfoService of the upstream
// backend, which names the two kinds of the sound that the browser of the
// reader of a note knows.
func FixMime(mime string) string {
	return fixMime(mime)
}

// fixMime fixes the kind of the contents of a file.
//
// The rules are the ones of the fixMime of the FileInfoService of the upstream
// backend, which names the two kinds of the sound that the browser of the
// reader of a note knows.
func fixMime(mime string) string {
	switch mime {
	case "audio/x-flac":
		return "audio/flac"
	case "audio/vnd.wave":
		return "audio/wav"
	}
	return mime
}

// nameOf tells the name of a file.
//
// The rules are the ones of the DownloadService of the upstream backend: the
// name is the last part of the path of the address, and the header of the
// disposition of the answer holds it when it names one.
func nameOf(address, disposition string) string {
	name := "untitled"

	if parsed, err := url.Parse(address); err == nil {
		if last := path.Base(parsed.Path); last != "" && last != "/" && last != "." {
			name = last
		}
	}

	if from, ok := filenameOfDisposition(disposition); ok {
		name = from
	}

	return name
}

// filenameOfDisposition reads the name of a file out of the header of the
// disposition of an answer.
//
// The rules are the ones of the library of the dispositions of the content of
// Node, which reads the name of the file out of the field of it.
func filenameOfDisposition(disposition string) (string, bool) {
	for _, part := range strings.Split(disposition, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		name, value, found := strings.Cut(part, "=")
		if !found || !strings.EqualFold(strings.TrimSpace(name), "filename") {
			continue
		}

		value = strings.TrimSpace(value)
		if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
			value = value[1 : len(value)-1]
		}
		if value == "" {
			continue
		}

		return value, true
	}

	return "", false
}
