/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestEveryRequestCarriesTheNameTheInstanceMadeIt covers the middleware of the
// names of the requests: every request is named, the name goes to the caller
// in the header of the answer, and two requests are named apart, for a name
// that repeats tells two requests apart not at all.
func TestEveryRequestCarriesTheNameTheInstanceMadeIt(t *testing.T) {
	handler := RequestIDMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := RequestID(r.Context()); id == "" {
			t.Error("the handler of the request read no name out of the context of it")
		} else {
			w.Header().Set("Echoed", id)
		}
	}))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/api/anything", nil))
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/api/anything", nil))

	name := first.Header().Get("X-Request-Id")
	if name == "" {
		t.Fatal("the answer of the request names no identifier")
	}
	if name != first.Header().Get("Echoed") {
		t.Errorf("the name in the header %q is not the name in the context %q", name, first.Header().Get("Echoed"))
	}
	if second.Header().Get("X-Request-Id") == name {
		t.Errorf("two requests were named %q alike", name)
	}
}

// TestTheNameOfTheRequestIsNotTheOneTheCallerNames covers the identifier a
// caller names in its own header: a caller that named its own requests would
// write into the log of the instance whatever it wanted to write there, so the
// name of the request is made by the instance alone.
func TestTheNameOfTheRequestIsNotTheOneTheCallerNames(t *testing.T) {
	handler := RequestIDMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := RequestID(r.Context()); id == "the-name-the-caller-chose" {
			t.Error("the name the caller chose went into the context of the request")
		}
	}))

	request := httptest.NewRequest(http.MethodGet, "/api/anything", nil)
	request.Header.Set("X-Request-Id", "the-name-the-caller-chose")
	handler.ServeHTTP(httptest.NewRecorder(), request)
}

// TestTheLogOfTheRequestNamesItsIdentifier covers the line the middleware of
// the log writes: the line carries the name of the request, so that a reader
// of the log may follow one request through it.
func TestTheLogOfTheRequestNamesItsIdentifier(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&out, nil))

	chain := RequestIDMiddleware()(LoggingMiddleware(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})))
	chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/anything", nil))

	line := out.String()
	if !strings.Contains(line, "requestId=") {
		t.Fatalf("the line of the request names no identifier: %s", line)
	}
	if strings.Contains(line, `requestId=""`) {
		t.Fatalf("the identifier of the request is empty: %s", line)
	}
}

// TestTheRequestWithoutANameIsLogged covers a request that went through no
// middleware of the names: the line of the log of it holds no identifier, and
// the line is written all the same.
func TestTheRequestWithoutANameIsLogged(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&out, nil))

	chain := LoggingMiddleware(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/anything", nil))

	if !strings.Contains(out.String(), `requestId=""`) {
		t.Fatalf("the line of a request without a name holds one: %s", out.String())
	}
}

// TestTheLineOfAPanicNamesItsRequest covers a handler that panics: the line
// the middleware of the panics writes carries the name of the request, and the
// name it carries is the name the answer holds, so a panic in the log of the
// instance is found beside the request it belongs to, where a panic without a
// name stands in the log alone.
func TestTheLineOfAPanicNamesItsRequest(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&out, nil))

	recorder := httptest.NewRecorder()
	chain := RecoverMiddleware(logger)(RequestIDMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("the handler of the test gave up")
	})))
	chain.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/anything", nil))

	line := out.String()
	if !strings.Contains(line, "panic while serving request") {
		t.Fatalf("the panic was not written into the log: %s", line)
	}
	if !strings.Contains(line, "requestId=") || strings.Contains(line, `requestId=""`) {
		t.Fatalf("the line of the panic names no request: %s", line)
	}
	if name := recorder.Header().Get("X-Request-Id"); !strings.Contains(line, "requestId="+name) {
		t.Fatalf("the line of the panic names %q, want the name the answer holds %q", line, name)
	}
}

// TestThePanicOfAnUnnamedRequestStandsWithoutAName covers a request that went
// through no middleware of the names: the panic line of it carries no name,
// and the line is written all the same.
func TestThePanicOfAnUnnamedRequestStandsWithoutAName(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&out, nil))

	chain := RecoverMiddleware(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("the handler of the test gave up")
	}))
	chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/anything", nil))

	line := out.String()
	if !strings.Contains(line, "panic while serving request") {
		t.Fatalf("the panic was not written into the log: %s", line)
	}
	if strings.Contains(line, "requestId=") {
		t.Fatalf("the panic of a request without a name holds one: %s", line)
	}
}
