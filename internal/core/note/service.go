/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package note implements the note domain of the backend.
//
// The upstream implementation lives in the NoteCreateService and in the
// NoteEntityService (packages/backend/src/core). This port brings both over,
// minus the parts that only exist for federation.
//
// The order of the checks in Create follows the upstream one, because the
// upstream order decides which error a client sees when a note breaks more
// than one rule.
package note

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/hashtag"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/pollqueue"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/role"
	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/core/threadmuting"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/webhook"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/keyword"
	"github.com/PaloMiku/miuno/internal/mfm"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The reasons a note cannot be created.
//
// The names are the codes the upstream backend answers with.
var (
	// ErrNoSuchFile is returned when a file of the note does not exist.
	ErrNoSuchFile = errors.New("NO_SUCH_FILE")
	// ErrNoSuchRenoteTarget is returned when the renoted note does not
	// exist.
	ErrNoSuchRenoteTarget = errors.New("NO_SUCH_RENOTE_TARGET")
	// ErrCannotReRenote is returned when a pure renote is renoted.
	ErrCannotReRenote = errors.New("CANNOT_RENOTE_TO_A_PURE_RENOTE")
	// ErrRenoteVisibility is returned when the renoted note is not visible
	// to the author.
	ErrRenoteVisibility = errors.New("CANNOT_RENOTE_DUE_TO_VISIBILITY")
	// ErrCannotRenoteOutsideOfChannel is returned when the channel of the
	// renoted note forbids renotes to other channels.
	ErrCannotRenoteOutsideOfChannel = errors.New("CANNOT_RENOTE_OUTSIDE_OF_CHANNEL")
	// ErrNoSuchReplyTarget is returned when the note that is replied to does
	// not exist.
	ErrNoSuchReplyTarget = errors.New("NO_SUCH_REPLY_TARGET")
	// ErrCannotReplyToPureRenote is returned when a pure renote is replied
	// to.
	ErrCannotReplyToPureRenote = errors.New("CANNOT_REPLY_TO_A_PURE_RENOTE")
	// ErrCannotReplyToInvisibleNote is returned when the note that is
	// replied to is not visible to the author.
	ErrCannotReplyToInvisibleNote = errors.New("CANNOT_REPLY_TO_AN_INVISIBLE_NOTE")
	// ErrCannotReplyToSpecifiedVisibilityNoteWithExtendedVisibility is
	// returned when a note for the users it names is replied to with a note
	// that is visible to more people.
	ErrCannotReplyToSpecifiedVisibilityNoteWithExtendedVisibility = errors.New("CANNOT_REPLY_TO_SPECIFIED_VISIBILITY_NOTE_WITH_EXTENDED_VISIBILITY")
	// ErrYouHaveBeenBlocked is returned when the author is blocked by the
	// author of the note.
	ErrYouHaveBeenBlocked = errors.New("YOU_HAVE_BEEN_BLOCKED")
	// ErrContainsProhibitedWords is returned when the note holds a word the
	// instance forbids.
	ErrContainsProhibitedWords = errors.New("CONTAINS_PROHIBITED_WORDS")
	// ErrContainsTooManyMentions is returned when the note mentions more
	// users than the author may mention.
	ErrContainsTooManyMentions = errors.New("CONTAINS_TOO_MANY_MENTIONS")
	// ErrCannotCreateAlreadyExpiredPoll is returned when the poll of the
	// note has already ended.
	ErrCannotCreateAlreadyExpiredPoll = errors.New("CANNOT_CREATE_ALREADY_EXPIRED_POLL")
	// ErrNoSuchChannel is returned when the channel of the note does not
	// exist.
	ErrNoSuchChannel = errors.New("NO_SUCH_CHANNEL")
	// ErrThreadClosed is returned when the thread of the note takes no new
	// reply.
	ErrThreadClosed = errors.New("THREAD_CLOSED")
	// ErrNoSuchChannelTag is returned when the tag is not an active tag of
	// the channel of the note.
	ErrNoSuchChannelTag = errors.New("NO_SUCH_CHANNEL_TAG")
	// ErrChannelTagRequired is returned when the channel requires a tag and
	// the note names none.
	ErrChannelTagRequired = errors.New("CHANNEL_TAG_REQUIRED")
	// ErrPostingNotAllowed is returned when the account may not write to the
	// channel the note belongs to.
	ErrPostingNotAllowed = errors.New("POSTING_NOT_ALLOWED")
	// ErrInvalidLotteryNote is returned when the note cannot safely carry a
	// local lottery.
	ErrInvalidLotteryNote = errors.New("INVALID_LOTTERY_NOTE")
	ErrLotteryPolicy      = errors.New("NOTE_LOTTERY_POLICY_REJECTED")
)

// The rules who may write to a channel. They mirror the rules of the channel
// domain, without making the note depend on it.
const (
	channelPostingPermissionEveryone = "everyone"
	channelPostingPermissionMembers  = "members"
	channelPostingPermissionManagers = "managers"
)

// Service provides the operations of the note domain.
type Service struct {
	queries       *sqlc.Queries
	pool          *db.Pool
	cfg           *config.Config
	users         *user.Service
	drive         *drive.Service
	storage       *drive.StorageRegistry
	hashtags      *hashtag.Service
	roles         *role.Service
	threadMutings *threadmuting.Service
	featured      *featured.Service
	notifications *notification.Service
	webhooks      *webhook.Service

	// deliverer records outgoing activities in the note transaction when the
	// instance has federation workers.
	deliverer Deliverer

	// queue holds the jobs of the notes, which are the ends of their polls.
	// A service without one writes its notes and runs no job for them.
	queue queue.Backend
}

// Reader exposes the note operations other domains need without granting the
// ability to create notes through a partially wired service.
type Reader interface {
	Blocked(ctx context.Context, blockerID, blockeeID string) (bool, error)
	FindByID(ctx context.Context, id string) (*sqlc.Note, error)
	FindByIDs(ctx context.Context, ids []string) ([]*sqlc.Note, error)
	Pack(ctx context.Context, n *sqlc.Note, me *sqlc.User, opts PackOptions) (map[string]any, error)
	PackPinnedNotes(ctx context.Context, noteIDs []string, me *sqlc.User) ([]any, error)
}

// ServiceOption configures a Service at construction.
//
// Shared dependencies are supplied by the composition root so every service
// writes to the timeline store of the instance.
type ServiceOption func(*Service)

// WithStorageRegistry makes the note service use the instance storage plugins.
func WithStorageRegistry(registry *drive.StorageRegistry) ServiceOption {
	return func(s *Service) {
		if registry != nil {
			s.storage = registry
			s.drive = drive.NewServiceWithStorageRegistry(s.pool, s.queries, s.cfg, s.users, registry)
		}
	}
}

// WithDeliverer makes the notes deliver their activities through the given
// deliverer.
//
// A nil deliverer is ignored, and the notes deliver nothing.
func WithDeliverer(d Deliverer) ServiceOption {
	return func(s *Service) {
		if d != nil {
			s.deliverer = d
		}
	}
}

// WithQueue makes the notes put their jobs into the given queue.
//
// A nil queue is ignored, and the notes run no job of their own.
func WithQueue(backend queue.Backend) ServiceOption {
	return func(s *Service) {
		if backend != nil {
			s.queue = backend
		}
	}
}

// WithRoles makes the notes join the timelines of the given service of the
// roles.
//
// A nil service is ignored, and the service builds its own.
func WithRoles(service *role.Service) ServiceOption {
	return func(s *Service) {
		if service != nil {
			s.roles = service
		}
	}
}

// WithFeatured makes renotes rank through the given service.
func WithFeatured(service *featured.Service) ServiceOption {
	return func(s *Service) {
		if service != nil {
			s.featured = service
		}
	}
}

// WithNotifications makes notes notify through the given service.
func WithNotifications(service *notification.Service) ServiceOption {
	return func(s *Service) {
		if service != nil {
			s.notifications = service
		}
	}
}

// WithWebhooks makes notes notify webhooks through the given service.
func WithWebhooks(service *webhook.Service) ServiceOption {
	return func(s *Service) {
		if service != nil {
			s.webhooks = service
		}
	}
}

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{
		pool:          pool,
		queries:       queries,
		cfg:           cfg,
		users:         user.NewService(pool, queries, cfg),
		drive:         drive.NewService(pool, queries, cfg, user.NewService(pool, queries, cfg)),
		hashtags:      hashtag.NewService(pool, queries, cfg),
		roles:         role.NewService(pool, queries, cfg),
		threadMutings: threadmuting.NewService(queries, cfg),
		storage:       drive.NewStorageRegistry(drive.DefaultStorageBackends()...),
	}
	s.drive = drive.NewServiceWithStorageRegistry(pool, queries, cfg, s.users, s.storage)
	for _, opt := range opts {
		opt(s)
	}
	if s.featured == nil {
		s.featured = featured.NewService(pool, queries, cfg)
	}
	if s.notifications == nil {
		s.notifications = notification.NewService(pool, queries, cfg)
	}
	if s.webhooks == nil {
		s.webhooks = webhook.NewService(pool, queries, cfg, webhook.WithQueue(s.queue))
	}
	return s
}

// Users returns the user domain, so that the endpoints do not have to build
// a second one.
func (s *Service) Users() *user.Service { return s.users }

// PollOptions describes the poll of a note.
type PollOptions struct {
	// Choices are the texts the voters may choose.
	Choices []string
	// Multiple allows the voters to choose more than one choice.
	Multiple bool
	// ExpiresAt is the moment the poll ends.
	ExpiresAt *time.Time
}

// LotteryOptions describes a lottery attached atomically to a newly created
// note.
type LotteryOptions struct {
	// EndsAt is the last moment at which a user may join or withdraw.
	EndsAt time.Time
	// WinnerCount is the number of users drawn after the participant snapshot
	// is frozen.
	WinnerCount int32
	// ActiveLimit is resolved from the owner's role policies before the note
	// transaction begins. The transaction enforces it under the owner row lock.
	ActiveLimit int64
}

// CreateOptions describes a note that is created.
type CreateOptions struct {
	// CreatedAt is the moment of the note.
	CreatedAt time.Time
	// Text is the body of the note.
	Text *string
	// CW is the content warning of the note.
	CW *string
	// Visibility tells who may see the note.
	Visibility string
	// VisibleUserIDs names the users that may see a note that is only for
	// the users it names.
	VisibleUserIDs []string
	// LocalOnly keeps the note on this instance.
	LocalOnly bool
	// ReactionAcceptance limits the reactions the note accepts.
	ReactionAcceptance *string
	// ReplyID is the note the new note replies to.
	ReplyID *string
	// RenoteID is the note the new note renotes.
	RenoteID *string
	// ChannelID is the channel the note belongs to.
	ChannelID *string
	// FileIDs are the files of the note.
	FileIDs []string
	// Poll is the poll of the note.
	Poll *PollOptions
	// Lottery is a local lottery created in the same transaction as the note.
	Lottery *LotteryOptions
	// NoExtractMentions keeps the mentions out of the note.
	NoExtractMentions bool
	// NoExtractHashtags keeps the hashtags out of the note.
	NoExtractHashtags bool
	// NoExtractEmojis keeps the emojis out of the note.
	NoExtractEmojis bool
	// URI is the ActivityPub identifier of the note.
	//
	// The upstream backend writes it only for a note that came from another
	// instance, and it holds nothing for a note of this instance.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	URI *string
	// URL is the address the note is read at.
	//
	// The upstream backend writes it only for a note that came from another
	// instance, and it holds nothing for a note of this instance.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	URL *string
}

// Create creates a note.
//
// The rules are the ones of the upstream NoteCreateService: the visibility of
// the note follows the visibility of the note it replies to or renotes, the
// files must belong to the author, and the note may not hold a word the
// instance forbids.
func (s *Service) Create(ctx context.Context, author *sqlc.User, opts CreateOptions) (*sqlc.Note, error) {
	now := time.Now().UTC()
	if opts.CreatedAt.IsZero() || opts.CreatedAt.After(now) {
		opts.CreatedAt = now
	} else {
		opts.CreatedAt = opts.CreatedAt.UTC()
	}
	if opts.Lottery != nil {
		opts.Lottery.EndsAt = opts.Lottery.EndsAt.UTC()
	}
	visibility := opts.Visibility
	if visibility == "" {
		visibility = "public"
	}
	localOnly := opts.LocalOnly
	if opts.Lottery != nil {
		if author.Host != nil && *author.Host != "" ||
			opts.ReplyID != nil || opts.RenoteID != nil || opts.ChannelID != nil ||
			opts.Poll != nil || visibility != "public" || opts.Lottery.WinnerCount < 1 ||
			opts.Lottery.WinnerCount > 1000 || !opts.Lottery.EndsAt.After(opts.CreatedAt) ||
			opts.Lottery.EndsAt.After(opts.CreatedAt.Add(365*24*time.Hour)) {
			return nil, ErrInvalidLotteryNote
		}
		localOnly = true
	}

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	if opts.Lottery != nil {
		lotteryPolicies, err := s.users.Policies(ctx, author.ID)
		if err != nil {
			return nil, err
		}
		if allowed, ok := lotteryPolicies["canCreateNoteLottery"].(bool); !ok || !allowed {
			return nil, notelottery.ErrLotteryPolicyRejected
		}
		if maxWinners := lotteryPolicyLimit(lotteryPolicies, "noteLotteryMaxWinners", 100); int64(opts.Lottery.WinnerCount) > maxWinners {
			return nil, ErrInvalidLotteryNote
		}
		if maxDuration := lotteryPolicyLimit(lotteryPolicies, "noteLotteryMaxDuration", 30*24*60*60); int64(opts.Lottery.EndsAt.Sub(opts.CreatedAt).Seconds()) > maxDuration {
			return nil, ErrInvalidLotteryNote
		}
		opts.Lottery.ActiveLimit = lotteryPolicyLimit(lotteryPolicies, "noteLotteryLimit", 5)
		if minAge := lotteryPolicyLimit(lotteryPolicies, "noteLotteryMinAccountAge", 7*24*60*60); minAge > 0 {
			accountCreatedAt, err := mid.ParseAID(author.ID)
			if err != nil {
				return nil, fmt.Errorf("note: read the account creation time for lottery policy: %w", err)
			}
			if opts.CreatedAt.Sub(accountCreatedAt) < time.Duration(minAge)*time.Second {
				return nil, notelottery.ErrLotteryPolicyRejected
			}
		}
	}

	// The users a note for the users it names is visible to.
	visibleUsers, err := s.usersByIDs(ctx, opts.VisibleUserIDs)
	if err != nil {
		return nil, err
	}

	// The files of the note must belong to the author.
	files, err := s.filesOf(ctx, author.ID, opts.FileIDs)
	if err != nil {
		return nil, err
	}
	if len(files) != len(opts.FileIDs) {
		return nil, ErrNoSuchFile
	}

	var renote *sqlc.Note
	if opts.RenoteID != nil {
		renote, err = s.FindByID(ctx, *opts.RenoteID)
		if err != nil {
			return nil, err
		}
		if renote == nil {
			return nil, ErrNoSuchRenoteTarget
		}
		if isPureRenote(renote) {
			return nil, ErrCannotReRenote
		}

		if renote.UserID != author.ID {
			blocked, err := s.Blocked(ctx, renote.UserID, author.ID)
			if err != nil {
				return nil, err
			}
			if blocked {
				return nil, ErrYouHaveBeenBlocked
			}
		}

		if renote.Visibility == "followers" && renote.UserID != author.ID {
			return nil, ErrRenoteVisibility
		}
		if renote.Visibility == "specified" {
			return nil, ErrRenoteVisibility
		}

		// The channel of the renoted note may forbid renotes that leave the
		// channel.
		if renote.ChannelID != nil && (opts.ChannelID == nil || *opts.ChannelID != *renote.ChannelID) {
			renoteChannel, err := s.channelByID(ctx, *renote.ChannelID)
			if err != nil {
				return nil, err
			}
			if renoteChannel == nil {
				return nil, ErrNoSuchChannel
			}
			if !renoteChannel.AllowRenoteToExternal {
				return nil, ErrCannotRenoteOutsideOfChannel
			}
		}
	}

	var reply *sqlc.Note
	if opts.ReplyID != nil {
		reply, err = s.FindByID(ctx, *opts.ReplyID)
		if err != nil {
			return nil, err
		}
		if reply == nil {
			return nil, ErrNoSuchReplyTarget
		}
		if isPureRenote(reply) {
			return nil, ErrCannotReplyToPureRenote
		}

		visible, err := s.VisibleForMe(ctx, reply, author.ID)
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, ErrCannotReplyToInvisibleNote
		}
		if reply.Visibility == "specified" && visibility != "specified" {
			return nil, ErrCannotReplyToSpecifiedVisibilityNoteWithExtendedVisibility
		}

		if reply.UserID != author.ID {
			blocked, err := s.Blocked(ctx, reply.UserID, author.ID)
			if err != nil {
				return nil, err
			}
			if blocked {
				return nil, ErrYouHaveBeenBlocked
			}
		}

		// A reply joins the thread of the note it answers. The root of the
		// thread says whether the thread takes a reply, so the check reads the
		// root rather than the note that was answered.
		root := reply
		if reply.ThreadID != nil {
			root, err = s.FindByID(ctx, *reply.ThreadID)
			if err != nil {
				return nil, err
			}
		}
		if root != nil && root.IsClosed {
			return nil, ErrThreadClosed
		}
	}

	if opts.Poll != nil && opts.Poll.ExpiresAt != nil && opts.Poll.ExpiresAt.Before(time.Now()) {
		return nil, ErrCannotCreateAlreadyExpiredPoll
	}

	var channel *channel
	if opts.ChannelID != nil {
		channel, err = s.channel(ctx, *opts.ChannelID)
		if err != nil {
			return nil, err
		}
		if channel == nil {
			return nil, ErrNoSuchChannel
		}
	}

	// A reply follows the channel of the note it replies to.
	//
	// The upstream backend moves the note into the channel of the note it
	// replies to, and out of it when that note has no channel.
	if reply != nil {
		if channel != nil && (reply.ChannelID == nil || *reply.ChannelID != channel.ID) {
			if reply.ChannelID != nil {
				channel, err = s.channelByID(ctx, *reply.ChannelID)
				if err != nil {
					return nil, err
				}
			} else {
				channel = nil
			}
		}
		if channel == nil && reply.ChannelID != nil {
			channel, err = s.channelByID(ctx, *reply.ChannelID)
			if err != nil {
				return nil, err
			}
		}
	}

	// A note of a channel is public and local.
	if channel != nil {
		// An archived channel keeps its history and takes no new note. A
		// reply inherits the channel of the note it answers, so the check is
		// made on the channel that was resolved rather than on the parameter.
		if channel.IsArchived {
			return nil, ErrPostingNotAllowed
		}

		switch channel.PostingPermission {
		case channelPostingPermissionEveryone:
		case channelPostingPermissionMembers:
			following, err := s.queries.ChannelFollowingExists(ctx, sqlc.ChannelFollowingExistsParams{
				UserID:    author.ID,
				ChannelID: channel.ID,
			})
			if err != nil {
				return nil, fmt.Errorf("note: read the membership of the channel: %w", err)
			}
			if !following {
				return nil, ErrPostingNotAllowed
			}
		default:
			allowed := channel.UserID != nil && *channel.UserID == author.ID
			if !allowed {
				channelModerator, err := s.queries.ChannelModeratorExists(ctx, sqlc.ChannelModeratorExistsParams{
					UserID:    author.ID,
					ChannelID: channel.ID,
				})
				if err != nil {
					return nil, fmt.Errorf("note: read the moderators of the channel: %w", err)
				}
				allowed = channelModerator
			}
			if !allowed {
				globalModerator, err := s.users.IsModerator(ctx, author.ID)
				if err != nil {
					return nil, fmt.Errorf("note: read the privilege of the author: %w", err)
				}
				allowed = globalModerator
			}
			if !allowed {
				return nil, ErrPostingNotAllowed
			}
		}

		visibility = "public"
		visibleUsers = nil
		localOnly = true

	}

	// The policies of the author are read at most once per note.
	//
	// The upstream NoteCreateService asks the RoleService for them twice, once
	// for the canPublicNote of a public note (line 476) and once for the
	// mentionLimit of the text (line 630), and the RoleService keeps them for
	// a while. Here every read is a query, so the answer is kept across the
	// two reads, and a note that needs neither still reads none.
	var policies map[string]any
	policiesOf := func() (map[string]any, error) {
		if policies != nil {
			return policies, nil
		}
		read, err := s.users.Policies(ctx, author.ID)
		if err != nil {
			return nil, err
		}
		policies = read
		return read, nil
	}

	// A public note that holds a sensitive word is only visible to the
	// followers.
	//
	// The upstream backend looks at the content warning alone when there is
	// one, so a note with a content warning is never turned into a home note
	// by a word of its body.
	if visibility == "public" && channel == nil {
		if keyword.Included(sensitiveCheckText(opts.CW, opts.Text), instance.SensitiveWords) {
			visibility = "home"
		} else {
			read, err := policiesOf()
			if err != nil {
				return nil, err
			}
			if canPublicNote, ok := read["canPublicNote"].(bool); ok && !canPublicNote {
				visibility = "home"
			}
		}
	}

	if keyword.Included(concatNoteContents(opts.CW, opts.Text, opts.Poll), instance.ProhibitedWords) {
		return nil, ErrContainsProhibitedWords
	}

	// The visibility of the note follows the note it renotes.
	if renote != nil {
		switch renote.Visibility {
		case "public":
		case "home":
			if visibility == "public" {
				visibility = "home"
			}
		case "followers":
			if renote.UserID != author.ID {
				return nil, ErrRenoteVisibility
			}
			if visibility == "public" || visibility == "home" {
				visibility = "followers"
			}
		case "specified":
			return nil, ErrRenoteVisibility
		}

		if renote.LocalOnly && channel == nil {
			localOnly = true
		}
	}

	// The visibility of the note follows the note it replies to.
	if reply != nil {
		switch reply.Visibility {
		case "public":
		case "home":
			if visibility == "public" {
				visibility = "home"
			}
		case "followers":
			if visibility == "public" || visibility == "home" {
				visibility = "followers"
			}
		case "specified":
			if visibility != "specified" {
				visibility = "specified"
			}
		}

		if reply.LocalOnly && channel == nil {
			localOnly = true
		}
	}
	if opts.Lottery != nil && (visibility != "public" || channel != nil || reply != nil || renote != nil || opts.Poll != nil) {
		return nil, ErrInvalidLotteryNote
	}

	text := trimText(opts.Text)

	tags, emojis, mentioned, err := s.extract(ctx, opts, text, visibleUsers)
	if err != nil {
		return nil, err
	}

	// The accounts the text of the note mentions. The author of the note it
	// replies to and the accounts it is only for are added to the mentions of
	// the note, and they are told about it as well, the way the upstream
	// NoteCreateService does it.

	// The author of the note that is replied to is mentioned as well.
	if reply != nil && reply.UserID != author.ID && !contains(mentioned, reply.UserID) {
		mentioned = append(mentioned, reply.UserID)
	}

	if visibility == "specified" {
		for _, u := range visibleUsers {
			if !contains(mentioned, u.ID) {
				mentioned = append(mentioned, u.ID)
			}
		}
		if reply != nil && !contains(userIDsOf(visibleUsers), reply.UserID) {
			visibleUsers = append(visibleUsers, &sqlc.User{ID: reply.UserID})
		}
	}

	read, err := policiesOf()
	if err != nil {
		return nil, err
	}
	if limit, ok := read["mentionLimit"].(float64); ok && len(mentioned) > 0 && float64(len(mentioned)) > limit {
		return nil, ErrContainsTooManyMentions
	}

	// The row of the note, its poll and the counters that it raises are
	// written in one transaction, so that a failure leaves no note behind
	// and a success leaves a note that is counted.
	note, err := s.insert(ctx, author, opts, text, visibility, localOnly, channel, files, tags, emojis, mentioned, reply, renote, visibleUsers)
	if err != nil {
		return nil, err
	}

	s.afterCreate(ctx, note, author, opts.Poll, mentioned, reply, renote)
	return note, nil
}

func (s *Service) afterCreate(ctx context.Context, note *sqlc.Note, author *sqlc.User, poll *PollOptions, mentioned []string, reply, renote *sqlc.Note) {
	// Everything below runs after the note is committed, and none of it may
	// fail the call.
	//
	// The note exists whatever happens here. A client that received an error
	// would retry the request, and a retry of a request that already wrote a
	// note is a second note: the client has no way to tell the two apart.
	// The failure of a derived step is a notice in the log rather than an
	// answer to the client, and the step is derived in every case - the
	// charts, the counts of the hashtags, the timelines of the
	// roles and the delivery all read the note rather than define it.
	//
	// The steps also outlive the request that wrote the note: a client that
	// walks away with its connection must not take the charts, the
	// notifications and the delivery of the note with it, so they run on a
	// context the request cannot cancel.
	//
	// The context is bounded all the same. A step that waits on a statement
	// or on another instance holds a connection and a goroutine for as long
	// as it waits, and the note is written already: a step that outlives the
	// bound is a notice in the log, the way a step that failed is.
	background, cancel := context.WithTimeout(context.WithoutCancel(ctx), afterWriteTimeout)
	defer cancel()

	// The accounts that muted the thread of the note hear of nothing, and the
	// answer is the same for the stream and for the notification, so it is
	// read once.
	//
	// The upstream NoteCreateService asks for it twice, once for the stream
	// of the accounts the note is about (the main channel of the note) and
	// once for the notifications of it, and every ask is a query per account.
	// A thread of mute that cannot be read does not stop the note: the note
	// exists and the accounts are told about it.
	muted, err := s.mutedAccounts(background, note, mentioned, reply)
	if err != nil {
		logAfterWrite("find the accounts that muted the thread of the note", err)
	}

	if poll != nil && poll.ExpiresAt != nil {
		if err := pollqueue.Enqueue(background, s.currentQueue(), note.ID, *poll.ExpiresAt); err != nil {
			logAfterWrite("put the notification of the end of the poll into the queue", err)
		}
	}

	// The charts of the instance count the note and the account that wrote
	// it.
	if err := chart.NotesUpdated(background, s.pool, note, true); err != nil {
		logAfterWrite("count the note in the charts of the instance", err)
	}
	if err := chart.ActiveUserWrite(background, s.pool, author); err != nil {
		logAfterWrite("count the write of the account", err)
	}

	// The note that is renoted may join the rankings of the instance. The
	// ranking lives in the memory of the process, so it is not part of the
	// transaction and it is written here rather than in it: a ranking entry
	// of a note that the database rolled back is an entry that nothing can
	// correct.
	//
	// The upstream backend only counts the renote when it renotes the note
	// of another user and the author is not a bot.
	if renote != nil && renote.UserID != author.ID && !author.IsBot {
		s.featured.Highlight(renote, 5)
	}

	// Count hashtags for public and home notes.
	//
	// The upstream backend only counts the hashtags of the notes that are
	// public or for the followers of their author.
	if note.Visibility == "public" || note.Visibility == "home" {
		if err := s.hashtags.Mention(background, author.ID, note.Tags); err != nil {
			logAfterWrite("count the hashtags of the note", err)
		}
	}

	// The note joins the timelines of the roles of its author.
	if err := s.roles.AddNote(background, note, author); err != nil {
		logAfterWrite("hand the note to the timelines of the roles", err)
	}

	// The note reaches the role timelines and the accounts involved.
	//
	// The upstream backend tells the accounts the note is about about it
	// before it notifies them, so the port does the same.
	if err := s.Publish(background, note, author, mentioned, reply, renote, muted); err != nil {
		logAfterWrite("announce the note to the stream", err)
	}

	// The note joins the index of the search.
	//
	// The index is written after the note exists, and the caller is not held
	// by it: the upstream backend does not await the index either, and a
	// server of the search that is slow is not a reason for a note that
	// cannot be written.
	search.IndexNote(s.cfg, note)

	if err := s.notify(background, note, author, mentioned, reply, renote, muted); err != nil {
		logAfterWrite("tell the accounts the note is about", err)
	}

}

// afterWriteTimeout is the time the steps that follow a written note may
// take.
//
// The steps are derived from the note and the note is committed, so they are
// let go rather than awaited forever: the bound is wide enough for the
// packing of the note, the notifications of the accounts it is about and a
// delivery of a webhook, and narrow enough that a statement that waits on a
// lock does not hold a connection for the rest of the day.
const afterWriteTimeout = 30 * time.Second

// logAfterWrite writes a notice about a step that runs after the note is
// committed.
//
// The steps that follow the writing of a note cannot fail the call, because the
// note is already there and the client would write a second one by retrying.
// They are not silent either: a count that stopped moving is a fact that the
// operator has to be able to see.
func logAfterWrite(step string, err error) {
	slog.Default().Warn("a step after the note failed", "step", step, "error", err)
}

// notify tells the accounts a note is about that it exists.
//
// The rules are the ones of the upstream NoteCreateService.
//
// The accounts a note is about are the accounts the text of the note mentions,
// the author of the note it replies to and the accounts it is only for.
//
// The accounts that muted the thread of the note hear of nothing, the way the
// upstream backend does it.
//
// The muted accounts are read by the caller and handed over, because the
// stream of the accounts the note is about needs the same answer.
func (s *Service) notify(ctx context.Context, n *sqlc.Note, author *sqlc.User, mentioned []string, reply, renote *sqlc.Note, muted map[string]bool) error {
	targets := notification.NoteTargets{
		Mentions:       mentioned,
		Visibility:     string(n.Visibility),
		VisibleUserIDs: n.VisibleUserIDs,
	}

	if reply != nil {
		targets.ReplyUserID = reply.UserID
	}
	if renote != nil {
		targets.RenoteUserID = renote.UserID
		targets.TargetNoteID = renote.ID
		targets.IsQuote = isQuote(n)
	}

	// The accounts that muted the thread of the note hear of nothing.
	if muted[targets.ReplyUserID] {
		targets.ReplyUserID = ""
	}
	targets.Mentions = withoutMuted(mentioned, muted)

	return s.notifications.NotifyNote(ctx, n.ID, author.ID, targets)
}

// mutedAccounts returns the accounts of the given ones that muted the thread
// of the note.
//
// The rules are the ones of the upstream NoteCreateService, which does not tell
// an account of a note that belongs to a thread the account muted.
//
// The thread of a note that replies to another one is the thread of that other
// one, so the mute of the reply and the mute of the mention are the same one.
func (s *Service) mutedAccounts(ctx context.Context, n *sqlc.Note, mentioned []string, reply *sqlc.Note) (map[string]bool, error) {
	muted := map[string]bool{}

	thread := n.Thread()
	if thread == "" {
		return muted, nil
	}

	accounts := make([]string, 0, len(mentioned)+1)
	accounts = append(accounts, mentioned...)
	if reply != nil {
		accounts = append(accounts, reply.UserID)
	}

	for _, id := range accounts {
		if id == "" || muted[id] {
			continue
		}

		isMuted, err := s.threadMutings.Exists(ctx, id, thread)
		if err != nil {
			return nil, err
		}
		if isMuted {
			muted[id] = true
		}
	}

	return muted, nil
}

// withoutMuted returns the accounts of the given ones that did not mute the
// thread of the note.
func withoutMuted(accounts []string, muted map[string]bool) []string {
	out := make([]string, 0, len(accounts))

	for _, id := range accounts {
		if muted[id] {
			continue
		}
		out = append(out, id)
	}

	return out
}

// Publish announces a note to the listeners of the stream.
//
// The upstream backend packs the note for the stream without a user and
// without hiding its content, because every connection decides for itself
// whether it may see the note.
//
// The detailed form is the default of the upstream packing, so the note holds
// the note it replies to and the note it renotes.
//
// The note joins the timeline of every role of its author and the stream of
// each role of its author.
//
// The accounts the note is about hear of it on the main channel of their own:
// every account the note is about hears of the mention, the account the note
// replies to hears of the reply, and the account the note renotes hears of the
// renote.
//
// The muted accounts are read by the caller and handed over, because the
// notification of the note needs the same answer.
func (s *Service) Publish(ctx context.Context, n *sqlc.Note, author *sqlc.User, mentioned []string, reply, renote *sqlc.Note, muted map[string]bool) error {
	packed, err := s.Pack(ctx, n, nil, PackOptions{
		Detail:                       true,
		SkipHide:                     true,
		WithReactionAndUserPairCache: true,
	})
	if err != nil {
		return err
	}

	stream.Default.Publish(stream.Event{Type: "notesStream", Body: packed})

	// The account of the note that the note answers hears of the reply on the
	// channel of the note it answers.
	//
	// The upstream backend publishes the reply on the channel of the note it
	// answers, so that a client that watches the note hears of the reply.
	if reply != nil {
		stream.Default.Publish(stream.Event{
			Type: "noteStream",
			Body: stream.NoteStreamEvent{
				ID:             reply.ID,
				UserID:         reply.UserID,
				Visibility:     string(reply.Visibility),
				VisibleUserIDs: reply.VisibleUserIDs,
				Type:           stream.EventNoteReplied,
				Body: map[string]any{
					"id":     n.ID,
					"userId": author.ID,
				},
			},
		})
	}

	// The note joins the timeline of every role of its author.
	roles, err := s.roles.RolesOf(ctx, author.ID)
	if err != nil {
		return err
	}
	for _, r := range roles {
		stream.Default.Publish(stream.Event{
			Type: "roleTimelineStream",
			Body: stream.RoleTimelineStreamEvent{
				RoleID: r.ID,
				Type:   "note",
				Body:   packed,
			},
		})
	}

	if err := s.webhooks.Notify(ctx, author.ID, "note", map[string]any{
		"note": packed,
	}); err != nil {
		return err
	}

	// The accounts the note is about hear of it.
	if err := s.publishMain(ctx, n, author, mentioned, reply, renote, packed, muted); err != nil {
		return err
	}

	return nil
}

// publishMain tells the accounts a note is about that it exists.
//
// The rules are the ones of the upstream NoteCreateService: every account the
// note is about hears of the mention, the account the note replies to hears of
// the reply, and the account the note renotes hears of the renote.
//
// The accounts the note is about are the accounts the text of the note
// mentions, the author of the note it replies to and the accounts it is only
// for, the way the upstream backend collects them.
//
// The upstream backend packs the note of a mention for the account that is
// mentioned, so that the note holds the reaction of that account.
//
// The accounts that muted the thread of the note hear of nothing, the way the
// upstream backend does it.
//
// The muted accounts are read by the caller and handed over, because the
// notification of the note needs the same answer.
func (s *Service) publishMain(ctx context.Context, n *sqlc.Note, author *sqlc.User, mentioned []string, reply, renote *sqlc.Note, packed map[string]any, muted map[string]bool) error {
	for _, id := range mentioned {
		if muted[id] {
			continue
		}

		account, err := s.users.FindByID(ctx, id)
		if err != nil {
			return err
		}
		if account == nil {
			continue
		}

		detail, err := s.Pack(ctx, n, account, PackOptions{Detail: true})
		if err != nil {
			return err
		}

		publishMainEvent(id, stream.EventMention, detail)

		if err := s.webhooks.Notify(ctx, id, "mention", map[string]any{"note": detail}); err != nil {
			return err
		}
	}

	if reply != nil && !muted[reply.UserID] {
		publishMainEvent(reply.UserID, stream.EventReply, packed)

		if err := s.webhooks.Notify(ctx, reply.UserID, "reply", map[string]any{"note": packed}); err != nil {
			return err
		}
	}

	if renote != nil && renote.UserID != author.ID {
		publishMainEvent(renote.UserID, stream.EventRenote, packed)

		if err := s.webhooks.Notify(ctx, renote.UserID, "renote", map[string]any{"note": packed}); err != nil {
			return err
		}
	}

	return nil
}

// publishMainEvent tells the connections of an account about an event.
//
// The upstream backend publishes the events of the main channel on a channel
// of their own, which the connections of the account listen to.
func publishMainEvent(userID, eventType string, body any) {
	if userID == "" {
		return
	}

	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   eventType,
			Body:   body,
		},
	})
}

// insert writes the note and its poll.
func (s *Service) insert(
	ctx context.Context,
	author *sqlc.User,
	opts CreateOptions,
	text *string,
	visibility string,
	localOnly bool,
	channel *channel,
	files []*sqlc.DriveFile,
	tags, emojis, mentioned []string,
	reply, renote *sqlc.Note,
	visibleUsers []*sqlc.User,
) (*sqlc.Note, error) {
	createdAt := opts.CreatedAt
	// The upstream backend reads the moment a note was made out of the
	// moment the identifier of it was minted for, and the minter of the
	// identifiers holds a moment in the future down to the moment of the
	// read: a note that was written after the moment it says it was written
	// at would sort ahead of the notes that follow it forever.
	//
	// Source: packages/backend/src/core/IdService.ts (gen)
	if createdAt.IsZero() || createdAt.After(time.Now()) {
		createdAt = time.Now()
	}

	id := mid.AID(createdAt)

	var (
		replyID         *string
		replyUserID     *string
		replyUserHost   *string
		renoteID        *string
		renoteUserID    *string
		renoteUserHost  *string
		threadID        *string
		channelID       *string
		renoteChannelID *string
	)

	if reply != nil {
		replyID = &reply.ID
		replyUserID = &reply.UserID
		replyUserHost = reply.UserHost
		if reply.ThreadID != nil {
			threadID = reply.ThreadID
		} else {
			threadID = &reply.ID
		}
	}
	if renote != nil {
		renoteID = &renote.ID
		renoteUserID = &renote.UserID
		renoteUserHost = renote.UserHost
		renoteChannelID = renote.ChannelID
	}
	if channel != nil {
		channelID = &channel.ID
	}

	fileIDs := make([]string, 0, len(files))
	fileTypes := make([]string, 0, len(files))
	for _, file := range files {
		fileIDs = append(fileIDs, file.ID)
		fileTypes = append(fileTypes, file.Type)
	}

	visibleUserIDs := []string{}
	if visibility == "specified" {
		visibleUserIDs = userIDsOf(visibleUsers)
	}

	// The lists of the note may not be null.
	if tags == nil {
		tags = []string{}
	}
	if emojis == nil {
		emojis = []string{}
	}
	if mentioned == nil {
		mentioned = []string{}
	}

	// The upstream backend writes the accounts of the other instances that
	// the note mentions into the row of the note, so that the instance may
	// read them without asking the other instance again.
	mentionedRemote, err := s.mentionedRemoteUsers(ctx, mentioned)
	if err != nil {
		return nil, err
	}
	encodedMentioned, err := json.Marshal(mentionedRemote)
	if err != nil {
		return nil, fmt.Errorf("note: write the mentioned accounts of the other instances: %w", err)
	}

	var note *sqlc.Note
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if opts.Lottery != nil {
			enabled, err := q.NoteLotteryInstanceEnabledForShare(ctx)
			if err != nil {
				return fmt.Errorf("note: read instance lottery setting: %w", err)
			}
			if !enabled {
				return notelottery.ErrLotteryDisabled
			}
		}
		if err := q.NoteCreate(ctx, sqlc.NoteCreateParams{
			ID:                   id,
			ReplyID:              replyID,
			RenoteID:             renoteID,
			Text:                 text,
			CW:                   opts.CW,
			UserID:               author.ID,
			LocalOnly:            localOnly,
			Visibility:           sqlc.NoteVisibilityEnum(visibility),
			FileIDs:              fileIDs,
			AttachedFileTypes:    fileTypes,
			VisibleUserIDs:       visibleUserIDs,
			Mentions:             mentioned,
			Emojis:               emojis,
			Tags:                 tags,
			HasPoll:              opts.Poll != nil,
			ReplyUserID:          replyUserID,
			RenoteUserID:         renoteUserID,
			ChannelID:            channelID,
			ThreadID:             threadID,
			ReactionAcceptance:   opts.ReactionAcceptance,
			RenoteChannelID:      renoteChannelID,
			URI:                  opts.URI,
			URL:                  opts.URL,
			UserHost:             author.Host,
			ReplyUserHost:        replyUserHost,
			RenoteUserHost:       renoteUserHost,
			MentionedRemoteUsers: encodedMentioned,
		}); err != nil {
			return fmt.Errorf("note: insert the note: %w", err)
		}
		if opts.Lottery != nil {
			if _, err := q.NoteLotteryOwnerLock(ctx, author.ID); err != nil {
				return fmt.Errorf("note: lock owner for lottery limit: %w", err)
			}
			active, err := q.NoteLotteryOwnerActiveCount(ctx, author.ID)
			if err != nil {
				return fmt.Errorf("note: count active lotteries: %w", err)
			}
			if active >= opts.Lottery.ActiveLimit {
				return notelottery.ErrLotteryLimitExceeded
			}
			if _, err := notelottery.CreateInTx(ctx, q, author.ID, id, opts.Lottery.WinnerCount, opts.Lottery.EndsAt, createdAt); err != nil {
				return fmt.Errorf("note: insert the lottery: %w", err)
			}
		}

		if opts.Poll != nil {
			votes := make([]int32, len(opts.Poll.Choices))
			if err := q.NotePollCreate(ctx, sqlc.NotePollCreateParams{
				NoteID:         id,
				ExpiresAt:      momentAt(opts.Poll.ExpiresAt),
				Multiple:       opts.Poll.Multiple,
				Choices:        opts.Poll.Choices,
				Votes:          votes,
				NoteVisibility: sqlc.PollNotevisibilityEnum(visibility),
				UserID:         author.ID,
				ChannelID:      channelID,
				UserHost:       author.Host,
			}); err != nil {
				return fmt.Errorf("note: insert the poll: %w", err)
			}
		}

		// The counters are raised in the transaction that writes the row
		// they count. A committed note with no counter is a note that its
		// author does not know it wrote, and a counter with no note is a
		// count of something that does not exist; one transaction is what
		// makes the two impossible.
		if err := s.updateCounters(ctx, q, author, reply, renote, channelID); err != nil {
			return err
		}

		// The row is read in the transaction that writes it. A read after
		// the commit is a step that can fail on a committed note: the caller
		// would be told the writing failed, would write the note again, and
		// the steps that follow the write would be skipped although the note
		// exists.
		written, err := q.NoteOfID(ctx, id)
		if err != nil {
			return fmt.Errorf("note: read the note that was written: %w", err)
		}
		note = &written
		return s.recordDelivery(ctx, q, note, FederationCreate)
	})
	if err != nil {
		return nil, err
	}

	return note, nil
}

func lotteryPolicyLimit(policies map[string]any, key string, fallback int64) int64 {
	value, ok := policies[key]
	if !ok {
		return fallback
	}
	switch number := value.(type) {
	case int:
		if number >= 0 {
			return int64(number)
		}
	case int32:
		if number >= 0 {
			return int64(number)
		}
	case int64:
		if number >= 0 {
			return number
		}
	case float64:
		if number >= 0 && number <= float64(^uint64(0)>>1) {
			return int64(number)
		}
	}
	return fallback
}

// mentionedRemoteUsers returns the accounts of the other instances that the
// note mentions.
//
// The upstream backend writes them into the row of the note, so that the
// instance may read them without asking the other instance again.
//
// Source: packages/backend/src/core/NoteCreateService.ts
func (s *Service) mentionedRemoteUsers(ctx context.Context, mentioned []string) ([]map[string]any, error) {
	if len(mentioned) == 0 {
		return []map[string]any{}, nil
	}

	rows, err := s.queries.NoteMentionedRemoteUsers(ctx, mentioned)
	if err != nil {
		return nil, fmt.Errorf("note: read the mentioned accounts of the other instances: %w", err)
	}

	out := []map[string]any{}
	for _, row := range rows {
		if row.Host == nil || *row.Host == "" {
			continue
		}

		entry := map[string]any{
			"uri":      stringOrEmpty(row.URI),
			"username": row.Username,
			"host":     *row.Host,
		}
		if row.URL != nil && *row.URL != "" {
			entry["url"] = *row.URL
		}
		out = append(out, entry)
	}

	return out, nil
}

// updateCounters raises the counters of the note, of the author and of the
// notes that are replied to or renoted.
//
// It runs inside the transaction of the note, so it writes the counters of the
// note that the same transaction is about to commit. The moment of the change of
// the account is written as well, because the list of the recommended accounts
// looks at it.
func (s *Service) updateCounters(
	ctx context.Context,
	q *sqlc.Queries,
	author *sqlc.User,
	reply, renote *sqlc.Note,
	channelID *string,
) error {
	if err := q.NoteAuthorCountIncrease(ctx, author.ID); err != nil {
		return fmt.Errorf("note: raise the note count of the author: %w", err)
	}

	if reply != nil {
		if err := q.NoteRepliesCountIncrease(ctx, reply.ID); err != nil {
			return fmt.Errorf("note: raise the reply count: %w", err)
		}
	}

	// The upstream backend only counts the renote when it renotes the note
	// of another user and the author is not a bot. The ranking of the
	// renoted note is not written here, because it is not a row.
	if renote != nil && renote.UserID != author.ID && !author.IsBot {
		if err := q.NoteRenoteCountIncrease(ctx, renote.ID); err != nil {
			return fmt.Errorf("note: raise the renote count: %w", err)
		}
	}

	// The channel of the note counts it, and remembers when it was written.
	//
	// The rules are the ones of the upstream NoteCreateService.
	if channelID != nil {
		if err := q.ChannelNoteCountIncrement(ctx, sqlc.ChannelNoteCountIncrementParams{
			ID:          *channelID,
			LastNotedAt: sqlc.Now(),
		}); err != nil {
			return fmt.Errorf("note: raise the note count of the channel: %w", err)
		}
	}

	return nil
}

// extract reads the tags, the emojis and the mentioned users of a note.
func (s *Service) extract(
	ctx context.Context,
	opts CreateOptions,
	text *string,
	_ []*sqlc.User,
) ([]string, []string, []string, error) {
	tokens := contentTokens(opts.CW, text, opts.Poll)

	var tags []string
	if !opts.NoExtractHashtags {
		for _, tag := range mfm.CollectHashtags(tokens) {
			if len([]rune(tag)) > MaxTagLength {
				continue
			}
			tags = append(tags, normalizeTag(tag))
			if len(tags) >= MaxNoteTags {
				break
			}
		}
	}

	var emojis []string
	if !opts.NoExtractEmojis {
		emojis = mfm.CollectEmojiNames(tokens)
	}

	var mentioned []string
	if !opts.NoExtractMentions {
		found, err := s.mentionUserIDs(ctx, mentionsOf(tokens))
		if err != nil {
			return nil, nil, nil, err
		}
		mentioned = found
	}

	return tags, emojis, mentioned, nil
}

// contentTokens reads the markup of the contents of a note the way the
// upstream implementation reads it: every content on its own, the body
// first, then the warning, then the choices of a poll
// (packages/backend/src/core/NoteCreateService.ts).
//
// The contents are read on their own so that the markup of one content does
// not run into the markup of the one that follows it: a warning that ends
// with the mark of a block of code and a body that begins with a word do
// not make a block of code of the two together.
func contentTokens(cw, text *string, poll *PollOptions) []mfm.Node {
	var tokens []mfm.Node
	tokens = append(tokens, mfm.Parse(*stringOrEmpty(text))...)
	tokens = append(tokens, mfm.Parse(*stringOrEmpty(cw))...)
	if poll != nil {
		for _, choice := range poll.Choices {
			tokens = append(tokens, mfm.Parse(choice)...)
		}
	}
	return tokens
}

// mentionsOf returns the accounts the trees of the contents of a note name.
func mentionsOf(tokens []mfm.Node) []Mention {
	var out []Mention
	seen := map[Mention]bool{}
	mfm.Walk(tokens, func(node mfm.Node) {
		if node.Kind != mfm.KindMention {
			return
		}
		mention := Mention{Username: node.Username, Host: node.Host}
		if mention.Username == "" || seen[mention] {
			return
		}
		seen[mention] = true
		out = append(out, mention)
	})
	return out
}

// usersByIDs returns the users with the given identifiers.
func (s *Service) usersByIDs(ctx context.Context, ids []string) ([]*sqlc.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.queries.UsersOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("note: read the users: %w", err)
	}

	out := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// usersByNames returns the local users with the given names.
//
// The lookup ignores the case of the name, the way the upstream
// implementation does. It reads the accounts of this instance alone, because a
// name that is written without a host names an account of this instance.
func (s *Service) usersByNames(ctx context.Context, names []string) ([]*sqlc.User, error) {
	if len(names) == 0 {
		return nil, nil
	}

	rows, err := s.queries.UsersOfLocalUsernames(ctx, lowerAll(names))
	if err != nil {
		return nil, fmt.Errorf("note: read the users: %w", err)
	}

	out := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// filesOf returns the files of a note.
//
// The files that do not belong to the user are left out, the way the
// upstream implementation does. The order of the files is the order the
// client sent them in.
func (s *Service) filesOf(ctx context.Context, userID string, ids []string) ([]*sqlc.DriveFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.queries.DriveFilesOfUserInOrder(ctx, sqlc.DriveFilesOfUserInOrderParams{
		UserID: userID,
		IDs:    ids,
	})
	if err != nil {
		return nil, fmt.Errorf("note: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// Blocked reports whether the first user blocks the second one.
func (s *Service) Blocked(ctx context.Context, blockerID, blockeeID string) (bool, error) {
	exists, err := s.queries.BlockingExists(ctx, sqlc.BlockingExistsParams{
		BlockerID: blockerID,
		BlockeeID: blockeeID,
	})
	if err != nil {
		return false, fmt.Errorf("note: read the blocks: %w", err)
	}
	return exists, nil
}

// VisibleForMe reports whether a note is visible to a user.
//
// The rules are the ones of the upstream NoteEntityService, kept in the
// notequery package so that every list of notes and every caller of a note
// agrees on them.
func (s *Service) VisibleForMe(ctx context.Context, n *sqlc.Note, meID string) (bool, error) {
	return notequery.VisibleForMeByID(ctx, s.queries, n, meID)
}

// channel is a row of the channel table.
type channel struct {
	ID                    string
	UserID                *string
	Name                  string
	Color                 string
	IsArchived            bool
	IsSensitive           bool
	AllowRenoteToExternal bool
	PostingPermission     string
}

// channel returns the channel with the given identifier.
//
// It returns nil when the channel does not exist or when it is archived.
func (s *Service) channel(ctx context.Context, id string) (*channel, error) {
	row, err := s.queries.ChannelOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note: read the channel: %w", err)
	}
	return channelOf(row), nil
}

// channelByID returns the channel with the given identifier.
//
// Unlike channel it also returns an archived channel, the way the upstream
// backend does when it looks for the channel of a note that is renoted or
// replied to.
func (s *Service) channelByID(ctx context.Context, id string) (*channel, error) {
	row, err := s.queries.ChannelOfIDAny(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note: read the channel: %w", err)
	}
	return channelOf(row), nil
}

// channelOf lays a row of the channel table out.
func channelOf(row sqlc.Channel) *channel {
	return &channel{
		ID:                    row.ID,
		UserID:                row.UserID,
		Name:                  row.Name,
		Color:                 row.Color,
		IsArchived:            row.IsArchived,
		IsSensitive:           row.IsSensitive,
		AllowRenoteToExternal: row.AllowRenoteToExternal,
		PostingPermission:     row.PostingPermission,
	}
}

// FindByID returns the note with the given identifier.
//
// It returns nil when no such note exists.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.Note, error) {
	note, err := s.queries.NoteOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note: look up the note: %w", err)
	}
	return &note, nil
}

// FindByIDs returns the notes with the given identifiers.
//
// The notes that are not there are left out of the answer.
func (s *Service) FindByIDs(ctx context.Context, ids []string) ([]*sqlc.Note, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	notes, err := s.queries.NoteOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("note: look up the notes: %w", err)
	}

	out := make([]*sqlc.Note, 0, len(notes))
	for i := range notes {
		out = append(out, &notes[i])
	}
	return out, nil
}

// isPureRenote reports whether the note is a renote without any content of
// its own.
func isPureRenote(n *sqlc.Note) bool {
	return n.RenoteID != nil && !isQuote(n)
}

// isQuote reports whether the note holds content of its own.
func isQuote(n *sqlc.Note) bool {
	return n.Text != nil || n.ReplyID != nil || n.CW != nil || n.HasPoll || len(n.FileIDs) > 0
}

// trimText renders the body of a note.
//
// The text is cut to the length the database may hold and the spaces around
// it are removed, the way the upstream implementation does.
func trimText(text *string) *string {
	if text == nil {
		return nil
	}

	runes := []rune(*text)
	if len(runes) > DBMaxNoteTextLength {
		runes = runes[:DBMaxNoteTextLength]
	}
	trimmed := strings.TrimSpace(string(runes))
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// sensitiveCheckText returns the text the instance looks at when it checks
// whether a note holds a sensitive word.
//
// The upstream backend looks at the content warning alone when the note has
// one, so a word of the body of a note that has a content warning never
// turns the note into a home note.
func sensitiveCheckText(cw, text *string) string {
	if cw != nil {
		return *cw
	}
	if text != nil {
		return *text
	}
	return ""
}

// concatNoteContents joins the texts of a note that the instance checks for
// the words it forbids.
//
// The upstream backend puts the content warning and the body of the note
// next to each other without a gap between them, because the two may run
// into each other.
func concatNoteContents(cw, text *string, poll *PollOptions) string {
	choices := []string{}
	if poll != nil {
		choices = poll.Choices
	}
	return *stringOrEmpty(cw) + *stringOrEmpty(text) + "\n" +
		strings.Join(choices, "\n") + "\n"
}

// stringOrEmpty returns the text of a pointer, or an empty text.
func stringOrEmpty(value *string) *string {
	if value == nil {
		empty := ""
		return &empty
	}
	return value
}

// contains reports whether the list holds the value.
func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// userIDsOf returns the identifiers of the users.
func userIDsOf(users []*sqlc.User) []string {
	out := make([]string, 0, len(users))
	for _, u := range users {
		out = append(out, u.ID)
	}
	return out
}

// lowerAll lower cases every name.
func lowerAll(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, strings.ToLower(name))
	}
	return out
}

// CreateArticleAnnouncement writes a local-only note inside the publication
// transaction. The returned function announces the note after commit.
func (s *Service) CreateArticleAnnouncement(ctx context.Context, q *sqlc.Queries, userID, text string) (string, func(context.Context), error) {
	author, err := q.UserOfID(ctx, userID)
	if err != nil {
		return "", nil, fmt.Errorf("note: read the article author: %w", err)
	}

	visibility, err := s.articleAnnouncementVisibility(ctx, q, userID, text)
	if err != nil {
		return "", nil, err
	}

	id := mid.AID(time.Now())
	if err := q.NoteCreate(ctx, sqlc.NoteCreateParams{
		ID: id, Text: &text, UserID: userID, LocalOnly: true,
		Visibility: visibility,
		FileIDs:    []string{}, AttachedFileTypes: []string{}, VisibleUserIDs: []string{},
		Mentions: []string{}, Emojis: []string{}, Tags: []string{},
		MentionedRemoteUsers: []byte("[]"),
	}); err != nil {
		return "", nil, fmt.Errorf("note: write the article announcement: %w", err)
	}
	if err := s.updateCounters(ctx, q, &author, nil, nil, nil); err != nil {
		return "", nil, err
	}
	written, err := q.NoteOfID(ctx, id)
	if err != nil {
		return "", nil, fmt.Errorf("note: read the article announcement: %w", err)
	}
	return id, func(ctx context.Context) {
		s.afterCreate(ctx, &written, &author, nil, nil, nil, nil)
	}, nil
}

// UpdateArticleAnnouncement synchronizes the article title with an existing note.
func (s *Service) UpdateArticleAnnouncement(ctx context.Context, q *sqlc.Queries, userID, id, text string) (func(context.Context), error) {
	_, err := q.NoteLockArticleAnnouncement(ctx, sqlc.NoteLockArticleAnnouncementParams{ID: id, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note: lock the article announcement: %w", err)
	}
	visibility, err := s.articleAnnouncementVisibility(ctx, q, userID, text)
	if err != nil {
		return nil, err
	}
	updatedAt := sqlc.Now()
	written, err := q.NoteUpdateArticleAnnouncement(ctx, sqlc.NoteUpdateArticleAnnouncementParams{
		ID: id, UserID: userID, Text: text, UpdatedAt: updatedAt, Visibility: visibility,
	})
	if err != nil {
		return nil, fmt.Errorf("note: update the article announcement: %w", err)
	}
	return func(context.Context) {
		s.publishChange(&written, "updated", map[string]any{
			"text": text, "cw": written.CW, "updatedAt": isoString(updatedAt.Time),
		})
		search.IndexNote(s.cfg, &written)
	}, nil
}

// articleAnnouncementVisibility applies ordinary note restrictions to the
// generated text. The article retains its own separate visibility.
func (s *Service) articleAnnouncementVisibility(ctx context.Context, q *sqlc.Queries, userID, text string) (sqlc.NoteVisibilityEnum, error) {
	settings, err := q.MetaLoad(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("note: read moderation settings for the article announcement: %w", err)
	}
	if keyword.Included(text, settings.ProhibitedWords) {
		return "", ErrContainsProhibitedWords
	}
	if keyword.Included(text, settings.SensitiveWords) {
		return sqlc.NoteVisibilityEnumHome, nil
	}
	policies, err := s.users.PoliciesInTransaction(ctx, q, userID, settings.Policies)
	if err != nil {
		return "", err
	}
	if canPublic, ok := policies["canPublicNote"].(bool); ok && !canPublic {
		return sqlc.NoteVisibilityEnumHome, nil
	}
	return sqlc.NoteVisibilityEnumPublic, nil
}

// DeleteArticleAnnouncement withdraws the note as part of the article's transaction.
func (s *Service) DeleteArticleAnnouncement(ctx context.Context, q *sqlc.Queries, userID, id string) (func(context.Context), error) {
	written, err := q.NoteLockArticleAnnouncement(ctx, sqlc.NoteLockArticleAnnouncementParams{ID: id, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note: read the withdrawn article announcement: %w", err)
	}
	if err := s.deleteInTransaction(ctx, q, &written, false); err != nil {
		return nil, err
	}
	return func(ctx context.Context) { s.afterDelete(ctx, &written, false) }, nil
}
