/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"io"
	"net"
	"net/http"
	"strings"
)

const magpieProxyPrefix = "/ai-chat/magpie"

// serveMagpieProxy forwards model listing and chat completion requests to the
// Magpie gateway on the same machine. Browsers on a local Miuno instance may
// not be allowed by the gateway's CORS policy, so same-origin requests are
// proxied by the server. The route is restricted to local callers and fixed
// gateway paths so that it cannot be used to reach other services.
func (s *Server) serveMagpieProxy(w http.ResponseWriter, r *http.Request) {
	if !isLocalMagpieProxyRequest(r) {
		http.Error(w, "magpie gateway proxy is only available to local clients", http.StatusForbidden)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, magpieProxyPrefix)
	switch {
	case r.Method == http.MethodGet && path == "/v1/models":
	case r.Method == http.MethodPost && path == "/v1/chat/completions":
	default:
		http.NotFound(w, r)
		return
	}

	target := "http://127.0.0.1:3425" + path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	body := http.MaxBytesReader(w, r.Body, 32<<20)
	request, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		http.Error(w, "failed to create magpie request", http.StatusBadGateway)
		return
	}
	for _, name := range []string{"Authorization", "Content-Type", "Accept"} {
		if value := r.Header.Get(name); value != "" {
			request.Header.Set(name, value)
		}
	}

	response, err := magpieProxyClient.Do(request)
	if err != nil {
		s.logger.Warn("failed to reach the Magpie gateway", "error", err)
		http.Error(w, "failed to reach the Magpie gateway", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()

	if contextType := response.Header.Get("Content-Type"); contextType != "" {
		w.Header().Set("Content-Type", contextType)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(response.StatusCode)

	flusher, _ := w.(http.Flusher)
	writer := &magpieProxyWriter{writer: w, flusher: flusher}
	_, _ = io.Copy(writer, response.Body)
}

type magpieProxyWriter struct {
	writer  io.Writer
	flusher http.Flusher
}

func (w *magpieProxyWriter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	if w.flusher != nil {
		w.flusher.Flush()
	}
	return n, err
}

var magpieProxyClient = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func isLocalMagpieProxyRequest(r *http.Request) bool {
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	if !isLoopbackHost(host) {
		return false
	}
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	return isLoopbackHost(remote)
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
