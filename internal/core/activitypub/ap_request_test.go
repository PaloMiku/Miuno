/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// documentOf renders a document of the federation that names the address.
func documentOf(id string) string {
	return fmt.Sprintf(`{"@context":"https://www.w3.org/ns/activitystreams","id":%q,"type":"Person"}`, id)
}

// answerDocument answers every request of a server with the document.
func answerDocument(document string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ContentTypeActivityJSON)
		_, _ = w.Write([]byte(document))
	}
}

// plainClient sends a request with the client of the standard library, for the
// servers of the tests hold their pages on the loopback network, which the
// guard of the instance holds back.
type plainClient struct{}

// Do sends the request and returns the answer of it.
func (plainClient) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	return http.DefaultClient.Do(req.WithContext(ctx))
}

// TestGetRefusesDocumentOfAnotherHostOnRedirect covers the activity that an
// instance of the other networks answers with for the address of another
// instance: the document of the redirect names the address of the server that
// answered it, and the reader refuses it, because the instance asked for the
// document of the other address.
func TestGetRefusesDocumentOfAnotherHostOnRedirect(t *testing.T) {
	injected := httptest.NewServer(nil)
	defer injected.Close()

	injected.Config.Handler = answerDocument(documentOf(injected.URL + "/users/injected"))

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, injected.URL+"/users/injected", http.StatusFound)
	}))
	defer redirect.Close()

	service := &RequestService{Client: plainClient{}}

	_, err := service.Get(context.Background(), redirect.URL+"/users/alice")
	if err == nil {
		t.Fatal("the document of another host was read")
	}
}

// TestGetRefusesDocumentThatNamesAnotherAddress covers the answer that holds a
// document of another address without a redirect.
func TestGetRefusesDocumentThatNamesAnotherAddress(t *testing.T) {
	server := httptest.NewServer(nil)
	defer server.Close()

	server.Config.Handler = answerDocument(documentOf("https://other.example/users/alice"))

	service := &RequestService{Client: plainClient{}}

	_, err := service.Get(context.Background(), server.URL+"/users/alice")
	if err == nil {
		t.Fatal("the document of another address was read")
	}
}

// TestGetReadsDocumentOfTheAddress covers the answer of the address that was
// asked for, which the reader hands to the caller.
func TestGetReadsDocumentOfTheAddress(t *testing.T) {
	server := httptest.NewServer(nil)
	defer server.Close()

	id := server.URL + "/users/alice"
	server.Config.Handler = answerDocument(documentOf(id))

	service := &RequestService{Client: plainClient{}}

	document, err := service.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("read the document of the address: %v", err)
	}
	if document["id"] != id {
		t.Fatalf("the document names %v, want %v", document["id"], id)
	}
}

// TestTheUnwiredClientSendsNoRequest covers the service that the instance
// wired no client into: the request leaves not at all, because a request of
// the federation that leaves without the guard is worse than one that leaves
// not at all.
func TestTheUnwiredClientSendsNoRequest(t *testing.T) {
	var asked bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = true
	}))
	defer server.Close()

	service := &RequestService{}
	_, err := service.Get(context.Background(), server.URL+"/users/alice")
	if err == nil {
		t.Fatal("the request of a service without a client was sent")
	}
	if asked {
		t.Error("the server of the address was asked without the guard")
	}
	if !strings.Contains(err.Error(), "not wired") {
		t.Errorf("the answer says %q, want the client that is not wired", err)
	}
}
