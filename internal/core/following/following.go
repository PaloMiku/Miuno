/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package following holds the follow relations of the instance.
//
// The upstream backend keeps the relations in UserFollowingService, together
// with the delivery of the federated follow activities. This port keeps the
// relations and the events of the stream, and asks the deliverer of the
// instance to carry the activities of the follow to the instances of the
// other networks.
package following

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/webhook"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The errors of the follow relations.
//
// The upstream backend raises them as identifiable errors, and every endpoint
// translates them into an error of its own. The port raises them the same way,
// so that the endpoints can tell them apart.
var (
	// ErrAlreadyFollowing reports that the follower already follows the
	// followee.
	ErrAlreadyFollowing = errors.New("following: the user already follows that user")
	// ErrBlocking reports that the follower blocks the followee.
	ErrBlocking = errors.New("following: the caller blocks that user")
	// ErrBlocked reports that the followee blocks the follower.
	ErrBlocked = errors.New("following: the caller is blocked by that user")
	// ErrNotFollowing reports that the follower does not follow the followee.
	ErrNotFollowing = errors.New("following: the caller does not follow that user")
	// ErrNoFollowRequest reports that there is no follow request to accept.
	ErrNoFollowRequest = errors.New("following: there is no follow request")
	// ErrFollowRequestNotFound reports that the follow request is not there.
	ErrFollowRequestNotFound = errors.New("following: the follow request is not there")
	// ErrFolloweeIsYourself reports that a user tried to follow itself.
	ErrFolloweeIsYourself = errors.New("following: the followee is the follower")
)

// The ways a follow can end.
//
// The upstream backend tells the two of them apart in the branch of the inbox
// of it: a follow that was accepted is told to the other instance with the
// activity of the accepting, and a follow that waits for the approval of the
// followee is told nothing until the followee answers it.
//
// Source: packages/backend/src/core/UserFollowingService.ts:231-233
type FollowResult int

const (
	// FollowNone reports that no relation was written: the follow was
	// refused, or the relation was there already.
	FollowNone FollowResult = iota
	// FollowRequested reports that the followee has to accept the follow
	// first.
	FollowRequested
	// FollowAccepted reports that the relation was written.
	FollowAccepted
)

// Service keeps the follow relations of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config

	// deliverer delivers the activities of the relations to the instances of
	// the other networks, and queue holds the jobs of the hooks of them.
	deliverer Deliverer
	queue     queue.Backend
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{queries: queries, pool: pool, cfg: cfg}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithDeliverer makes the service deliver its activities through the given
// deliverer.
//
// A nil deliverer is ignored, and the service delivers nothing.
func WithDeliverer(d Deliverer) ServiceOption {
	return func(s *Service) {
		if d != nil {
			s.deliverer = d
		}
	}
}

// WithQueue makes the service put its jobs into the given queue.
//
// A nil queue is ignored, and the service runs no job of its own.
func WithQueue(backend queue.Backend) ServiceOption {
	return func(s *Service) {
		if backend != nil {
			s.queue = backend
		}
	}
}

// FollowOptions configures a follow.
type FollowOptions struct {
	// WithReplies tells whether the follower wants the replies of the
	// followee as well. A nil value leaves the setting of the relation at
	// its default.
	WithReplies *bool
	// Silent keeps the events of the stream quiet.
	//
	// The upstream backend uses it when the follow comes from another
	// instance.
	Silent bool
	// RequestID is the identifier the activity of the follow carries. The
	// upstream backend writes it into the row of the request of the follow,
	// so that the answer of the followee names the request it answers.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts (createFollowRequest)
	RequestID string
}

// Follow makes the follower follow the followee.
//
// The rules are the ones of the upstream UserFollowingService.follow: a
// locked account, an account that was made too recently and a careful bot ask
// the followee for approval first, and a followee of another instance always
// does, because the follow has to be carried to it as the activity of the
// follow for it to be known there at all.
//
// It answers the way the follow ended, so that a caller that tells the other
// instance of the answer knows whether there is something to tell.
//
// Source: packages/backend/src/core/UserFollowingService.ts:104-234
func (s *Service) Follow(ctx context.Context, follower, followee *sqlc.User, opts FollowOptions) (FollowResult, error) {
	if follower.ID == followee.ID {
		return FollowNone, ErrFolloweeIsYourself
	}

	blocking, blocked, err := s.blocking(ctx, follower.ID, followee.ID)
	if err != nil {
		return FollowNone, err
	}
	if blocking {
		return FollowNone, ErrBlocking
	}
	if blocked {
		return FollowNone, ErrBlocked
	}

	following, err := s.Exists(ctx, follower.ID, followee.ID)
	if err != nil {
		return FollowNone, err
	}
	if following {
		// A follow of another instance that arrives again for a relation
		// that is already there refreshes the identifier of the activity,
		// so that taking the relation back names it.
		if follower.IsRemote() && followee.IsLocal() && opts.RequestID != "" {
			if err := s.queries.FollowingRequestIDUpdate(ctx, sqlc.FollowingRequestIDUpdateParams{
				RequestID:  nullableText(opts.RequestID),
				FollowerID: follower.ID,
				FolloweeID: followee.ID,
			}); err != nil {
				return FollowNone, fmt.Errorf("following: update the identifier of the relation: %w", err)
			}
		}
		return FollowNone, ErrAlreadyFollowing
	}

	profile, err := user.NewService(s.pool, s.queries, s.cfg).Profile(ctx, followee.ID)
	if err != nil {
		return FollowNone, err
	}
	if profile == nil {
		return FollowNone, fmt.Errorf("following: the profile of %s is missing", followee.ID)
	}

	// The default of the instance is only read when the account has set none
	// of its own, so that a follow of an account that made its own setting
	// costs no second read.
	instanceSeconds := 0
	if profile.FollowApprovalLocalSeconds == nil {
		instanceSeconds = s.instanceFollowApprovalLocalSeconds(ctx)
	}

	if s.needsApproval(profile, follower, followee, instanceSeconds) {
		autoAccept := false

		// An account that already follows the follower is accepted right
		// away.
		if profile.AutoAcceptFollowed {
			isFollowed, err := s.Exists(ctx, followee.ID, follower.ID)
			if err != nil {
				return FollowNone, err
			}
			autoAccept = isFollowed
		}

		if !autoAccept {
			if err := s.CreateFollowRequest(ctx, follower, followee, opts.WithReplies, opts.RequestID); err != nil {
				return FollowNone, err
			}
			return FollowRequested, nil
		}
	}

	if err := s.insertFollowing(ctx, followee, follower, opts, true); err != nil {
		return FollowNone, err
	}
	return FollowAccepted, nil
}

// needsApproval reports whether the followee has to accept the follow.
//
// The rules are the ones of the upstream UserFollowingService.follow, and
// instanceSeconds is the default of the instance for an account that has set
// no follow approval of its own. A followee of another instance is always
// asked, whatever its settings say: the follow of an account of the instance
// reaches the instance of the followee only as the activity of the follow,
// and the request of the follow is the step that carries it there.
//
// Source: packages/backend/src/core/UserFollowingService.ts:177-183
func (s *Service) needsApproval(profile *sqlc.UserProfile, follower, followee *sqlc.User, instanceSeconds int) bool {
	if followee.Host != nil {
		return true
	}
	if followee.IsLocked {
		return true
	}
	if profile.CarefulBot && follower.IsBot {
		return true
	}
	return s.requiresApprovalByAge(profile, follower, instanceSeconds)
}

// requiresApprovalByAge reports whether the follower is too new to be
// followed right away.
//
// The rules are the ones of the upstream shouldRequireFollowApproval. The port
// holds the local rule only, and an account that has set none of it falls back
// to the default of the instance.
//
// A follower of another instance is never held back: its identifier carries the
// moment the port first heard of it, not the moment it was made, so an age read
// out of it would hold back accounts that are years old. The upstream backend
// judges such a follower by followApprovalRemoteSeconds instead, which the port
// does not read.
func (s *Service) requiresApprovalByAge(profile *sqlc.UserProfile, follower *sqlc.User, instanceSeconds int) bool {
	if follower.Host != nil {
		return false
	}

	seconds := instanceSeconds
	if profile.FollowApprovalLocalSeconds != nil {
		seconds = int(*profile.FollowApprovalLocalSeconds)
	}
	if seconds <= 0 {
		return false
	}

	createdAt, err := mid.ParseAID(follower.ID)
	if err != nil {
		return false
	}

	return time.Since(createdAt) < time.Duration(seconds)*time.Second
}

// instanceFollowApprovalLocalSeconds reads the default of the instance for the
// follow approval of a new local account.
//
// The default is a guard rather than a rule the follow needs, so a setting that
// cannot be read leaves the follow on the rules the account itself made.
func (s *Service) instanceFollowApprovalLocalSeconds(ctx context.Context) int {
	m, err := meta.Load(ctx, s.pool)
	if err != nil {
		return 0
	}
	return m.DefaultFollowApprovalLocalSeconds
}

// Unfollow makes the follower stop following the followee.
//
// The rules are the ones of the upstream UserFollowingService.unfollow. A
// caller that does not follow the followee is not an error: the upstream
// backend only writes a warning.
func (s *Service) Unfollow(ctx context.Context, follower, followee *sqlc.User, silent bool) error {
	following, err := s.Find(ctx, follower.ID, followee.ID)
	if err != nil {
		return err
	}
	if following == nil {
		// The upstream backend warns about it and returns.
		return nil
	}

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The relation and the two counters of it are written through the
		// transaction, so that a relation whose counters were not changed
		// never stays behind.
		q := s.queries.WithTx(tx)

		tag, err := q.FollowingDelete(ctx, following.ID)
		if err != nil {
			return fmt.Errorf("following: delete the relation: %w", err)
		}
		if tag == 0 {
			return nil
		}
		return s.adjustCounts(ctx, q, follower, followee, -1)
	})
	if err != nil {
		return err
	}

	s.publishInternal("unfollow", follower.ID, followee.ID)

	// The charts of the instance stop counting the follow. The relation is
	// gone whatever happens here, so a failure of the chart is a notice in
	// the log rather than an answer to the caller: a client that was told
	// the unfollow failed unfollows again.
	if err := chart.FollowingUpdated(ctx, s.pool, follower, followee, false); err != nil {
		logAfterWrite("stop counting the follow in the charts of the instance", err)
	}
	if followee.IsLocal() && follower.Host != nil {
		if err := chart.InstanceFollowing(ctx, s.pool, *follower.Host, false); err != nil {
			logAfterWrite("stop counting the follow in the chart of the instance of the follower", err)
		}
	}
	if follower.IsLocal() && followee.Host != nil {
		if err := chart.InstanceFollowers(ctx, s.pool, *followee.Host, false); err != nil {
			logAfterWrite("stop counting the follow in the chart of the instance of the followee", err)
		}
	}

	if !silent {
		packed, err := s.packUser(ctx, followee, follower, user.SchemaDetailed)
		if err != nil {
			return err
		}
		s.publishMain(follower.ID, "unfollow", packed)

		// The webhooks of the follower hear of the unfollow.
		if err := webhook.NewService(s.pool, s.queries, s.cfg, webhook.WithQueue(s.queue)).Notify(ctx, follower.ID, "unfollow", map[string]any{
			"user": packed,
		}); err != nil {
			return err
		}
	}

	// The instance of the followee hears that the follow was taken back,
	// whatever the events of the instance did: an account of the instance
	// that stops following an account of another instance has to tell the
	// instance of that account, or the follow stays there for good.
	//
	// The followee that takes a follower of another instance away tells the
	// instance of that follower with the activity of the refusal, so that it
	// does not follow an account that does not want the follow.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:404-413
	if follower.IsLocal() && !followee.IsLocal() {
		requestID := ""
		if following.RequestID != nil {
			requestID = *following.RequestID
		}
		s.deliver("unfollow", func(d Deliverer) error {
			return d.DeliverUndoFollow(ctx, follower, followee, requestID)
		})
	}
	if follower.IsRemote() && followee.IsLocal() {
		requestID := ""
		if following.RequestID != nil {
			requestID = *following.RequestID
		}
		s.deliver("follow refused", func(d Deliverer) error {
			return d.DeliverReject(ctx, follower, followee, requestID)
		})
	}

	return nil
}

// CreateFollowRequest asks the followee to accept the follow.
//
// The rules are the ones of the upstream
// UserFollowingService.createFollowRequest. The identifier of the activity of
// the follow is written into the row of the request, so that the answer of
// the followee names the request it answers, and the request of an account of
// the instance is carried to the instance of the followee as the activity of
// the follow.
//
// Source: packages/backend/src/core/UserFollowingService.ts:491-551
func (s *Service) CreateFollowRequest(ctx context.Context, follower, followee *sqlc.User, withReplies *bool, requestID string) error {
	if follower.ID == followee.ID {
		return nil
	}

	blocking, blocked, err := s.blocking(ctx, follower.ID, followee.ID)
	if err != nil {
		return err
	}
	if blocking {
		return ErrBlocking
	}
	if blocked {
		return ErrBlocked
	}

	rowID := mid.AID(time.Now())

	// The old request of the follower is replaced by the new one.
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The request is written through the transaction, so that the old
		// request and the new one are not on the table together.
		q := s.queries.WithTx(tx)

		if err := q.FollowRequestPairDelete(ctx, sqlc.FollowRequestPairDeleteParams{
			FolloweeID: followee.ID,
			FollowerID: follower.ID,
		}); err != nil {
			return fmt.Errorf("following: delete the old follow request: %w", err)
		}

		if err := q.FollowRequestCreate(ctx, sqlc.FollowRequestCreateParams{
			ID:          rowID,
			FolloweeID:  followee.ID,
			FollowerID:  follower.ID,
			RequestID:   nullableText(requestID),
			WithReplies: withRepliesValue(withReplies),
		}); err != nil {
			return fmt.Errorf("following: insert the follow request: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// The followee hears of the request.
	if followee.IsLocal() {
		packedFollower, err := s.packUser(ctx, follower, followee, user.SchemaLite)
		if err != nil {
			return err
		}
		s.publishMain(followee.ID, "receiveFollowRequest", packedFollower)

		// The followee is told of the request.
		if err := notification.NewService(s.pool, s.queries, s.cfg).Create(ctx, followee.ID, sqlc.Notification{
			Type:       "receiveFollowRequest",
			NotifierID: follower.ID,
		}); err != nil {
			return err
		}

		if err := s.publishMeUpdated(ctx, followee); err != nil {
			return err
		}
	}

	// The instance of the followee hears the request itself, under the
	// identifier the caller gave or the one of the row of the request.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:547-550
	if follower.IsLocal() && !followee.IsLocal() {
		s.deliver("follow request", func(d Deliverer) error {
			return d.DeliverFollow(ctx, follower, followee, requestIDOrRow(requestID, rowID))
		})
	}

	return nil
}

// nullableText reads a text into the shape the column of the request holds it,
// and nothing when the text holds nothing.
func nullableText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// requestIDOrRow returns the identifier of the activity of the follow, or the
// one of the row of the request when the caller gave none.
//
// Source: packages/backend/src/core/UserFollowingService.ts:548
func requestIDOrRow(requestID, rowID string) string {
	if requestID != "" {
		return requestID
	}
	return rowID
}

// LocalFollowRequestActivityID returns the identifier of the follow of a
// request of a local account. A request of the instance itself carries no
// identifier, so the address derives it from the row of the request.
func LocalFollowRequestActivityID(cfg *config.Config, requestID *string, rowID string) string {
	if requestID != nil && *requestID != "" {
		return *requestID
	}
	url := ""
	if cfg != nil {
		url = strings.TrimSuffix(cfg.URL, "/")
	}
	return url + "/follows/" + rowID
}

// CancelFollowRequest takes back the request of the follower.
//
// The rules are the ones of the upstream
// UserFollowingService.cancelFollowRequest. The instance of the followee hears
// that the request was taken back before the row of it goes away, because the
// activity of the taking back names the follow the request asked for, and not
// the row of it.
//
// Source: packages/backend/src/core/UserFollowingService.ts:554-589
func (s *Service) CancelFollowRequest(ctx context.Context, followee, follower *sqlc.User) error {
	request, err := s.FindRequest(ctx, followee.ID, follower.ID)
	if err != nil {
		return err
	}

	requestID := ""
	if request != nil {
		requestID = LocalFollowRequestActivityID(s.cfg, request.RequestID, request.ID)
	}

	// The instance of the followee hears that the request was taken back.
	if follower.IsLocal() && !followee.IsLocal() {
		s.deliver("follow request taken back", func(d Deliverer) error {
			return d.DeliverUndoFollow(ctx, follower, followee, requestID)
		})
	}

	if request == nil {
		return ErrFollowRequestNotFound
	}

	if err := s.queries.FollowRequestPairDelete(ctx, sqlc.FollowRequestPairDeleteParams{
		FolloweeID: followee.ID,
		FollowerID: follower.ID,
	}); err != nil {
		return fmt.Errorf("following: delete the follow request: %w", err)
	}

	return s.publishMeUpdated(ctx, followee)
}

// AcceptFollowRequest turns the request of the follower into a follow.
//
// The rules are the ones of the upstream
// UserFollowingService.acceptFollowRequest. The instance of the follower hears
// of the acceptance under the identifier the request of it carried, so that it
// knows which request was accepted.
//
// Source: packages/backend/src/core/UserFollowingService.ts:592-616
func (s *Service) AcceptFollowRequest(ctx context.Context, followee, follower *sqlc.User) error {
	request, err := s.FindRequest(ctx, followee.ID, follower.ID)
	if err != nil {
		return err
	}
	if request == nil {
		return ErrNoFollowRequest
	}

	withReplies := request.WithReplies
	requestID := ""
	if request.RequestID != nil {
		requestID = *request.RequestID
	}

	followActivityID := requestID
	if follower.IsLocal() && followee.IsRemote() {
		followActivityID = LocalFollowRequestActivityID(s.cfg, request.RequestID, request.ID)
	}

	err = s.insertFollowing(ctx, followee, follower, FollowOptions{WithReplies: &withReplies, RequestID: followActivityID}, false)
	if err != nil {
		return err
	}

	// The instance of the follower hears that the request was accepted.
	//
	// The upstream backend delivers the acceptance after the relation is
	// written, so that a request that could not be turned into a follow is
	// not told to the other instance as one that was accepted.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:609-611
	if follower.IsRemote() && followee.IsLocal() {
		s.deliver("follow accepted", func(d Deliverer) error {
			return d.DeliverAccept(ctx, follower, followee, requestID)
		})
	}

	return s.publishMeUpdated(ctx, followee)
}

// AcceptAllFollowRequests accepts every pending follow request of the
// followee.
//
// The rules are the ones of the upstream
// UserFollowingService.acceptAllFollowRequests.
//
// A request of an account that is still too new to be followed is skipped,
// unless the followee already follows that account.
func (s *Service) AcceptAllFollowRequests(ctx context.Context, followee *sqlc.User) error {
	followerIDs, err := s.queries.FollowRequestFollowerIDs(ctx, followee.ID)
	if err != nil {
		return fmt.Errorf("following: read the follow requests: %w", err)
	}
	if len(followerIDs) == 0 {
		return nil
	}

	profile, err := user.NewService(s.pool, s.queries, s.cfg).Profile(ctx, followee.ID)
	if err != nil {
		return err
	}
	if profile == nil {
		return nil
	}

	// The followee may follow some of the accounts that asked to be
	// followed already.
	followed := map[string]bool{}
	if profile.AutoAcceptFollowed {
		followedIDs, err := s.queries.FollowRequestFollowedOf(ctx, sqlc.FollowRequestFollowedOfParams{
			FollowerID:  followee.ID,
			FolloweeIDs: followerIDs,
		})
		if err != nil {
			return fmt.Errorf("following: read the followings: %w", err)
		}
		for _, id := range followedIDs {
			followed[id] = true
		}
	}

	// The default of the instance is read once for the whole run, because the
	// requests of one followee all fall back to the same setting.
	instanceSeconds := 0
	if profile.FollowApprovalLocalSeconds == nil {
		instanceSeconds = s.instanceFollowApprovalLocalSeconds(ctx)
	}

	for _, followerID := range followerIDs {
		follower, err := user.NewService(s.pool, s.queries, s.cfg).FindByID(ctx, followerID)
		if err != nil {
			return err
		}
		if follower == nil {
			continue
		}

		if s.requiresApprovalByAge(profile, follower, instanceSeconds) && !followed[follower.ID] {
			continue
		}

		if err := s.AcceptFollowRequest(ctx, followee, follower); err != nil {
			// A request that was taken back while the requests were
			// accepted is skipped.
			if errors.Is(err, ErrNoFollowRequest) {
				continue
			}
			return err
		}
	}

	return nil
}

// RejectFollowRequest turns down the request of the follower.
//
// The rules are the ones of the upstream
// UserFollowingService.rejectFollowRequest. The instance of a follower of
// another instance hears of the turning down before the row of the request
// goes away, because the activity of the refusal names the identifier the
// request carried.
//
// Source: packages/backend/src/core/UserFollowingService.ts:675-686
func (s *Service) RejectFollowRequest(ctx context.Context, followee, follower *sqlc.User) error {
	// The identifier of the request is read while the row of it is still
	// there, so that the refusal names the request it refuses.
	requestID := ""
	if request, err := s.FindRequest(ctx, followee.ID, follower.ID); err != nil {
		return err
	} else if request != nil && request.RequestID != nil {
		requestID = *request.RequestID
	}

	// A request made without an identifier is refused under the identifier
	// of the relation when the relation was written first.
	if requestID == "" {
		relation, err := s.Find(ctx, follower.ID, followee.ID)
		if err != nil {
			return err
		}
		if relation != nil && relation.RequestID != nil {
			requestID = *relation.RequestID
		}
	}

	// The instance of the follower hears that the request was turned down.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:756-764
	if follower.IsRemote() && followee.IsLocal() {
		s.deliver("follow refused", func(d Deliverer) error {
			return d.DeliverReject(ctx, follower, followee, requestID)
		})
	}

	if err := s.queries.FollowRequestPairDelete(ctx, sqlc.FollowRequestPairDeleteParams{
		FolloweeID: followee.ID,
		FollowerID: follower.ID,
	}); err != nil {
		return fmt.Errorf("following: delete the follow request: %w", err)
	}

	// The follower hears that it is not followed any more.
	packed, err := s.packUser(ctx, followee, follower, user.SchemaDetailed)
	if err != nil {
		return err
	}
	s.publishMain(follower.ID, "unfollow", packed)

	// The webhooks of the follower hear of the unfollow.
	if err := webhook.NewService(s.pool, s.queries, s.cfg, webhook.WithQueue(s.queue)).Notify(ctx, follower.ID, "unfollow", map[string]any{
		"user": packed,
	}); err != nil {
		return err
	}

	return nil
}

// insertFollowing writes the follow relation of the follower.
//
// The rules are the ones of the upstream UserFollowingService.insertFollowingDoc,
// including the columns that repeat the host and the inboxes of the two
// accounts: the delivery of a note to the followers reads the inboxes out of
// the relation rather than out of the accounts, so a relation that leaves them
// empty is a relation that the delivery of the instance never finds.
//
// Source: packages/backend/src/core/UserFollowingService.ts:237-264
func (s *Service) insertFollowing(ctx context.Context, followee, follower *sqlc.User, opts FollowOptions, deliverFollow bool) error {
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The relation, the taking back of the request and the two counters
		// are written through the transaction, so that a relation whose
		// request was left behind never stays on the table.
		q := s.queries.WithTx(tx)

		if err := q.FollowingCreate(ctx, sqlc.FollowingCreateParams{
			ID:                  mid.AID(time.Now()),
			FollowerID:          follower.ID,
			FolloweeID:          followee.ID,
			WithReplies:         withRepliesValue(opts.WithReplies),
			FollowerHost:        follower.Host,
			FollowerInbox:       remoteInboxOf(follower),
			FollowerSharedInbox: remoteSharedInboxOf(follower),
			FolloweeHost:        followee.Host,
			FolloweeInbox:       remoteInboxOf(followee),
			FolloweeSharedInbox: remoteSharedInboxOf(followee),
			RequestID:           nullableText(opts.RequestID),
		}); err != nil {
			return fmt.Errorf("following: insert the relation: %w", err)
		}

		// The request the relation answers is taken back.
		if err := q.FollowRequestPairDelete(ctx, sqlc.FollowRequestPairDeleteParams{
			FolloweeID: followee.ID,
			FollowerID: follower.ID,
		}); err != nil {
			return fmt.Errorf("following: delete the follow request: %w", err)
		}

		return s.adjustCounts(ctx, q, follower, followee, 1)
	})
	if err != nil {
		return err
	}

	// The charts of the instance count the follow.
	//
	// The upstream backend counts a follow that the followee accepted in no
	// chart at all, because it counts the follow in the follow of the
	// follower only. The port counts it in both of them, because the
	// relation is there in both cases.
	if err := chart.FollowingUpdated(ctx, s.pool, follower, followee, true); err != nil {
		logAfterWrite("count the follow in the charts of the instance", err)
	}
	if followee.IsLocal() && follower.Host != nil {
		if err := chart.InstanceFollowing(ctx, s.pool, *follower.Host, true); err != nil {
			logAfterWrite("count the follow in the chart of the instance of the follower", err)
		}
	}
	if follower.IsLocal() && followee.Host != nil {
		if err := chart.InstanceFollowers(ctx, s.pool, *followee.Host, true); err != nil {
			logAfterWrite("count the follow in the chart of the instance of the followee", err)
		}
	}

	// A direct follow of a remote account must reach it. When an existing
	// request is accepted, its Follow was already delivered.
	if deliverFollow && follower.IsLocal() && !followee.IsLocal() {
		s.deliver("follow", func(d Deliverer) error {
			return d.DeliverFollow(ctx, follower, followee, opts.RequestID)
		})
	}

	s.publishInternal("follow", follower.ID, followee.ID)

	// The follower hears that it follows the followee now.
	if !opts.Silent {
		packed, err := s.packUser(ctx, followee, follower, user.SchemaDetailed)
		if err != nil {
			return err
		}
		s.publishMain(follower.ID, "follow", packed)

		// The webhooks of the follower hear of the follow.
		if err := webhook.NewService(s.pool, s.queries, s.cfg, webhook.WithQueue(s.queue)).Notify(ctx, follower.ID, "follow", map[string]any{
			"user": packed,
		}); err != nil {
			return err
		}
	}

	// The followee hears that it is followed now.
	packedFollower, err := s.packUser(ctx, follower, followee, user.SchemaLite)
	if err != nil {
		return err
	}
	s.publishMain(followee.ID, "followed", packedFollower)

	// The webhooks of the followee hear of the follow.
	if err := webhook.NewService(s.pool, s.queries, s.cfg, webhook.WithQueue(s.queue)).Notify(ctx, followee.ID, "followed", map[string]any{
		"user": packedFollower,
	}); err != nil {
		return err
	}

	// The followee is told of the follow.
	if err := notification.NewService(s.pool, s.queries, s.cfg).Create(ctx, followee.ID, sqlc.Notification{
		Type:       "follow",
		NotifierID: follower.ID,
	}); err != nil {
		return err
	}

	return nil
}

// adjustCounts changes the counters of the follower and of the followee.
//
// The upstream backend counts the relations that do not belong to an account
// that moved to another instance. The port has no such account, so it counts
// every relation.
func (s *Service) adjustCounts(ctx context.Context, q *sqlc.Queries, follower, followee *sqlc.User, delta int) error {
	if err := q.UserFollowingCountAdjust(ctx, sqlc.UserFollowingCountAdjustParams{
		ID:    follower.ID,
		Delta: int32(delta),
	}); err != nil {
		return fmt.Errorf("following: change the counter of the follower: %w", err)
	}
	if err := q.UserFollowersCountAdjust(ctx, sqlc.UserFollowersCountAdjustParams{
		ID:    followee.ID,
		Delta: int32(delta),
	}); err != nil {
		return fmt.Errorf("following: change the counter of the followee: %w", err)
	}
	if follower.IsLocal() && followee.Host != nil {
		if err := q.InstanceAdjustFollowers(ctx, sqlc.InstanceAdjustFollowersParams{Host: *followee.Host, Delta: int32(delta)}); err != nil {
			return fmt.Errorf("following: change the instance follower count: %w", err)
		}
	}
	if followee.IsLocal() && follower.Host != nil {
		if err := q.InstanceAdjustFollowing(ctx, sqlc.InstanceAdjustFollowingParams{Host: *follower.Host, Delta: int32(delta)}); err != nil {
			return fmt.Errorf("following: change the instance following count: %w", err)
		}
	}
	return nil
}

// UpdateOptions holds the settings of a follow relation.
//
// The upstream backend tells a setting that was not given from one that was
// given as null, so the port keeps the two apart as well.
type UpdateOptions struct {
	// Notify tells how the follower wants to be notified about the
	// followee. A nil value together with NotifyGiven means that the
	// follower wants no notification at all.
	Notify *string
	// NotifyGiven tells whether the setting of the notification was given.
	NotifyGiven bool
	// WithReplies tells whether the follower wants the replies of the
	// followee as well.
	WithReplies *bool
	// WithRepliesGiven tells whether the setting of the replies was given.
	WithRepliesGiven bool
}

// Update changes the settings of one follow relation of the caller.
//
// The rules are the ones of the upstream following/update endpoint. A setting
// that was not given is left as it is.
func (s *Service) Update(ctx context.Context, followerID, followeeID string, opts UpdateOptions) error {
	count, err := s.queries.FollowingUpdate(ctx, sqlc.FollowingUpdateParams{
		NotifyGiven:      opts.NotifyGiven,
		Notify:           opts.Notify,
		WithRepliesGiven: opts.WithRepliesGiven,
		WithReplies:      opts.WithReplies,
		FollowerID:       followerID,
		FolloweeID:       followeeID,
	})
	if err != nil {
		return fmt.Errorf("following: update the relation: %w", err)
	}
	if count == 0 {
		return ErrNotFollowing
	}
	return nil
}

// UpdateAll changes the settings of every follow relation of the caller.
//
// The rules are the ones of the upstream following/update-all endpoint. A
// setting that was not given is left as it is.
func (s *Service) UpdateAll(ctx context.Context, followerID string, opts UpdateOptions) error {
	if err := s.queries.FollowingUpdateAll(ctx, sqlc.FollowingUpdateAllParams{
		NotifyGiven:      opts.NotifyGiven,
		Notify:           opts.Notify,
		WithRepliesGiven: opts.WithRepliesGiven,
		WithReplies:      opts.WithReplies,
		FollowerID:       followerID,
	}); err != nil {
		return fmt.Errorf("following: update the relations: %w", err)
	}
	return nil
}

// Exists reports whether the follower follows the followee.
func (s *Service) Exists(ctx context.Context, followerID, followeeID string) (bool, error) {
	exists, err := s.queries.FollowingPairExists(ctx, sqlc.FollowingPairExistsParams{
		FollowerID: followerID,
		FolloweeID: followeeID,
	})
	if err != nil {
		return false, fmt.Errorf("following: read the relation: %w", err)
	}
	return exists, nil
}

// Find returns the follow relation of the follower, or nil when there is none.
func (s *Service) Find(ctx context.Context, followerID, followeeID string) (*sqlc.Following, error) {
	following, err := s.queries.FollowingPair(ctx, sqlc.FollowingPairParams{
		FollowerID: followerID,
		FolloweeID: followeeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("following: read the relation: %w", err)
	}
	return &following, nil
}

// FindRequest returns the follow request of the follower, or nil when there is
// none.
func (s *Service) FindRequest(ctx context.Context, followeeID, followerID string) (*sqlc.FollowRequest, error) {
	request, err := s.queries.FollowRequestPair(ctx, sqlc.FollowRequestPairParams{
		FolloweeID: followeeID,
		FollowerID: followerID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("following: read the follow request: %w", err)
	}
	return &request, nil
}

// blocking reports whether the first user blocks the second one, and whether
// the second one blocks the first one.
//
// The rules are the ones of the upstream UserBlockingService.checkBlocked.
func (s *Service) blocking(ctx context.Context, blockerID, blockeeID string) (bool, bool, error) {
	blocks, err := s.queries.FollowingBlocks(ctx, sqlc.FollowingBlocksParams{
		BlockerID: blockerID,
		BlockeeID: blockeeID,
	})
	if err != nil {
		return false, false, fmt.Errorf("following: read the blocks: %w", err)
	}
	return blocks.Blocking, blocks.Blocked, nil
}

// ListOptions describes a request for a list of follow relations.
type ListOptions struct {
	// FollowerID narrows the list to the relations of the follower.
	FollowerID *string
	// FolloweeID narrows the list to the relations of the followee.
	FolloweeID *string
	// Notification keeps only the relations the follower wants to be
	// notified about.
	Notification bool
	// SinceID is the identifier of the newest relation of the list.
	SinceID *string
	// UntilID is the identifier of the oldest relation of the list.
	UntilID *string
	// SinceDate is the moment of the newest relation of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest relation of the list.
	UntilDate *time.Time
	// Limit is the number of relations the list holds.
	Limit int
}

// List returns the follow relations that match the options.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]*sqlc.Following, error) {
	// The moments of the pagination are the identifiers of the rows of the
	// moment, the way the upstream backend reads them.
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.FollowingListParams{
		FollowerID:   opts.FollowerID,
		FolloweeID:   opts.FolloweeID,
		Notification: opts.Notification,
		SinceID:      bounds.SinceID,
		UntilID:      bounds.UntilID,
		Limit:        int32(opts.Limit),
	}

	rowsOf := func(ascending bool) ([]sqlc.Following, error) {
		if ascending {
			return s.queries.FollowingListAsc(ctx, sqlc.FollowingListAscParams(params))
		}
		return s.queries.FollowingList(ctx, params)
	}
	rows, err := rowsOf(bounds.Ascending)
	if err != nil {
		return nil, fmt.Errorf("following: read the relations: %w", err)
	}
	out := make([]*sqlc.Following, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// ListRequestOptions describes a request for a list of follow requests.
type ListRequestOptions struct {
	// FollowerID narrows the list to the requests the caller sent.
	FollowerID *string
	// FolloweeID narrows the list to the requests the caller received.
	FolloweeID *string
	// SinceID is the identifier of the newest request of the list.
	SinceID *string
	// UntilID is the identifier of the oldest request of the list.
	UntilID *string
	// SinceDate is the moment of the newest request of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest request of the list.
	UntilDate *time.Time
	// Limit is the number of requests the list holds.
	Limit int
}

// ListRequests returns the follow requests that match the options.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) ListRequests(ctx context.Context, opts ListRequestOptions) ([]*sqlc.FollowRequest, error) {
	// The moments of the pagination are the identifiers of the rows of the
	// moment, the way the upstream backend reads them.
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.FollowRequestListParams{
		FollowerID: opts.FollowerID,
		FolloweeID: opts.FolloweeID,
		SinceID:    bounds.SinceID,
		UntilID:    bounds.UntilID,
		Limit:      int32(opts.Limit),
	}

	rowsOf := func(ascending bool) ([]sqlc.FollowRequest, error) {
		if ascending {
			return s.queries.FollowRequestListAsc(ctx, sqlc.FollowRequestListAscParams(params))
		}
		return s.queries.FollowRequestList(ctx, params)
	}
	rows, err := rowsOf(bounds.Ascending)
	if err != nil {
		return nil, fmt.Errorf("following: read the follow requests: %w", err)
	}
	out := make([]*sqlc.FollowRequest, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// logAfterWrite writes the failure of a step that runs after the write of the
// relation into the log.
//
// The relation is written when the step runs, and a caller that was told the
// step failed would make the call again: the rule is the one of the note, whose
// steps after the commit may not fail the call.
func logAfterWrite(step string, err error) {
	slog.Default().Warn("a step after the follow failed", "step", step, "error", err)
}

// PackOptions selects how much of a follow relation is packed.
type PackOptions struct {
	// PopulateFollowee packs the user that is followed.
	PopulateFollowee bool
	// PopulateFollower packs the user that follows.
	PopulateFollower bool
}

// Pack renders one follow relation.
//
// The rules are the ones of the upstream FollowingEntityService.pack.
func (s *Service) Pack(ctx context.Context, following *sqlc.Following, me *sqlc.User, opts PackOptions) (map[string]any, error) {
	createdAt, err := mid.ParseAID(following.ID)
	if err != nil {
		return nil, fmt.Errorf("following: read the creation time: %w", err)
	}

	out := map[string]any{
		"id":         following.ID,
		"createdAt":  isoString(createdAt),
		"followeeId": following.FolloweeID,
		"followerId": following.FollowerID,
	}

	if opts.PopulateFollowee {
		packed, err := s.packUserByID(ctx, following.FolloweeID, me, user.SchemaDetailed)
		if err != nil {
			return nil, err
		}
		out["followee"] = packed
	}
	if opts.PopulateFollower {
		packed, err := s.packUserByID(ctx, following.FollowerID, me, user.SchemaDetailed)
		if err != nil {
			return nil, err
		}
		out["follower"] = packed
	}

	return out, nil
}

// PackMany renders a list of follow relations in one batch.
//
// The accounts of the relations are read and packed for the whole list rather
// than once per relation, so a page of followers costs one round of queries.
func (s *Service) PackMany(ctx context.Context, relations []*sqlc.Following, me *sqlc.User, opts PackOptions) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(relations))
	if len(relations) == 0 {
		return out, nil
	}

	ids := make([]string, 0, len(relations))
	for _, relation := range relations {
		if opts.PopulateFollowee {
			ids = append(ids, relation.FolloweeID)
		}
		if opts.PopulateFollower {
			ids = append(ids, relation.FollowerID)
		}
	}
	unique := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	service := user.NewService(s.pool, s.queries, s.cfg)
	found, err := service.FindByIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	accounts, err := service.PackMany(ctx, found, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	packed := make(map[string]map[string]any, len(found))
	for i, account := range found {
		packed[account.ID] = accounts[i]
	}

	for _, relation := range relations {
		createdAt, err := mid.ParseAID(relation.ID)
		if err != nil {
			return nil, fmt.Errorf("following: read the creation time: %w", err)
		}

		entry := map[string]any{
			"id":         relation.ID,
			"createdAt":  isoString(createdAt),
			"followeeId": relation.FolloweeID,
			"followerId": relation.FollowerID,
		}
		if opts.PopulateFollowee {
			account, ok := packed[relation.FolloweeID]
			if !ok {
				return nil, fmt.Errorf("following: there is no user %s", relation.FolloweeID)
			}
			entry["followee"] = account
		}
		if opts.PopulateFollower {
			account, ok := packed[relation.FollowerID]
			if !ok {
				return nil, fmt.Errorf("following: there is no user %s", relation.FollowerID)
			}
			entry["follower"] = account
		}
		out = append(out, entry)
	}

	return out, nil
}

// PackRequests renders a list of follow requests in one batch.
//
// The accounts of both sides of the requests are read and packed for the whole
// list rather than once per request, so a page costs one round of queries.
func (s *Service) PackRequests(ctx context.Context, requests []*sqlc.FollowRequest, me *sqlc.User) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(requests))
	if len(requests) == 0 {
		return out, nil
	}

	ids := make([]string, 0, 2*len(requests))
	for _, request := range requests {
		ids = append(ids, request.FollowerID, request.FolloweeID)
	}
	unique := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	service := user.NewService(s.pool, s.queries, s.cfg)
	found, err := service.FindByIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	accounts, err := service.PackMany(ctx, found, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	packed := make(map[string]map[string]any, len(found))
	for i, account := range found {
		packed[account.ID] = accounts[i]
	}

	for _, request := range requests {
		follower, ok := packed[request.FollowerID]
		if !ok {
			return nil, fmt.Errorf("following: there is no user %s", request.FollowerID)
		}
		followee, ok := packed[request.FolloweeID]
		if !ok {
			return nil, fmt.Errorf("following: there is no user %s", request.FolloweeID)
		}
		out = append(out, map[string]any{
			"id":       request.ID,
			"follower": follower,
			"followee": followee,
		})
	}

	return out, nil
}

// packUser renders a user for the stream.
func (s *Service) packUser(ctx context.Context, target, me *sqlc.User, schema user.Schema) (map[string]any, error) {
	return user.NewService(s.pool, s.queries, s.cfg).Pack(ctx, target, user.PackOptions{
		Schema: schema,
		Me:     me,
	})
}

// packUserByID renders a user for the stream, reading it out of the database.
func (s *Service) packUserByID(ctx context.Context, id string, me *sqlc.User, schema user.Schema) (map[string]any, error) {
	service := user.NewService(s.pool, s.queries, s.cfg)
	target, err := service.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, fmt.Errorf("following: there is no user %s", id)
	}
	return service.Pack(ctx, target, user.PackOptions{
		Schema: schema,
		Me:     me,
	})
}

// publishMeUpdated tells the user that its own account changed.
func (s *Service) publishMeUpdated(ctx context.Context, account *sqlc.User) error {
	packed, err := s.packUser(ctx, account, account, user.SchemaMeDetailed)
	if err != nil {
		return err
	}
	s.publishMain(account.ID, "meUpdated", packed)
	return nil
}

// publishMain announces an event of the main channel to a user.
func (s *Service) publishMain(userID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   eventType,
			Body:   body,
		},
	})
}

// publishInternal announces a change of a follow relation to the instance.
func (s *Service) publishInternal(eventType, followerID, followeeID string) {
	stream.Default.Publish(stream.Event{
		Type: "internalEvent",
		Body: stream.InternalEvent{
			Type:       eventType,
			FollowerID: followerID,
			FolloweeID: followeeID,
		},
	})
}

// withRepliesValue reads the setting of the replies of a relation.
func withRepliesValue(withReplies *bool) bool {
	if withReplies == nil {
		return false
	}
	return *withReplies
}

// remoteInboxOf returns the inbox of an account of another instance.
//
// The upstream backend writes the inbox of the follower and the inbox of the
// followee into the relation only when the account lives on another instance,
// because the inbox of an account of this instance is the route of the inbox
// of the instance itself.
//
// Source: packages/backend/src/core/UserFollowingService.ts:259-263
func remoteInboxOf(user *sqlc.User) *string {
	if user == nil || user.Host == nil {
		return nil
	}
	return user.Inbox
}

// remoteSharedInboxOf returns the shared inbox of an account of another
// instance.
//
// Source: packages/backend/src/core/UserFollowingService.ts:260-263
func remoteSharedInboxOf(user *sqlc.User) *string {
	if user == nil || user.Host == nil {
		return nil
	}
	return user.SharedInbox
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}
