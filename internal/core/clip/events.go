/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package clip

import (
	"time"

	"github.com/PaloMiku/miuno/internal/stream"
)

// clipUpdateWindow is the time the changes of a clip are gathered in.
//
// The number is the one of the upstream ClipService.UPDATED_THROTTLE_MS. It is
// a variable rather than a constant so that a test may shorten the window
// instead of waiting three seconds for the end of it.
var clipUpdateWindow = 3 * time.Second

// clipUpdate is a change of a clip that waits for the end of its window.
type clipUpdate struct {
	// timer fires when the window of the clip ends.
	timer *time.Timer
	// trailing tells that the clip changed again inside the window, so the
	// end of the window has something to say.
	trailing bool
}

// publishUpdated tells the connections that watch a clip that it changed.
//
// The rules are the ones of the upstream ClipService.publishUpdated: a clip
// that many accounts watch would send a reload to every one of them on every
// change of it, which is a spike of the instance for a clip that an account
// fills with notes, so a burst of changes is told twice - once when the burst
// begins, and once when the window of it ends - rather than once per change.
//
// The first change of a burst is told at once and not after the window,
// because a client that waits for the end of the window for a single change
// would be told of it three seconds late.
func (s *Service) publishUpdated(clipID string) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()

	pending, ok := s.pending[clipID]
	if !ok {
		publishClip(clipID, stream.EventClipUpdated)
		s.pending[clipID] = &clipUpdate{
			timer: time.AfterFunc(clipUpdateWindow, func() { s.flushUpdated(clipID) }),
		}
		return
	}

	// A change inside the window is not told, and the window waits for the
	// last of them rather than for the first: a clip that is filled for ten
	// seconds is told when the filling stops.
	pending.trailing = true
	pending.timer.Stop()
	pending.timer.Reset(clipUpdateWindow)
}

// flushUpdated tells the change that a window gathered.
func (s *Service) flushUpdated(clipID string) {
	s.pendingMu.Lock()
	pending := s.pending[clipID]
	delete(s.pending, clipID)
	s.pendingMu.Unlock()

	if pending != nil && pending.trailing {
		publishClip(clipID, stream.EventClipUpdated)
	}
}

// cancelUpdated drops the window of a clip that is about to be deleted.
//
// A clip that is gone is told by the deletion of it, and the change that the
// window holds is a clip that is not there any more.
func (s *Service) cancelUpdated(clipID string) {
	s.pendingMu.Lock()
	pending := s.pending[clipID]
	delete(s.pending, clipID)
	s.pendingMu.Unlock()

	if pending != nil {
		pending.timer.Stop()
	}
}

// publishClip announces a change of a clip to the connections that watch it.
func publishClip(clipID, eventType string) {
	if clipID == "" {
		return
	}

	stream.Default.Publish(stream.Event{
		Type: string(stream.DeliveryClip),
		Body: stream.ClipStreamEvent{
			ClipID: clipID,
			Type:   eventType,
		},
	})
}
