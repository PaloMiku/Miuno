/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/reaction"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/users"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/stream"

	"github.com/jackc/pgx/v5"
)

// inboxActions does the things that the instance does with the activities
// that it receives.
//
// The upstream backend holds the work of the activities of the inbox of the
// instance in a dozen services of it, and the port asks the services of the
// instance that it holds for them.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
type inboxActions struct {
	// following makes an account of another instance follow an account of
	// the instance.
	following *following.Service

	// reactions likes the notes of the instance.
	reactions *reaction.Service

	// blocks blocks the accounts of the instance.
	blocks *blocking.Service

	// notes writes the notes of the other instances into the database of the
	// instance and takes them away again.
	notes *note.Service

	// apNotes writes the note of a `Create` the way the upstream backend
	// does: with the address of the document of the note and the audience of
	// it.
	apNotes *activitypub.NoteService

	// questions writes the counts of the votes of a question of another
	// instance.
	//
	// The upstream backend asks the service `ApQuestionService` for it when
	// the object of an `Update` is a question.
	questions *activitypub.QuestionService

	// apPerson writes the changes of an account of another instance into the
	// database of the instance.
	//
	// The upstream backend asks the service `ApPersonService` for it when the
	// object of an `Update` is an account, and when an account of another
	// instance moves to another account.
	//
	// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
	apPerson *activitypub.PersonService

	// pollStore reads and writes the questions of the notes of the other
	// instances, for the counts of the votes of them.
	pollStore activitypub.PollStore

	// users reports the accounts of the instance.
	users *users.Service

	// accounts reads the accounts of the instance and of the other
	// instances.
	accounts *user.Service

	// audience computes the audience of a note of another instance.
	audience activitypub.AudienceParser

	// instanceURL is the address of the instance of the port.
	instanceURL string

	// cfg is the configuration of the instance, which the services of the
	// notifications and of the accounts read their settings from.
	cfg *config.Config

	// pool is the database of the instance.
	pool *db.Pool

	// deliverer delivers the activities of the instance to the instances of
	// the other networks.
	//
	// The upstream backend delivers them with the service
	// `ApDeliverManagerService`, and the port hands the deliverer to the
	// actions of the inbox, so that the acceptance of a following reaches
	// the other instance.
	//
	// Source: packages/backend/src/core/activitypub/ApDeliverManagerService.ts
	deliverer *activitypub.Deliverer

	// deps holds the services of the instance, which the federation hands
	// over, so that the actions read the services the instance holds.
	deps *api.Deps

	// relays reads the relay servers of the instance.
	//
	// Source: packages/backend/src/core/RelayService.ts
	relays *federatedinstance.Service
}

// queries returns the compiled queries of the database of the instance.
func (a *inboxActions) queries() *sqlc.Queries {
	return sqlc.New(a.pool)
}

// Follow accepts the request of an account of another instance to follow an
// account of the instance.
//
// The upstream backend does not put the request into a queue, because the
// account that sent it may send it again when the answer of the instance
// takes too long.
//
// The answer of the instance follows the branch the follow took: a follow
// that was accepted is told to the other instance with the activity of the
// accepting, a follow that waits for the approval of the followee is told
// nothing until the followee answers it, and a follow that the followee
// refuses because it blocked the follower is told with the activity of the
// refusal, so that the other instance stops asking.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:180-194,
// packages/backend/src/core/UserFollowingService.ts:132-157
func (a *inboxActions) Follow(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	follower, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	followee, err := a.localUserOf(ctx, activity["object"])
	if err != nil {
		return "", err
	}
	if followee == nil {
		return "skip: followee not found", nil
	}

	if a.following == nil {
		return "", errors.New("federation: the service of the relations is missing")
	}

	// The identifier of the activity of the follow is written into the row of
	// the request of it, so that the answer of the instance names the request
	// it answers.
	//
	// Source: packages/backend/src/core/activitypub/ApInboxService.ts:192
	result, err := a.following.Follow(ctx, follower, followee, following.FollowOptions{
		Silent:    true,
		RequestID: requestIDOf(activity),
	})

	// The followee that blocked the follower is told with the activity of the
	// refusal, so that the other instance stops asking: an error here would
	// be a request that is retried for good.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:132-136
	if errors.Is(err, following.ErrBlocked) {
		return a.rejectTheFollowOfTheFollowee(ctx, actor, followee, requestIDOf(activity))
	}
	// The follower that blocked the followee blocks it no more: the follow of
	// another instance is not a follow the follower asked for, and the block
	// the follower holds was made against the follow itself.
	//
	// Source: packages/backend/src/core/UserFollowingService.ts:137-139
	if errors.Is(err, following.ErrBlocking) {
		if a.blocks != nil {
			if err := a.blocks.Unblock(ctx, follower, followee); err != nil {
				return "", fmt.Errorf("federation: take the block of the followee back: %w", err)
			}
		}
		result = following.FollowNone
	} else if errors.Is(err, following.ErrAlreadyFollowing) {
		// The other instance sends the request again when it does not hear
		// the answer of the instance, and the following that is already
		// there is the following that the request asks for. A failure here
		// would retry the request without ever accepting it, and the other
		// instance would show the request as pending for good.
		result = following.FollowAccepted
	} else if err != nil {
		return "", fmt.Errorf("federation: follow the account: %w", err)
	}

	// The acceptance reaches the other instance only when the follow was
	// accepted: the request that waits for the followee is answered by the
	// activity of the accepting when the followee gives it.
	if result == following.FollowAccepted && a.deliverer != nil && actor != nil {
		if err := a.deliverer.DeliverAccept(ctx, actor, followee.ID, requestIDOf(activity)); err != nil {
			return "", fmt.Errorf("federation: deliver the acceptance of the following: %w", err)
		}
	}

	return activitypub.AnswerOK, nil
}

// rejectTheFollowOfTheFollowee tells the follower of another instance that the
// followee refuses its follow.
//
// Source: packages/backend/src/core/UserFollowingService.ts:132-136
func (a *inboxActions) rejectTheFollowOfTheFollowee(ctx context.Context, actor *activitypub.RemoteAccount, followee *sqlc.User, requestID string) (string, error) {
	if a.deliverer != nil && actor != nil {
		if err := a.deliverer.DeliverReject(ctx, actor, followee.ID, requestID); err != nil {
			return "", fmt.Errorf("federation: deliver the refusal of the following: %w", err)
		}
	}
	return activitypub.AnswerOK, nil
}

// requestIDOf returns the identifier of the request of the following.
//
// The upstream backend writes the identifier of the request of the following
// into the identifier of the activity of the following, so that the other
// instance may tell the requests of it apart.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func requestIDOf(activity activitypub.IObject) string {
	id, _ := activity["id"].(string)
	return id
}

// Like likes a note of the instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) Like(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	target, err := activitypub.APID(activity["object"])
	if err != nil {
		return "", err
	}

	note, err := a.noteOf(ctx, target)
	if err != nil {
		return "", err
	}
	if note == nil {
		return fmt.Sprintf("skip: target note not found %s", target), nil
	}

	given := activity["_misskey_reaction"]
	if given == nil {
		given = activity["content"]
	}
	if given == nil {
		given = activity["name"]
	}

	text, _ := given.(string)
	if text == "" {
		text = "❤️"
	}

	me, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.reactions == nil {
		return "", errors.New("federation: the service of the reactions is missing")
	}

	// The emojis that the activity names are written into the database of
	// the instance before the reaction is, so that the reaction of the
	// account names an emoji the instance knows.
	//
	// The upstream backend leaves a failure of the reading of the emojis
	// alone: the reaction is made all the same, and the service of the
	// reactions of it answers with the mark of the liking when the emoji
	// that the reaction names is not in the database of the instance.
	//
	// Source: packages/backend/src/core/activitypub/ApInboxService.ts
	if tags, ok := activity["tag"]; ok {
		if _, err := a.apNotes.ExtractEmojis(ctx, tags, actor.Host); err != nil {
			slog.Warn("the emojis of the reaction could not be read", "actor", actor.ID, "error", err)
		}
	}

	if err := a.reactions.Create(ctx, me, note, text); err != nil {
		// The upstream backend skips the liking that the account has made
		// already and throws every other failure, and the service of the
		// reactions of the port answers the two cases with the sentinels of
		// it.
		//
		// Source: packages/backend/src/core/activitypub/ApInboxService.ts
		if errors.Is(err, reaction.ErrAlreadyReacted) {
			return "skip: already reacted", nil
		}
		return "", fmt.Errorf("federation: like the note: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// UndoLike takes the liking of a note of the instance back.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) UndoLike(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	target, err := activitypub.APID(activity["object"])
	if err != nil {
		return "", err
	}

	note, err := a.noteOf(ctx, target)
	if err != nil {
		return "", err
	}
	if note == nil {
		return fmt.Sprintf("skip: target note not found %s", target), nil
	}

	me, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.reactions == nil {
		return "", errors.New("federation: the service of the reactions is missing")
	}

	if err := a.reactions.Delete(ctx, me, note); err != nil {
		// The upstream backend skips the taking back of a liking the account
		// never made and answers `ok` for it: the other instance sends the
		// activity again when it does not hear the answer, and a failure here
		// would retry the request for good.
		//
		// Source: packages/backend/src/core/activitypub/ApInboxService.ts
		if !errors.Is(err, reaction.ErrNotReacted) {
			return "", fmt.Errorf("federation: take the liking back: %w", err)
		}
	}

	return activitypub.AnswerOK, nil
}

// UndoFollow takes the request of an account of another instance to follow
// an account of the instance back.
//
// The upstream backend tells the three ways the taking back can end apart: a
// request that is still there is taken back, a relation that was accepted is
// stopped, and a taking back of nothing is skipped, because the other
// instance sends the activity again when it does not hear the answer and a
// failure of nothing would be retried for good.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:727-762
func (a *inboxActions) UndoFollow(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	followee, err := a.localUserOf(ctx, activity["object"])
	if err != nil {
		return "", err
	}
	if followee == nil {
		return "skip: followee not found", nil
	}

	me, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.following == nil {
		return "", errors.New("federation: the service of the relations is missing")
	}

	request, err := a.following.FindRequest(ctx, followee.ID, me.ID)
	if err != nil {
		return "", err
	}
	if request != nil {
		if err := a.following.CancelFollowRequest(ctx, followee, me); err != nil {
			return "", fmt.Errorf("federation: take the follow request back: %w", err)
		}
		return "ok: follow request canceled", nil
	}

	following, err := a.following.Find(ctx, me.ID, followee.ID)
	if err != nil {
		return "", err
	}
	if following != nil {
		if err := a.following.Unfollow(ctx, me, followee, true); err != nil {
			return "", fmt.Errorf("federation: take the following back: %w", err)
		}
		return "ok: unfollowed", nil
	}

	return "skip: リクエストもフォローもされていない", nil
}

// UndoBlock takes the blocking of an account of the instance back.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) UndoBlock(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	blockee, err := a.localUserOf(ctx, activity["object"])
	if err != nil {
		return "", err
	}
	if blockee == nil {
		return "skip: blockee not found", nil
	}

	me, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.blocks == nil {
		return "", errors.New("federation: the service of the blocks is missing")
	}

	if err := a.blocks.Unblock(ctx, me, blockee); err != nil {
		return "", fmt.Errorf("federation: take the block back: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// UndoAnnounce takes the sharing of a note of the instance back.
//
// The upstream backend takes the sharing back with the service that every
// deletion of a note goes through, and it leaves the taking back that found
// the sharing already taken away alone, because the other instance sends the
// activity again when it does not hear the answer.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts (undoAnnounce)
func (a *inboxActions) UndoAnnounce(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	uri, err := activitypub.APID(activity)
	if err != nil {
		return "", err
	}

	target, err := a.noteOf(ctx, uri)
	if err != nil {
		return "", err
	}
	if target == nil || target.UserID != actor.ID {
		return "skip: no such Announce", nil
	}

	if a.notes == nil {
		return "", errors.New("federation: the service of the notes is missing")
	}

	if err := a.notes.Delete(ctx, target, false); err != nil {
		// The sharing that the instance was told to take back may have been
		// taken back by another activity of the same instance already.
		if errors.Is(err, note.ErrNoteGone) {
			return "skip: announce already deleted", nil
		}
		return "", fmt.Errorf("federation: take the sharing back: %w", err)
	}

	return "ok: deleted", nil
}

// UndoAccept takes the acceptance of the request of an account of the
// instance to follow an account of another instance back.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) UndoAccept(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	follower, err := a.localUserOf(ctx, activity["object"])
	if err != nil {
		return "", err
	}
	if follower == nil {
		return "skip: follower not found", nil
	}

	if a.following == nil {
		return "", errors.New("federation: the service of the relations is missing")
	}

	following, err := a.following.Find(ctx, follower.ID, actor.ID)
	if err != nil {
		return "", err
	}
	if following == nil {
		return "skip: フォローされていない", nil
	}

	me, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if err := a.following.Unfollow(ctx, follower, me, true); err != nil {
		return "", fmt.Errorf("federation: take the following back: %w", err)
	}

	return "ok: unfollowed", nil
}

// AcceptFollow accepts the request of an account of the instance to follow
// an account of another instance.
//
// The upstream backend tells the following of a relay of the instance apart
// from the following of an account by the identifier of the activity of the
// following, which names the relay, and it records the acceptance of the relay
// rather than a relation of the accounts.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:250-254
func (a *inboxActions) AcceptFollow(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	follower, err := a.localUserOf(ctx, activity["actor"])
	if err != nil {
		return "", err
	}
	if follower == nil {
		return "skip: follower not found", nil
	}

	if relayID := relayIDOf(activity); relayID != "" {
		return a.answerRelay(ctx, relayID, actor, federatedinstance.RelayAccepted)
	}

	followee, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.following == nil {
		return "", errors.New("federation: the service of the relations is missing")
	}

	if err := a.following.AcceptFollowRequest(ctx, followee, follower); err != nil {
		return "", fmt.Errorf("federation: accept the request of the following: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// RejectFollow refuses the request of an account of the instance to follow
// an account of another instance.
//
// The upstream backend tells the following of a relay of the instance apart
// the way it does in the acceptance of it, and it records the refusal of the
// relay rather than a relation of the accounts.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:615-619
func (a *inboxActions) RejectFollow(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	follower, err := a.localUserOf(ctx, activity["actor"])
	if err != nil {
		return "", err
	}
	if follower == nil {
		return "skip: follower not found", nil
	}

	if relayID := relayIDOf(activity); relayID != "" {
		return a.answerRelay(ctx, relayID, actor, federatedinstance.RelayRejected)
	}

	followee, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.following == nil {
		return "", errors.New("federation: the service of the relations is missing")
	}

	if err := a.following.RejectFollowRequest(ctx, followee, follower); err != nil {
		return "", fmt.Errorf("federation: refuse the request of the following: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// relayFollowPattern reads the identifier of the relay out of the identifier of
// the activity of the following of it.
//
// The upstream backend writes the identifier of the relay into the identifier
// of the activity of the following, and it reads the identifier back out of it
// when the relay answers.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:251
var relayFollowPattern = regexp.MustCompile(`follow-relay/(\w+)`)

// relayIDOf returns the identifier of the relay that the activity of a
// following names, and nothing when the following is the following of an
// account.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:251
func relayIDOf(activity activitypub.IObject) string {
	id, _ := activity["id"].(string)
	match := relayFollowPattern.FindStringSubmatch(id)
	if match == nil {
		return ""
	}
	return match[1]
}

// answerRelay records the answer of a relay to the request of the following of
// the instance.
//
// The upstream backend answers with the number of the relays that the answer
// changed, and it leaves the answer that came from somebody else than the
// relay alone: an instance that holds no relay of that identifier, or a relay
// whose request was answered already, changes nothing.
//
// Source: packages/backend/src/core/RelayService.ts (updateRequestingRelayStatus)
func (a *inboxActions) answerRelay(ctx context.Context, relayID string, actor *activitypub.RemoteAccount, status string) (string, error) {
	if a.relays == nil {
		return "", errors.New("federation: the service of the relays is missing")
	}

	sharedInbox := ""
	if actor != nil && actor.SharedInbox != nil {
		sharedInbox = *actor.SharedInbox
	}
	inbox := ""
	if actor != nil {
		inbox = actor.Inbox
	}

	affected, err := a.relays.AnswerRelay(ctx, relayID, inbox, sharedInbox, status)
	if err != nil {
		return "", fmt.Errorf("federation: record the answer of the relay: %w", err)
	}
	if affected == 0 {
		return "skip: no such relay to answer", nil
	}

	return "ok: relay " + status, nil
}

// isRelayActor reports whether the account that sent an activity is a relay
// that accepted the activities of the instance.
//
// The upstream backend tells the relay apart by the inbox of the account or by
// the shared inbox of the instance of it, because a relay delivers the notes
// that it carries from its own account.
//
// Source: packages/backend/src/core/RelayService.ts (isRelayActor)
func (a *inboxActions) isRelayActor(ctx context.Context, actor *activitypub.RemoteAccount) (bool, error) {
	if a.relays == nil || actor == nil {
		return false, nil
	}

	inboxes, err := a.relays.AcceptedRelayInboxes(ctx)
	if err != nil {
		return false, err
	}

	for _, inbox := range inboxes {
		if actor.Inbox != "" && federatedinstance.SameRelayInbox(inbox, actor.Inbox) {
			return true, nil
		}
		if actor.SharedInbox != nil && *actor.SharedInbox != "" && federatedinstance.SameRelayInbox(inbox, *actor.SharedInbox) {
			return true, nil
		}
	}

	return false, nil
}

// federationAllowedURI reports whether the instance federates with the
// instance that holds the document at the address.
//
// The rules are the ones of the `isFederationAllowedUri` of the upstream
// backend: the address is read for the host of it, and the host is held
// against the settings of the instance, the way the reader of the documents
// of the federation holds the host of a document it fetches against them. The
// instance always federates with itself, and the settings of the instance do
// not name it.
//
// Source: packages/backend/src/core/UtilityService.ts
func (a *inboxActions) federationAllowedURI(ctx context.Context, uri string) (bool, error) {
	host := hostOfAddress(uri)
	if host == "" {
		return false, nil
	}

	host = federatedinstance.ToPuny(host)
	if host == federatedinstance.ToPuny(hostOf(a.cfg)) {
		return true, nil
	}

	if a.pool == nil {
		// The instance that holds no database federates with no other
		// instance either, and an answer that lets the activity through
		// would turn a broken instance into one that takes everything.
		return false, nil
	}

	read, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	settings, err := meta.Load(read, a.pool)
	if err != nil {
		return false, fmt.Errorf("federation: read the settings of the instance: %w", err)
	}

	return settings.AllowsHost(host), nil
}

// Create writes the note of a new object into the database of the instance.
//
// The upstream backend writes the note of the object of the activity, and it
// refuses a note that the instance holds already.
//
// The note is written with the service of the ActivityPub notes, which keeps
// the address of the note and the visibility of its audience: a note that the
// service of the notes of the instance writes holds no address, so the
// instance stores the same note again on every delivery of the activity, and
// it never finds the note again when the author deletes it.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) Create(ctx context.Context, actor *activitypub.RemoteAccount, _ activitypub.IObject, object activitypub.IObject, resolver activitypub.Resolver) (string, error) {
	uri, err := activitypub.APID(object)
	if err != nil {
		return "", err
	}

	exist, err := a.noteOf(ctx, uri)
	if err != nil {
		return "", err
	}
	if exist != nil {
		return "skip: note exists", nil
	}

	if a.apNotes == nil {
		return "", errors.New("federation: the service of the notes of the other instances is missing")
	}
	if actor == nil {
		return "skip: the note names no author", nil
	}
	if !strings.EqualFold(hostOfAddress(uri), actor.Host) {
		// The note of another instance lives on the instance of its author.
		// A note that names an address anywhere else is a note the instance
		// is asked to fetch for whoever sent the activity.
		return "skip: the note is not of the account that sent it", nil
	}

	remoteNote, err := a.apNotes.CreateNote(ctx, object, actor, resolver, nil)
	if err != nil {
		return "", fmt.Errorf("federation: write the note: %w", err)
	}

	// The accounts of the instance that the note mentions hear of it, the way
	// the upstream backend tells them with the events of the mentions when the
	// note of another instance is not carried in silence.
	//
	// Source: packages/backend/src/core/activitypub/ApInboxService.ts
	// Source: packages/backend/src/core/NoteCreateService.ts (createMentionedEvents)
	if remoteNote != nil {
		a.notifyMentionedLocals(ctx, remoteNote, actor)
		a.collectTheNote(ctx, remoteNote, actor)
	}

	return activitypub.AnswerOK, nil
}

// collectTheNote counts the hashtags and notes of a remote author.
//
// Source: packages/backend/src/core/NoteCreateService.ts
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (a *inboxActions) collectTheNote(ctx context.Context, remote *activitypub.RemoteNote, actor *activitypub.RemoteAccount) {
	if a.pool == nil || remote.URI == "" {
		return
	}

	noteRow, err := a.queries().FederationNoteOfURI(ctx, &remote.URI)
	if err != nil {
		slog.Warn("the note of another instance could not be read for processing", "error", err)
		return
	}

	author, err := a.accounts.FindByID(ctx, actor.ID)
	if err != nil || author == nil {
		return
	}

	// Count hashtags when the note is public or for
	// the followers of its author.
	if noteRow.Visibility == "public" || noteRow.Visibility == "home" {
		if err := a.deps.Hashtags.Mention(ctx, author.ID, noteRow.Tags); err != nil {
			slog.Warn("the hashtags of the note of another instance were not counted", "error", err)
		}
	}

	// The count of the notes of the author moves with the note, the way the
	// upstream backend counts the notes of an account of another instance.
	if err := a.queries().FederationUserNotesCountIncrease(ctx, author.ID); err != nil {
		slog.Warn("the count of the notes of the author was not raised", "error", err)
	}

	// The instance the note came from holds the note in the count of its
	// notes, and the chart of it counts the note, the way the upstream
	// backend tells the service of the instances of the federation with the
	// queue that folds the counts, and its chart of the instances beside it.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts:765
	if noteRow.UserHost != nil {
		if settings, err := meta.Load(ctx, a.pool); err == nil && settings != nil && settings.EnableStatsForFederatedInstances {
			if err := a.queries().InstanceAdjustNotes(ctx, sqlc.InstanceAdjustNotesParams{
				Host:  *noteRow.UserHost,
				Delta: 1,
			}); err != nil {
				slog.Warn("the notes of the instance were not counted", "host", *noteRow.UserHost, "error", err)
			}
		}
		if err := chart.InstanceNote(ctx, a.pool, &noteRow, true); err != nil {
			slog.Warn("the chart of the instance was not written", "host", *noteRow.UserHost, "error", err)
		}
	}
}

// notifyMentionedLocals tells the accounts of the instance that a note of
// another instance mentions that the note exists.
//
// The upstream backend writes the notification of the mention for the accounts
// of the instance only, and it tells none of the accounts that muted the
// thread of the note. The events of the stream and of the webhooks follow the
// notification, because the client of the instance shows the mention on the
// channel of the account that hears of it.
//
// Source: packages/backend/src/core/NoteCreateService.ts (createMentionedEvents)
func (a *inboxActions) notifyMentionedLocals(ctx context.Context, remote *activitypub.RemoteNote, actor *activitypub.RemoteAccount) {
	if a.pool == nil || len(remote.Mentions) == 0 {
		return
	}

	// The thread of a note of another instance is the note itself unless the
	// note answers another one, and the muting of the thread is read the way
	// the muting of a note of the instance is read.
	target, err := a.noteOf(ctx, remote.URI)
	if err != nil || target == nil {
		return
	}

	muted := map[string]bool{}
	mutings := a.deps.ThreadMutings
	for _, id := range remote.Mentions {
		isMuted, err := mutings.Exists(ctx, id, target.Thread())
		if err != nil {
			return
		}
		if isMuted {
			muted[id] = true
		}
	}

	accounts := a.accounts
	hooks := a.deps.Webhooks

	for _, id := range remote.Mentions {
		if muted[id] {
			continue
		}

		account, err := accounts.FindByID(ctx, id)
		if err != nil {
			return
		}
		// A mention that names no account of the instance is a mention of
		// another instance, and the account of that instance hears of the
		// note on its own instance.
		if account == nil || account.Host != nil {
			continue
		}

		// The notification is not made when the account does not want it or
		// when it muted the account that caused the note.
		if err := a.deps.Notifications.Create(ctx, id, sqlc.Notification{
			Type:       "mention",
			NotifierID: remote.UserID,
			NoteID:     target.ID,
		}); err != nil {
			return
		}

		// The events of the stream and of the webhooks are the ones the
		// upstream backend publishes for the account the note is about. The
		// note is packed for the account that hears of it, so that the note
		// holds what that account may read of it.
		packed, err := a.notes.PackNote(ctx, target.ID, account)
		if err != nil {
			return
		}

		stream.Default.Publish(stream.Event{
			Type: "mainStream",
			Body: stream.MainStreamEvent{
				UserID: id,
				Type:   stream.EventMention,
				Body:   packed,
			},
		})

		if err := hooks.Notify(ctx, id, "mention", map[string]any{"note": packed}); err != nil {
			return
		}
	}
}

// Announce shares a note of another instance with the accounts of the
// instance.
//
// The upstream backend computes the audience of the note out of the fields
// `to` and `cc` of the activity, and it creates the note of the sharing, and
// it refuses the sharing when the note that is shared may not be read by the
// account that shared it.
//
// A sharing that a relay of the instance carried is not a sharing of the
// relay: the relays share the notes of the instances that they carry with
// every instance that follows them, so the note is published to the timeline
// of the instance rather than stored as a sharing, and the note itself is the
// row the instance dedupes the delivery of it on.
//
// The sharing carries the identifier of the activity of the announce with it,
// so that the taking back of the sharing finds it again, and a sharing whose
// identifier is in the database of the instance already is left alone: the
// other instance sends the activity again when it does not hear the answer,
// and the second row of the same sharing would be counted twice.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts (announceNote)
func (a *inboxActions) Announce(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject, target activitypub.IObject, resolver activitypub.Resolver) (string, error) {
	if a.notes == nil {
		return "", errors.New("federation: the service of the notes is missing")
	}

	activityURI, err := activitypub.APID(activity)
	if err != nil {
		return "", err
	}

	targetURI, err := activitypub.APID(target)
	if err != nil {
		return "", err
	}

	// The upstream backend reads the sharing of a relay under the identifier
	// of the note itself, because the relay shares the note again rather than
	// making a sharing of its own.
	fromRelay, err := a.isRelayActor(ctx, actor)
	if err != nil {
		return "", err
	}
	uri := activityURI
	if fromRelay {
		uri = targetURI
	}

	// The upstream backend asks whether the instance federates with the
	// instance that holds the sharing and the note before it reads either:
	// a relay carries the notes of every instance that follows it, so the
	// note that a relay shares may hold the address of an instance that the
	// instance blocked, and the sharing of an account of another instance
	// holds the address of the instance that wrote it.
	//
	// Source: packages/backend/src/core/activitypub/ApInboxService.ts (announceNote)
	if allowed, err := a.federationAllowedURI(ctx, uri); err != nil {
		return "", err
	} else if !allowed {
		return "skip: the instance of the sharing does not federate", nil
	}

	// The upstream backend leaves the sharing alone when the instance holds
	// the note of it already, under the identifier of the activity of it.
	if exist, err := a.noteOf(ctx, uri); err != nil {
		return "", err
	} else if exist != nil {
		return "skip: announce exists", nil
	}

	// The upstream backend reads the note that is shared out of the database
	// of the instance, and it fetches the note of another instance and writes
	// it into the database of the instance when the instance does not hold it
	// yet: a sharing of a note that the instance never saw would be refused
	// otherwise, although the note of it is reachable.
	//
	// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts (resolveNote)
	renote, err := a.resolveNote(ctx, target, targetURI, resolver)
	if err != nil {
		// The upstream backend skips the sharing whose target cannot be read
		// because of a refusal of the client, and it keeps the activity for
		// another attempt when the refusal may pass.
		var status *activitypub.StatusError
		if errors.As(err, &status) && !status.IsRetryable() {
			return fmt.Sprintf("Ignored announce target %s - %d", targetURI, status.StatusCode), nil
		}
		return "", fmt.Errorf("federation: read the note that is shared: %w", err)
	}
	if renote == nil {
		return "announce target is null", nil
	}

	// The upstream backend publishes the note that a relay carried to the
	// timeline of the instance, and it makes no row of the sharing: a relay
	// carries the note of another instance, and the account that wrote it did
	// not share it here.
	if fromRelay {
		packed, err := a.notes.Pack(ctx, renote, nil, note.PackOptions{
			SkipHide:                     true,
			WithReactionAndUserPairCache: true,
		})
		if err != nil {
			return "", fmt.Errorf("federation: pack the note that a relay carried: %w", err)
		}

		stream.Default.Publish(stream.Event{Type: "notesStream", Body: packed})
		return activitypub.AnswerOK, nil
	}

	if isPureRenote(renote) {
		return "skip: cannot renote pure renote", nil
	}

	me, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	// The upstream backend refuses the sharing of a note that the account
	// that shares it may not read.
	visible, err := a.notes.VisibleForMe(ctx, renote, me.ID)
	if err != nil {
		return "", fmt.Errorf("federation: read the visibility of the note: %w", err)
	}
	if !visible {
		return "skip: invalid actor for this activity", nil
	}

	// The upstream backend computes the audience of the sharing out of the
	// fields `to` and `cc` of the activity.
	visibility := "public"
	visibleIDs := []string{}
	if a.audience != nil {
		audience, err := a.audience.ParseAudience(ctx, actor, activity["to"], activity["cc"], resolver)
		if err != nil {
			return "", fmt.Errorf("federation: read the audience of the sharing: %w", err)
		}
		visibility = audience.Visibility
		for _, account := range audience.VisibleUsers {
			visibleIDs = append(visibleIDs, account.ID)
		}
	}

	// The upstream backend reads the moment the sharing was carried out out
	// of the field `published` of the activity, and the row of the sharing
	// holds that moment: the sharing of an account of another instance took
	// place when the other instance says it did, not when the activity
	// arrived. A text the reader of the moments of the documents of the
	// federation reads no moment out of holds no moment, the way the class
	// `Date` of the runtime of Node reads no moment out of it.
	//
	// The upstream backend leaves a sharing whose moment lies before the
	// moment the note it shares was written alone: an activity that says it
	// went out before the note it shares existed was malformed, and a
	// sharing of it would hold a moment the notes of the instance never
	// reach.
	//
	// Source: packages/backend/src/core/activitypub/ApInboxService.ts (announceNote)
	var createdAt time.Time
	if published, ok := activity["published"].(string); ok && published != "" {
		if moment, ok := activitypub.ParseAPTime(published); ok {
			createdAt = moment
		}
	}
	if !createdAt.IsZero() {
		writtenAt, err := mid.ParseAID(renote.ID)
		if err != nil {
			return "", fmt.Errorf("federation: read the moment the note that is shared was written: %w", err)
		}
		if createdAt.Before(writtenAt) {
			return "skip: malformed createdAt", nil
		}
	}

	if _, err := a.notes.Create(ctx, me, note.CreateOptions{
		CreatedAt:      createdAt,
		RenoteID:       &renote.ID,
		Visibility:     visibility,
		VisibleUserIDs: visibleIDs,
		URI:            &activityURI,
	}); err != nil {
		return "", fmt.Errorf("federation: create the sharing: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// DeleteNote takes a note of the instance away.
//
// The upstream backend carries the deletion out with the service that every
// deletion of a note goes through, so the watchers of the note hear that it
// is gone, and it leaves a deletion that found the note already taken away
// alone: the other instance sends the activity again when it does not hear
// the answer, and a retry of a deletion that found nothing must not fail the
// activity for good.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts (deleteNote)
func (a *inboxActions) DeleteNote(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	uri, err := activitypub.APID(activity["object"])
	if err != nil {
		return "", err
	}

	target, err := a.noteOf(ctx, uri)
	if err != nil {
		return "", err
	}
	if target == nil {
		return "message not found", nil
	}

	if target.UserID != actor.ID {
		return "投稿を削除しようとしているユーザーは投稿の作成者ではありません", nil
	}

	if a.notes == nil {
		return "", errors.New("federation: the service of the notes is missing")
	}

	// The deletion of a note of another instance is not quiet: the upstream
	// backend answers the quiet one to the service alone, and the inbox asks
	// for the deletion that the watchers of the note hear of too.
	//
	// Source: packages/backend/src/core/NoteDeleteService.ts
	if err := a.notes.Delete(ctx, target, false); err != nil {
		// The note that the instance was told to take away may have been
		// taken away by another activity of the same instance already.
		if errors.Is(err, note.ErrNoteGone) {
			return "skip: note already deleted", nil
		}
		return "", fmt.Errorf("federation: take the note away: %w", err)
	}

	return "ok: note deleted", nil
}

// DeleteActor takes an account of another instance away.
//
// The upstream backend marks the account as deleted and puts the work of the
// removal of it into the queue of the database, softly: an account of another
// instance that is taken away for good comes back when its instance talks to
// this one again, so only the mark and the relations go. The port takes the
// relations away in the same call, because the work of the queue of the
// database of the port carries the notes, the files and the pages of the
// account with it, which an account of another instance keeps.
//
// The activity answers whatever the instance did: an account that is gone
// already tells the other instance nothing it would act on, and a failure
// here would make the other instance send the deletion again for good.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts (deleteActor),
// packages/backend/src/queue/processors/DeleteAccountProcessorService.ts
func (a *inboxActions) DeleteActor(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	uri, err := activitypub.APID(activity["object"])
	if err != nil {
		return "", err
	}

	if actor.URI != uri {
		return fmt.Sprintf("skip: delete actor %s !== %s", actor.URI, uri), nil
	}

	if a.pool == nil {
		return "", errors.New("federation: the database of the instance is missing")
	}

	// The mark of the deletion is the guard of the work: the account that is
	// marked already is left alone, the way the upstream backend leaves the
	// update that touched no row alone.
	affected, err := a.queries().FederationRemoteUserMarkDeleted(ctx, actor.ID)
	if err != nil {
		return "", fmt.Errorf("federation: mark the account as deleted: %w", err)
	}
	if affected == 0 {
		return "skip: already deleted or actor not found", nil
	}

	// The relations of the account go with the mark: the rows of them name
	// the account in their denormalized columns of the hosts, so the rows of
	// both directions are found without reading the account again.
	//
	// Source: packages/backend/src/core/DeleteAccountService.ts
	if err := a.queries().FederationUserFollowingsDelete(ctx, actor.ID); err != nil {
		return "", fmt.Errorf("federation: take the followings of the account away: %w", err)
	}
	if err := a.queries().FederationUserFollowRequestsDelete(ctx, actor.ID); err != nil {
		return "", fmt.Errorf("federation: take the requests of the following of the account away: %w", err)
	}

	// The connections of the instance that cached the relations of the
	// account drop what they hold, the way the upstream backend tells them
	// with the event of the internal change.
	//
	// Source: packages/backend/src/core/GlobalEventService.ts
	stream.Default.Publish(stream.Event{
		Type: "internalEvent",
		Body: stream.InternalEvent{
			Type:       "remoteUserUpdated",
			FollowerID: actor.ID,
		},
	})

	return "ok: actor deleted", nil
}

// Update writes the changes of an account, of a note or of a question of
// another instance into the database of the instance.
//
// The upstream backend updates the account of the sender when the object is
// an account, and it asks the service of the questions of it to write the
// counts of the votes of a question when the object is a question, and it
// answers that the question was updated whatever the service read out of it:
// the counts of the votes of a question that the instance does not hold are
// of no account to the instance, and a failure of the reading of them must
// not retry the activity for good.
//
// The upstream backend answers an object of any other kind with the name of
// the kind and nothing else: the activity is of no account to the instance,
// and an error would retry it for good.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) Update(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject, object activitypub.IObject, resolver activitypub.Resolver) (string, error) {
	kind, _ := activitypub.APType(object)

	if kind == "Question" {
		if a.questions == nil {
			return "", errors.New("federation: the service of the questions of the other instances is missing")
		}

		uri, err := activitypub.APID(object)
		if err != nil {
			return "", err
		}
		target, err := a.noteOf(ctx, uri)
		if err != nil {
			return "", err
		}
		if target == nil {
			// The upstream backend writes the note of a question that the
			// instance does not hold yet, so that a question whose creation
			// was missed is still there when its votes change.
			return a.Create(ctx, actor, activity, object, resolver)
		}
		if actor != nil && target.UserID == actor.ID {
			// An edit of a question sends the whole document of the question
			// again, while the change of the counts of the votes sends the
			// same document with a moment that is not newer. Only the edit
			// changes the text and the choices of the question.
			if updatedAt, newer := newerUpdate(object, target); newer {
				if err := a.applyNoteUpdate(ctx, actor, target, object, resolver, updatedAt); err != nil {
					return "", err
				}
			}
		}

		// The upstream backend keeps the activity when the counts of the votes
		// cannot be read, and the port does the same: a question that the
		// instance does not hold is a question whose counts it may read
		// later, and a failure of the reading of them is not a failure of the
		// activity of it.
		//
		// Source: packages/backend/src/core/activitypub/ApInboxService.ts
		if _, err := a.questions.UpdateQuestion(ctx, object, actor, resolver, a.pollStore); err != nil {
			slog.Error("federation: the counts of the votes of a question could not be written", "error", err)
		}
		return "ok: Question updated", nil
	}

	if activitypub.IsPost(object) {
		return a.updateNote(ctx, actor, activity, object, resolver)
	}

	// An account of another instance that changed its profile, its avatar or
	// its key tells the instances that follow it with the activity of the
	// change, and the instance writes the document of it down again.
	//
	// Source: packages/backend/src/core/activitypub/ApInboxService.ts:795
	if activitypub.IsActor(object) {
		if a.apPerson == nil {
			return "", errors.New("federation: the service of the accounts of the other instances is missing")
		}
		if actor == nil {
			return "skip: invalid actor", nil
		}

		if _, err := a.apPerson.UpdatePerson(ctx, actor.URI, resolver, object); err != nil {
			return "", fmt.Errorf("federation: write the change of the account: %w", err)
		}

		return "ok: Person updated", nil
	}

	return fmt.Sprintf("skip: Unknown type: %s", kind), nil
}

// updateNote writes the change of a note of another instance down.
//
// The port carries out the change of a note, which is the change that the
// editing of a note of another instance makes.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) updateNote(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject, object activitypub.IObject, resolver activitypub.Resolver) (string, error) {
	if actor == nil {
		return "", errors.New("federation: the account of the activity is missing")
	}

	uri, err := activitypub.APID(object)
	if err != nil {
		return "", err
	}

	target, err := a.noteOf(ctx, uri)
	if err != nil {
		return "", err
	}
	if target == nil {
		// The upstream backend writes the note of an edit that the instance
		// does not hold yet, because the creation of the note may have been
		// missed while the edit arrived.
		return a.Create(ctx, actor, activity, object, resolver)
	}
	if target.UserID != actor.ID {
		return "skip", nil
	}

	updatedAt, hasUpdated := updatedMomentOf(object)
	if hasUpdated && target.UpdatedAt.Valid && !updatedAt.After(target.UpdatedAt.Time) {
		// The instance may hear of one change of a note more than once,
		// because the other instance sends the activity again when it does
		// not hear the answer, and the changes of a note that was changed
		// twice may arrive out of their order. A change that is not newer
		// than the one the row holds already must not take it back.
		return "skip: edit already applied", nil
	}
	if !hasUpdated {
		updatedAt = time.Now()
	}

	if err := a.applyNoteUpdate(ctx, actor, target, object, resolver, updatedAt); err != nil {
		return "", err
	}

	return "ok: Note updated", nil
}

// updatedMomentOf reads the moment of the change of the document of a note.
func updatedMomentOf(object activitypub.IObject) (time.Time, bool) {
	raw, ok := object["updated"].(string)
	if !ok || raw == "" {
		return time.Time{}, false
	}
	moment, ok := activitypub.ParseAPTime(raw)
	if !ok {
		return time.Time{}, false
	}
	return moment, true
}

// newerUpdate reports whether the document of a note was changed after the
// moment the row holds, and answers with the moment of the change.
func newerUpdate(object activitypub.IObject, target *sqlc.Note) (time.Time, bool) {
	updatedAt, ok := updatedMomentOf(object)
	if !ok {
		return time.Time{}, false
	}
	if target.UpdatedAt.Valid && !updatedAt.After(target.UpdatedAt.Time) {
		return time.Time{}, false
	}
	return updatedAt, true
}

// applyNoteUpdate writes the edit of a note of another instance down.
func (a *inboxActions) applyNoteUpdate(ctx context.Context, actor *activitypub.RemoteAccount, target *sqlc.Note, object activitypub.IObject, resolver activitypub.Resolver, updatedAt time.Time) error {
	if a.apNotes == nil {
		return errors.New("federation: the service of the notes of the other instances is missing")
	}
	if a.notes == nil {
		return errors.New("federation: the service of the notes is missing")
	}

	remote, err := a.apNotes.ReadNoteUpdate(ctx, object, remoteNoteURI(target), actor, resolver)
	if err != nil {
		return fmt.Errorf("federation: read the change of the note: %w", err)
	}

	mentioned, err := json.Marshal(remote.MentionedRemoteUsers)
	if err != nil {
		return fmt.Errorf("federation: write the mentioned accounts of the changed note: %w", err)
	}

	var poll *note.PollOptions
	if remote.Poll != nil {
		poll = &note.PollOptions{
			Choices:   remote.Poll.Choices,
			Multiple:  remote.Poll.Multiple,
			ExpiresAt: remote.Poll.ExpiresAt,
		}
	}

	if err := a.notes.ApplyRemoteEdit(ctx, target, note.RemoteEditOptions{
		Text:                 remote.Text,
		CW:                   remote.CW,
		FileIDs:              remote.FileIDs,
		AttachedFileTypes:    remote.AttachedFileTypes,
		Mentions:             remote.Mentions,
		Emojis:               remote.Emojis,
		Tags:                 remote.Tags,
		MentionedRemoteUsers: mentioned,
		Poll:                 poll,
		UpdatedAt:            updatedAt,
	}); err != nil {
		return fmt.Errorf("federation: write the change of the note: %w", err)
	}

	return nil
}

// remoteNoteURI returns the address of a note of another instance as the
// database holds it.
func remoteNoteURI(n *sqlc.Note) string {
	if n != nil && n.URI != nil {
		return *n.URI
	}
	return ""
}

// Add adds a note of another instance to the collection of the featured notes
// of the account of it.
//
// The upstream backend refuses the activity of an account other than the one
// that sent it, and it knows the collection of the featured notes of the
// account alone: any other target is answered with the name of it and nothing
// is done.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) Add(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject, resolver activitypub.Resolver) (string, error) {
	return a.changePinned(ctx, actor, activity, resolver, true)
}

// Remove takes a note of another instance out of the collection of the
// featured notes of the account of it.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) Remove(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject, resolver activitypub.Resolver) (string, error) {
	return a.changePinned(ctx, actor, activity, resolver, false)
}

// changePinned writes the pinning of a note of another instance, or the end of
// it, down.
//
// The note is resolved first, because the pinning of a note names the note by
// its address, and the instance keeps the notes of the other instances by the
// address that their instance gave them.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) changePinned(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject, resolver activitypub.Resolver, added bool) (string, error) {
	if actor == nil {
		return "invalid actor", nil
	}

	// The upstream backend refuses an activity that is not in the name of the
	// account that sent it.
	if uri, _ := activitypub.APID(activity["actor"]); uri != actor.URI {
		return "invalid actor", nil
	}

	target, _ := activity["target"].(string)
	if target == "" {
		return "target is null", nil
	}

	// The upstream backend knows the collection of the featured notes of the
	// account alone, and it answers every other target with the name of it.
	if actor.Featured == nil || *actor.Featured != target {
		return fmt.Sprintf("unknown target: %s", target), nil
	}

	account, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}
	if account == nil {
		return "skip: actor not found", nil
	}

	if a.apNotes == nil {
		return "", errors.New("federation: the service of the notes of the other instances is missing")
	}
	if a.accounts == nil {
		return "", errors.New("federation: the service of the accounts is missing")
	}

	remote, err := a.apNotes.ResolveNote(ctx, activity["object"], resolver, nil)
	if err != nil {
		return "", fmt.Errorf("federation: read the note of the featured collection: %w", err)
	}
	if remote == nil || remote.URI == "" {
		return "note not found", nil
	}

	note, err := a.noteOf(ctx, remote.URI)
	if err != nil {
		return "", err
	}
	if note == nil {
		return "note not found", nil
	}

	if added {
		if err := a.accounts.Pin(ctx, account, note.ID); err != nil {
			return "", fmt.Errorf("federation: pin the note of the featured collection: %w", err)
		}
		return activitypub.AnswerOK, nil
	}

	if err := a.accounts.Unpin(ctx, account, note.ID); err != nil {
		return "", fmt.Errorf("federation: unpin the note of the featured collection: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// Move moves an account of another instance to another account.
//
// The upstream backend fetches the account of the sender again, because the
// document of the account holds the address of the account that it moved to,
// and it answers with a skip whatever the fetch read: the service of the
// accounts answers nothing, and the job of the inbox has nothing left to do
// once the account is read again.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:809
func (a *inboxActions) Move(ctx context.Context, actor *activitypub.RemoteAccount, _ activitypub.IObject, _ string, resolver activitypub.Resolver) (string, error) {
	if actor == nil {
		return "skip: invalid actor", nil
	}

	if a.apPerson == nil {
		return "", errors.New("federation: the service of the accounts of the other instances is missing")
	}

	if _, err := a.apPerson.UpdatePerson(ctx, actor.URI, resolver, nil); err != nil {
		return "", fmt.Errorf("federation: read the account that moved: %w", err)
	}

	return "skip: nothing to do", nil
}

// Block blocks an account of the instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) Block(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	blockee, err := a.localUserOf(ctx, activity["object"])
	if err != nil {
		return "", err
	}
	if blockee == nil {
		return "skip: blockee not found", nil
	}

	me, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.blocks == nil {
		return "", errors.New("federation: the service of the blocks is missing")
	}

	if err := a.blocks.Block(ctx, me, blockee); err != nil {
		return "", fmt.Errorf("federation: block the account: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// Flag reports an account of the instance.
//
// The upstream backend reports the first account of the instance that the
// activity names, and it keeps the rest of the addresses in the comment of
// the report.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *inboxActions) Flag(ctx context.Context, actor *activitypub.RemoteAccount, activity activitypub.IObject) (string, error) {
	uris, err := activitypub.APIDs(activity["object"])
	if err != nil {
		return "", err
	}

	var target *sqlc.User
	for _, uri := range uris {
		if !strings.HasPrefix(uri, a.instanceURL+"/users/") {
			continue
		}
		id := strings.TrimPrefix(uri, a.instanceURL+"/users/")
		target, err = a.localUserByID(ctx, id)
		if err != nil {
			return "", err
		}
		if target != nil {
			break
		}
	}

	if target == nil {
		return "skip", nil
	}

	reporter, err := a.userOf(ctx, actor)
	if err != nil {
		return "", err
	}

	if a.users == nil {
		return "", errors.New("federation: the service of the accounts is missing")
	}

	comment := fmt.Sprintf("%s\n%s", activity["content"], strings.Join(uris, "\n"))

	if _, err := a.users.ReportAbuse(ctx, reporter, target, comment); err != nil {
		return "", fmt.Errorf("federation: report the account: %w", err)
	}

	return activitypub.AnswerOK, nil
}

// userOf returns the account of another instance that the account of the
// activity stands for.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (a *inboxActions) userOf(ctx context.Context, actor *activitypub.RemoteAccount) (*sqlc.User, error) {
	if actor == nil {
		return nil, errors.New("federation: the account of the activity is missing")
	}

	return a.remoteUserByID(ctx, actor.ID)
}

// localUserOf returns the account of the instance that the address names.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (a *inboxActions) localUserOf(ctx context.Context, value activitypub.APObject) (*sqlc.User, error) {
	address, err := activitypub.APID(value)
	if err != nil {
		return nil, err
	}

	if !strings.HasPrefix(address, a.instanceURL+"/users/") {
		return nil, nil
	}

	id := strings.TrimPrefix(address, a.instanceURL+"/users/")

	return a.localUserByID(ctx, id)
}

// localUserByID returns the account of the instance with the identifier.
func (a *inboxActions) localUserByID(ctx context.Context, id string) (*sqlc.User, error) {
	if a.accounts == nil {
		return nil, errors.New("federation: the service of the accounts is missing")
	}

	user, err := a.accounts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user == nil || !user.IsLocal() {
		return nil, nil
	}

	return user, nil
}

// remoteUserByID returns the account of another instance with the
// identifier.
func (a *inboxActions) remoteUserByID(ctx context.Context, id string) (*sqlc.User, error) {
	if a.accounts == nil {
		return nil, errors.New("federation: the service of the accounts is missing")
	}

	user, err := a.accounts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user == nil || user.IsLocal() {
		return nil, nil
	}

	return user, nil
}

// noteOf returns the note of the instance that the address names.
//
// The address of a note of the instance names the page of it, and the note is
// read out of the database of the instance by the identifier of it: an
// announce of a note of the instance names the note by its page, and a lookup
// by the address alone would find nothing, because the note of the instance
// holds no address in the column `uri` of it.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts (getNoteFromApId)
func (a *inboxActions) noteOf(ctx context.Context, uri string) (*sqlc.Note, error) {
	if a.pool == nil {
		return nil, errors.New("federation: the database of the instance is missing")
	}

	// The address of a note of the instance holds the identifier of its row
	// behind the part `notes` of the path of it.
	//
	// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts (parseUri)
	if prefix := a.instanceURL + "/notes/"; strings.HasPrefix(uri, prefix) {
		if id := strings.TrimPrefix(uri, prefix); id != "" && !strings.Contains(id, "/") {
			note, err := a.queries().NoteOfID(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, fmt.Errorf("federation: look up the note: %w", err)
			}

			return &note, nil
		}
	}

	note, err := a.queries().FederationNoteOfURI(ctx, &uri)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the note: %w", err)
	}

	return &note, nil
}

// resolveNote returns the note that the document or the address of a note of
// another instance names, and it writes the note into the database of the
// instance when the instance does not hold it yet.
//
// The upstream backend reads the note that a note of another instance answers
// and the note that it shares this way, so that a conversation that reaches
// the instance in the middle of itself is not cut off at its first note.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts (resolveNote)
func (a *inboxActions) resolveNote(ctx context.Context, value activitypub.APObject, uri string, resolver activitypub.Resolver) (*sqlc.Note, error) {
	if exist, err := a.noteOf(ctx, uri); err != nil {
		return nil, err
	} else if exist != nil {
		return exist, nil
	}

	// The note of the instance is never fetched: the instance holds it or it
	// does not, and an address that names a note of the instance that is gone
	// names a note that is gone.
	if a.instanceURL != "" && strings.HasPrefix(uri, a.instanceURL+"/notes/") {
		return nil, nil
	}

	if a.apNotes == nil {
		return nil, errors.New("federation: the service of the notes of the other instances is missing")
	}

	remote, err := a.apNotes.ResolveNote(ctx, value, resolver, nil)
	if err != nil {
		return nil, err
	}
	if remote == nil {
		return nil, nil
	}

	return a.noteOf(ctx, remote.URI)
}
