/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

// ticketLifetime is how long a ticket of a sign in stands.
//
// The ticket is all that the address of the page that finishes a sign in
// carries. That address stands in the history of the browser, in the log of
// the instance and in the `Referer` of the requests of the page, so the token
// of the account never goes into it: a minute is long enough for the page to
// ask for the token of the ticket and short enough that a ticket read out of a
// log is spent before it is read.
const ticketLifetime = 60 * time.Second

// ticketStore keeps the tickets of the sign ins of the instance and the token
// each of them stands for.
//
// The store lives in the process rather than in the Redis of the instance,
// because a ticket stands for a minute and only the process that issued it is
// asked to spend it: the callback of the service and the page it hands the
// browser to reach the same instance. An instance of more than one process
// would have to keep the store in the Redis that the instance already names.
type ticketStore struct {
	mu   sync.Mutex
	byID map[string]ticket

	// now is the clock of the store, so that the test of the lifetime of a
	// ticket does not wait for the minute of it.
	now func() time.Time
}

// ticket is a token of an account and the moment its ticket stops answering.
type ticket struct {
	token   string
	expires time.Time
}

// newTicketStore returns an empty store.
func newTicketStore() *ticketStore {
	return &ticketStore{byID: map[string]ticket{}, now: time.Now}
}

// issue writes a ticket for the given token and answers with the ticket.
func (s *ticketStore) issue(token string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := base64.RawURLEncoding.EncodeToString(raw)

	now := s.now()

	s.mu.Lock()
	defer s.mu.Unlock()

	// A ticket that nobody spends stays here until its minute ends, so the
	// sweep rides on the issue rather than on a timer of its own.
	for held, value := range s.byID {
		if now.After(value.expires) {
			delete(s.byID, held)
		}
	}
	s.byID[id] = ticket{token: token, expires: now.Add(ticketLifetime)}

	return id, nil
}

// take answers the token of the given ticket and spends the ticket.
//
// A ticket answers once: the answer after the first finds nothing, and so does
// a ticket whose minute ended.
func (s *ticketStore) take(id string) (string, bool) {
	if id == "" {
		return "", false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	held, ok := s.byID[id]
	if !ok {
		return "", false
	}
	delete(s.byID, id)

	if s.now().After(held.expires) {
		return "", false
	}
	return held.token, true
}

// serveOAuthTicket answers the page that finishes a sign in with the token of
// the ticket that the callback of the service wrote for it.
//
// The upstream backend has no such route, because the sign in through a
// service is not one of its features: the route exists here so that the
// address of the page carries a ticket instead of the token (see
// ticketLifetime).
func (s *Service) serveOAuthTicket(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "the request of the ticket is not JSON", http.StatusBadRequest)
		return
	}

	token, ok := s.tickets.take(body.Ticket)
	if !ok {
		http.Error(w, "the ticket is not one the instance issued, or it is spent", http.StatusNotFound)
		return
	}

	// The answer holds the token of an account, so no cache of the browser and
	// no proxy of the way may keep it.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"token": token}); err != nil {
		s.logger.Error("write the answer of a ticket", "error", err)
	}
}
