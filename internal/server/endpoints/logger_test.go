/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// TestTheNoticeOfAHandlerNamesItsRequest covers the logger the handlers of the
// endpoints write their notices with: the notice carries the name of the
// request, so that a reader of the log may find the notices of one request
// beside the line of the request itself.
func TestTheNoticeOfAHandlerNamesItsRequest(t *testing.T) {
	var out bytes.Buffer
	deps := &api.Deps{Logger: slog.New(slog.NewTextHandler(&out, nil))}

	loggerOf(&api.Request{Deps: deps, RequestID: "a-name"}).Info("a notice of the handler")

	if !bytes.Contains(out.Bytes(), []byte(`requestId=a-name`)) {
		t.Fatalf("the notice of the handler names no request: %s", out.String())
	}
}

// TestTheNoticeWithoutANameCarriesNone covers a request that went through no
// middleware of the names: the notice of its handlers carries no name, and the
// notice is written all the same.
func TestTheNoticeWithoutANameCarriesNone(t *testing.T) {
	var out bytes.Buffer
	deps := &api.Deps{Logger: slog.New(slog.NewTextHandler(&out, nil))}

	loggerOf(&api.Request{Deps: deps}).Info("a notice of the handler")

	if bytes.Contains(out.Bytes(), []byte("requestId=")) {
		t.Fatalf("the notice of a request without a name holds one: %s", out.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("a notice of the handler")) {
		t.Fatalf("the notice was not written: %s", out.String())
	}
}
