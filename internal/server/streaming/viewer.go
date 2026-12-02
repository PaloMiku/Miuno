/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package streaming

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// viewerState is what the stream knows about one user.
//
// The maps are built once and only read afterwards, so the state of a user may
// be handed to every connection of that user.
type viewerState struct {
	// following holds the users the user follows, and whether the user
	// wants their replies as well.
	following map[string]bool
	// followingChannels holds the channels the user follows.
	followingChannels map[string]bool
	// mutingChannels holds the channels the user muted.
	mutingChannels map[string]bool
	// mutingUsers holds the users the user muted.
	mutingUsers map[string]bool
	// blockedUsers holds the users that blocked the user.
	blockedUsers map[string]bool
	// mutingRenotes holds the users whose renotes the user muted.
	mutingRenotes map[string]bool
	// visitorVisibility tells who may read a note of a visitor.
	visibility string
}

// viewerCache holds the state of the users that the connections read.
//
// The upstream backend keeps the state of a user on the connection of that
// user and reads it again every ten seconds, so an account that keeps five
// connections open - a browser, a phone, a deck column of each - pays seven
// queries per connection per window. The state of an account is the state of
// the account, so the connections of one account share one read of it, and the
// read is repeated no more often than the interval of the connection.
//
// It is safe for concurrent use.
type viewerCache struct {
	mu      sync.Mutex
	entries map[string]*viewerEntry
	ttl     time.Duration
	// sweptAt is the moment the entries were swept last.
	//
	// A cache that walked its entries on the arrival of every new user paid
	// for every entry of the instance on every connection that the cache did
	// not hold yet, under the lock that every refresh of every user takes. The
	// walk is done once per life of an entry instead.
	sweptAt time.Time
}

// viewerEntry is the state of one user in the cache.
type viewerEntry struct {
	// mu is held while the state is read, so that the connections of a user
	// that refresh at the same moment read the state once rather than once
	// each: the ones that arrive during a read wait for it and take its
	// answer.
	mu sync.Mutex
	// readAt is the moment the state was read, in Unix nanoseconds.
	//
	// It is atomic because the sweep of the cache reads it while a read of
	// the state may be running, and a read of the state touches neither the
	// cache nor the other connections.
	readAt atomic.Int64
	state  viewerState
	loaded bool
}

// newViewerCache returns a cache whose entries live for the given time.
func newViewerCache(ttl time.Duration) *viewerCache {
	return &viewerCache{entries: map[string]*viewerEntry{}, ttl: ttl}
}

// load answers with the state of the user, reading it when the entry of the
// user is older than the life of an entry.
func (c *viewerCache) load(ctx context.Context, userID string, read func(context.Context) (viewerState, error)) (viewerState, error) {
	entry := c.entry(userID)

	entry.mu.Lock()
	defer entry.mu.Unlock()

	if entry.loaded && time.Since(time.Unix(0, entry.readAt.Load())) < c.ttl {
		return entry.state, nil
	}

	state, err := read(ctx)
	if err != nil {
		return viewerState{}, err
	}

	entry.state = state
	entry.readAt.Store(time.Now().UnixNano())
	entry.loaded = true
	return state, nil
}

// replace rewrites the state of a user that is in the cache.
//
// A relation that changes makes the connection that heard of it read its
// followings again. The other connections of the same user would keep the
// relations of the moment the entry was read for the rest of its life, which
// is longer than the ten seconds the upstream backend keeps them for, so the
// entry is rewritten rather than read again: the state was read a moment ago
// and only one part of it changed.
//
// A user without an entry is left without one: its next read reads the state.
func (c *viewerCache) replace(userID string, update func(viewerState) viewerState) {
	c.mu.Lock()
	entry, ok := c.entries[userID]
	c.mu.Unlock()
	if !ok {
		return
	}

	entry.mu.Lock()
	entry.state = update(entry.state)
	entry.readAt.Store(time.Now().UnixNano())
	entry.mu.Unlock()
}

// entry returns the entry of a user, making one when there is none.
func (c *viewerCache) entry(userID string) *viewerEntry {
	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, ok := c.entries[userID]; ok {
		return entry
	}

	// The entries of the users that went away are dropped as the new ones
	// arrive, because an entry holds the followings and the mute lists of a
	// user and the accounts of an instance outnumber the connections of it.
	// The walk is bounded to one per life of an entry, so that a burst of
	// connections does not walk the cache of the instance once per connection.
	now := time.Now()
	if now.Sub(c.sweptAt) >= c.ttl {
		for id, entry := range c.entries {
			if now.Sub(time.Unix(0, entry.readAt.Load())) >= c.ttl {
				delete(c.entries, id)
			}
		}
		c.sweptAt = now
	}

	entry := &viewerEntry{}
	// The entry is dated from the moment it is made rather than from its
	// first read, so that the sweep of the next arrival keeps it while its
	// read is still running.
	entry.readAt.Store(now.UnixNano())
	c.entries[userID] = entry
	return entry
}

// viewer holds what a connection knows about its user.
type viewer struct {
	pool  *db.Pool
	user  *sqlc.User
	cache *viewerCache

	mu    sync.RWMutex
	state viewerState
}

// newViewer returns a viewer for the user.
func newViewer(pool *db.Pool, u *sqlc.User, cache *viewerCache) *viewer {
	return &viewer{pool: pool, user: u, cache: cache}
}

// refresh reads the state of the user again, unless the connections of the
// user read it a moment ago.
func (v *viewer) refresh(ctx context.Context) error {
	state, err := v.cache.load(ctx, v.user.ID, v.read)
	if err != nil {
		return err
	}

	v.mu.Lock()
	v.state = state
	v.mu.Unlock()

	return nil
}

// read reads the state of the user from the database.
func (v *viewer) read(ctx context.Context) (viewerState, error) {
	following, err := v.followings(ctx)
	if err != nil {
		return viewerState{}, err
	}

	q := sqlc.New(v.pool)

	channelIDs, err := q.ChannelFollowingIDsOfUser(ctx, v.user.ID)
	if err != nil {
		return viewerState{}, fmt.Errorf("stream: read the followed channels: %w", err)
	}
	followingChannels := idSet(channelIDs)

	mutedChannelIDs, err := q.ChannelMutingIDsOfUser(ctx, sqlc.ChannelMutingIDsOfUserParams{
		UserID: v.user.ID,
		Now:    sqlc.At(time.Now()),
	})
	if err != nil {
		return viewerState{}, fmt.Errorf("stream: read the muted channels: %w", err)
	}
	mutingChannels := idSet(mutedChannelIDs)

	muteeIDs, err := q.UserMuteeIDs(ctx, v.user.ID)
	if err != nil {
		return viewerState{}, fmt.Errorf("stream: read the muted users: %w", err)
	}
	mutingUsers := idSet(muteeIDs)

	blockerIDs, err := q.UserBlockerIDs(ctx, v.user.ID)
	if err != nil {
		return viewerState{}, fmt.Errorf("stream: read the blocked users: %w", err)
	}
	blockedUsers := idSet(blockerIDs)

	renoteMuteeIDs, err := q.UserRenoteMuteeIDs(ctx, v.user.ID)
	if err != nil {
		return viewerState{}, fmt.Errorf("stream: read the muted renotes: %w", err)
	}
	mutingRenotes := idSet(renoteMuteeIDs)

	instance, err := meta.Load(ctx, v.pool)
	if err != nil {
		return viewerState{}, err
	}

	return viewerState{
		following:         following,
		followingChannels: followingChannels,
		mutingChannels:    mutingChannels,
		mutingUsers:       mutingUsers,
		blockedUsers:      blockedUsers,
		mutingRenotes:     mutingRenotes,
		visibility:        instance.UGCVisibilityForVisitor,
	}, nil
}

// reloadFollowings reads the users the user follows again.
//
// The upstream backend drops the followings it cached when a relation
// changes, so that the connection sees the relation right away.
func (v *viewer) reloadFollowings(ctx context.Context) error {
	following, err := v.followings(ctx)
	if err != nil {
		return err
	}

	v.mu.Lock()
	v.state.following = following
	v.mu.Unlock()

	v.cache.replace(v.user.ID, func(state viewerState) viewerState {
		state.following = following
		return state
	})

	return nil
}

// followings reads the users the user follows.
//
// The second value tells whether the user wants the replies of that user as
// well.
func (v *viewer) followings(ctx context.Context) (map[string]bool, error) {
	rows, err := sqlc.New(v.pool).UserFollowingsWithReplies(ctx, v.user.ID)
	if err != nil {
		return nil, fmt.Errorf("stream: read the followings: %w", err)
	}

	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.FolloweeID] = row.WithReplies
	}
	return out, nil
}

// idSet turns a list of identifiers into a set.
func idSet(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// follows reports whether the user follows the other one.
func (v *viewer) follows(id string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	_, ok := v.state.following[id]
	return ok
}

// followsWithReplies reports whether the user follows the other one and
// wants its replies as well.
func (v *viewer) followsWithReplies(id string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state.following[id]
}

// followsChannel reports whether the user follows the channel.
func (v *viewer) followsChannel(id string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state.followingChannels[id]
}

// mutedChannels returns the channels the user muted.
func (v *viewer) mutedChannels() map[string]bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state.mutingChannels
}

// mutedUsers returns the users the user muted.
func (v *viewer) mutedUsers() map[string]bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state.mutingUsers
}

// blockers returns the users that blocked the user.
func (v *viewer) blockers() map[string]bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state.blockedUsers
}

// renoteMuting returns the users whose renotes the user muted.
func (v *viewer) renoteMuting() map[string]bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state.mutingRenotes
}

// visitorVisibility tells who may read a note of a visitor.
func (v *viewer) visitorVisibility() string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.state.visibility
}
