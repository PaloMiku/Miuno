/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package fanout holds the timelines of the instance.
//
// The upstream backend keeps them in Redis, so that several instances share
// them. This port keeps them in the process, which holds as long as the
// instance runs.
//
// The plan of v7 moves the timelines of a full instance into the Redis of the
// instance, so that the nodes of it share them: the store of the process is
// one implementation of the interface below, and the Redis is the other one.
// The two are held to the same contract, and a standalone instance keeps the
// one of the process.
package fanout

import (
	"sort"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/mid"
)

// RoleMaxlen is the size of the timeline of a role.
//
// The upstream backend pushes the notes of a role into a list of a thousand
// notes.
const RoleMaxlen = 1000

// The time a note may be late by and still be pushed into a timeline.
//
// The upstream backend refuses a note that is older than this, because a note
// that is late breaks the order of the pages of a timeline.
const lateThreshold = 3 * time.Minute

// TimelineStore holds the timelines of the instance.
//
// The interface is the contract the two implementations hold: the store of
// the process and the store of the Redis answer the same way, and the test of
// the contract runs against both of them.
type TimelineStore interface {
	// Push puts a note at the front of a timeline.
	Push(name, id string, maxlen int)
	// Get returns the identifiers of the notes of a timeline.
	Get(name string, untilID, sinceID *string) []string
	// Remove takes a note out of a timeline.
	Remove(name, id string)
	// Purge throws a timeline away.
	Purge(name string)
}

// Store holds the timelines of the instance in the process.
//
// It is safe for concurrent use.
type Store struct {
	mu        sync.RWMutex
	timelines map[string][]string
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{timelines: map[string][]string{}}
}

// Default is the process wide store that the backend keeps its timelines in.
//
// A full instance replaces the store of the process with the one of its
// Redis, and a standalone instance keeps this one.
var Default TimelineStore = NewStore()

// Push puts a note at the front of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.push: a note
// that is late is only pushed when it is newer than the oldest note of the
// timeline, and the timeline never grows past its size.
func (s *Store) Push(name, id string, maxlen int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	list := s.timelines[name]

	created, err := mid.ParseAID(id)
	if err == nil && created.Before(time.Now().Add(-lateThreshold)) {
		// The note is late, so it only belongs in the timeline when it is
		// newer than the oldest note of it.
		if len(list) > 0 {
			oldest, err := mid.ParseAID(list[len(list)-1])
			if err != nil || !created.After(oldest) {
				return
			}
		}
	}

	list = append([]string{id}, list...)

	if maxlen > 0 && len(list) > maxlen {
		list = list[:maxlen]
	}

	s.timelines[name] = list
}

// Get returns the identifiers of the notes of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.get: the
// timeline is read from the newest note to the oldest one, unless the caller
// asks for the notes that are newer than a moment.
func (s *Store) Get(name string, untilID, sinceID *string) []string {
	s.mu.RLock()
	list := make([]string, len(s.timelines[name]))
	copy(list, s.timelines[name])
	s.mu.RUnlock()

	out := make([]string, 0, len(list))
	for _, id := range list {
		if untilID != nil && id >= *untilID {
			continue
		}
		if sinceID != nil && id <= *sinceID {
			continue
		}
		out = append(out, id)
	}

	if sinceID != nil && untilID == nil {
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}

	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

// Remove takes a note out of a timeline.
//
// The rules are the ones of the upstream FanoutTimelineService.remove.
func (s *Store) Remove(name, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	list := s.timelines[name]
	out := list[:0]
	for _, item := range list {
		if item == id {
			continue
		}
		out = append(out, item)
	}
	s.timelines[name] = out
}

// Purge throws a timeline away.
//
// The rules are the ones of the upstream FanoutTimelineService.purge.
func (s *Store) Purge(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.timelines, name)
}
