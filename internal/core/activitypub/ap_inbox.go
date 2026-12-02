/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The kinds of the activities that the inbox of the instance dispatches.
//
// The upstream backend writes one method for every kind of the activity that
// it receives, and it tells them apart by the kind of the activity.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
const (
	// ActivityCreate is the activity that carries a new object.
	ActivityCreate = "Create"

	// ActivityDelete is the activity that takes an object away.
	ActivityDelete = "Delete"

	// ActivityUpdate is the activity that changes an object.
	ActivityUpdate = "Update"

	// ActivityFollow is the activity that asks to follow an account.
	ActivityFollow = "Follow"

	// ActivityAccept is the activity that accepts an activity.
	ActivityAccept = "Accept"

	// ActivityReject is the activity that refuses an activity.
	ActivityReject = "Reject"

	// ActivityAdd is the activity that adds an object to a collection.
	ActivityAdd = "Add"

	// ActivityRemove is the activity that takes an object out of a
	// collection.
	ActivityRemove = "Remove"

	// ActivityAnnounce is the activity that shares an object.
	ActivityAnnounce = "Announce"

	// ActivityLike is the activity that likes an object.
	ActivityLike = "Like"

	// ActivityUndo is the activity that takes an activity back.
	ActivityUndo = "Undo"

	// ActivityBlock is the activity that blocks an account.
	ActivityBlock = "Block"

	// ActivityFlag is the activity that reports an object.
	ActivityFlag = "Flag"

	// ActivityMove is the activity that moves an account to another one.
	ActivityMove = "Move"
)

// The answers of the inbox of the instance.
//
// The upstream backend answers with a text that tells what it did with the
// activity, and the port keeps the texts of it, so that a reader of the
// answers of the inbox of the upstream backend may read the answers of the
// inbox of the port.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
const (
	// AnswerOK is the answer of an activity that the instance carried out.
	AnswerOK = "ok"

	// AnswerSkipped is the answer of an activity that the instance left
	// alone.
	AnswerSkipped = "skip"
)

// InboxActions are the things that the inbox of the instance does with the
// activities that it receives.
//
// The upstream backend asks the services of the instance for them, and the
// port asks the caller for them, because the services of the upstream
// backend reach into the database of the instance in a way that the port does
// not.
//
// The port declares them as one interface, because the upstream backend
// holds them in a dozen services, and the port asks the caller for the
// whole of them at once, so that the caller may fill them in with the
// services of the instance that it holds.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
type InboxActions interface {
	// Follow accepts the request of an account of another instance to
	// follow an account of the instance.
	Follow(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// Like likes a note of the instance.
	Like(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// UndoLike takes the liking of a note of the instance back.
	UndoLike(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// UndoFollow takes the request of an account of another instance to
	// follow an account of the instance back.
	UndoFollow(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// UndoBlock takes the blocking of an account of the instance back.
	UndoBlock(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// UndoAnnounce takes the sharing of a note of the instance back.
	UndoAnnounce(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// UndoAccept takes the acceptance of the request of an account of the
	// instance to follow an account of another instance back.
	UndoAccept(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// AcceptFollow accepts the request of an account of the instance to
	// follow an account of another instance.
	AcceptFollow(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// RejectFollow refuses the request of an account of the instance to
	// follow an account of another instance.
	RejectFollow(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// Create writes the note of a new object into the database of the
	// instance.
	Create(ctx context.Context, actor *RemoteAccount, activity IObject, object IObject, resolver Resolver) (string, error)

	// Announce shares a note of another instance with the accounts of the
	// instance.
	Announce(ctx context.Context, actor *RemoteAccount, activity IObject, target IObject, resolver Resolver) (string, error)

	// Delete takes a note of the instance away.
	DeleteNote(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// DeleteActor takes an account of the instance away.
	DeleteActor(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// Update writes the changes of an account or of a question of another
	// instance into the database of the instance.
	Update(ctx context.Context, actor *RemoteAccount, activity IObject, object IObject, resolver Resolver) (string, error)

	// Add adds a note of another instance to the collection of the featured
	// notes of the account of it.
	Add(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error)

	// Remove takes a note of another instance out of the collection of the
	// featured notes of the account of it.
	Remove(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error)

	// Block blocks an account of the instance.
	Block(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// Flag reports an account or a note of the instance.
	Flag(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error)

	// Move moves an account of another instance to another account.
	Move(ctx context.Context, actor *RemoteAccount, activity IObject, target string, resolver Resolver) (string, error)
}

// InboxService dispatches the activities that the instance receives.
//
// The upstream backend dispatches them with the service `ApInboxService`,
// which reads the kind of the activity and hands it to the method of that
// kind.
//
// The port declares the things that the upstream backend does with the
// activities as interfaces, because the upstream backend holds them in a
// dozen services, and the port asks the caller for them.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
type InboxService struct {
	// InstanceURL is the address of the instance of the port.
	InstanceURL string

	// Host is the name of the host of the instance of the port.
	Host string

	// Resolver reads the documents of the federation out of the instances of
	// the other networks.
	Resolver Resolver

	// Accounts reads the accounts of the other instances out of the
	// database of the instance.
	Accounts AccountStore

	// Notes reads the notes of the other instances out of the database of
	// the instance.
	Notes NoteStore

	// Persons reads the accounts of the other instances out of the documents
	// of them.
	Persons PersonResolver

	// Audience computes the audience of a note of another instance.
	Audience AudienceParser

	// Actions does the things that the instance does with the activities
	// that it receives.
	Actions InboxActions

	// Logger writes the notices of the federation.
	Logger *Logger
}

// PerformActivity carries out an activity of the federation.
//
// The upstream backend reads a collection of the activities as a collection
// of them, and it carries out every activity of it apart, and it refuses a
// collection that holds more activities than the limit of the resolution,
// because the resolution of it would never end.
//
// The upstream backend answers with the answers of the activities that it
// carried out, joined with the mark of the line, and it answers with nothing
// when every activity of it was carried out.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) PerformActivity(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	// The upstream backend commits the counter of the activities that it
	// receives before it carries the activity out, and the port commits it
	// here, so that the chart of the requests holds every activity that the
	// instance accepted, whatever the work of it made of it.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
	commitApRequestReceived(ctx)

	// The upstream backend refuses an activity that names no identifier, and
	// it refuses one whose identifier lies on another host than the account
	// that sent it, because an account of another instance may not speak in
	// the name of an activity of yet another instance: the identifier of the
	// activity is what the instance tells the activities of the federation
	// apart by, and an identifier of a host that the signer does not hold
	// would name an activity of that host.
	//
	// The check holds for the collections of the activities too: the items of
	// a collection are checked apart, and the collection itself is an
	// activity of the account that sent it.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
	identifier, ok := activity["id"].(string)
	if !ok || identifier == "" {
		return "skip: activity id is not a string", nil
	}
	if s.hostOf(identifier) != s.hostOf(actor.URI) {
		return fmt.Sprintf("skip: signerHost(%s) !== activity.id host(%s)", s.hostOf(actor.URI), s.hostOf(identifier)), nil
	}

	if IsCollectionOrOrderedCollection(activity) {
		return s.performCollection(ctx, actor, activity, resolver)
	}

	return s.PerformOneActivity(ctx, actor, activity, resolver)
}

// performCollection carries out the activities of a collection of them.
//
// The upstream backend resolves every activity of the collection first, and
// it refuses the ones whose identifier lies on another host than the account
// that sent the collection, because an account of the other networks may not
// send an activity in the name of another one.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) performCollection(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "skip: the reader of the documents of the federation is missing", nil
	}

	items := collectionItems(activity)
	if len(items) >= ResolverRecursionLimit {
		return "", newAPError("skipping activity: collection would surpass recursion limit: %s", actor.Host)
	}

	results := []string{}

	for _, item := range items {
		resolved, err := resolver.Resolve(ctx, item)
		if err != nil {
			s.logError("the activity of the collection could not be resolved", err)
			continue
		}

		identifier, ok := resolved["id"].(string)
		if !ok || identifier == "" {
			s.logDebug("skipping activity: activity id is null")
			continue
		}

		if s.hostOf(identifier) != s.hostOf(actor.URI) {
			s.logDebug("skipping activity: activity id is mismatching")
			continue
		}

		reason, err := s.PerformOneActivity(ctx, actor, resolved, resolver)
		if err != nil {
			s.logError("the activity of the collection could not be carried out", err)
			continue
		}

		if reason != "" && !strings.HasPrefix(reason, AnswerOK) {
			results = append(results, fmt.Sprintf("%s: %s", identifier, reason))
		}
	}

	if len(results) == 0 {
		return "", nil
	}

	return strings.Join(results, "\n"), nil
}

// DecodeActivity reads the activity of a post to the inbox of the instance.
//
// The upstream backend reads the body of the post with the parser of the
// JSON of the runtime of Node, and it refuses a body that is not an object
// of the JSON.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func DecodeActivity(body []byte) (IObject, error) {
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, fmt.Errorf("activitypub: read the activity: %w", err)
	}

	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("activitypub: the activity is not an object of the JSON")
	}

	return object, nil
}

// ActivityActor returns the account that sent the activity.
//
// The upstream backend refuses an activity that holds no actor, because an
// activity without an actor can never be told apart from another one.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func ActivityActor(activity IObject) (string, error) {
	actor, found := activity["actor"]
	if !found || actor == nil {
		return "", errors.New("activitypub: the activity holds no actor")
	}

	address, err := APID(actor)
	if err != nil {
		return "", err
	}
	if address == "" {
		return "", errors.New("activitypub: the activity holds no actor")
	}

	return address, nil
}

// ActivityObject returns the object of the activity.
//
// The upstream backend reads the object of the activity out of it, and the
// object is either the identifier of it or the document of it.
//
// Source: packages/backend/src/core/activitypub/type.ts
func ActivityObject(activity IObject) (APObject, error) {
	object, found := activity["object"]
	if !found || object == nil {
		return nil, ErrCannotDetermineID
	}
	return object, nil
}

// Dispatch returns the way that the activity of the federation takes.
//
// The upstream backend tells the ways of the activities apart by the kind of
// the activity, in the method `performOneActivity` of the service
// `ApInboxService`, and it hands the activity to the method of that kind.
//
// The port tells them apart the same way, and it answers with the kind of the
// activity, so that a caller of the port may tell the ways of the activities
// apart without carrying them out.
//
// An activity of an account that is suspended takes no way, because the
// upstream backend ignores the activities of a suspended account, and it
// checks that before it looks at the kind of the activity.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) Dispatch(actor *RemoteAccount, activity IObject) string {
	if actor != nil && actor.IsSuspended {
		return "suspended"
	}

	kind, _ := APType(activity)
	if kind == "" {
		return ActivityCreate
	}

	switch kind {
	case ActivityCreate, ActivityDelete, ActivityUpdate, ActivityFollow,
		ActivityAccept, ActivityReject, ActivityAdd, ActivityRemove,
		ActivityAnnounce, ActivityUndo, ActivityBlock,
		ActivityFlag, ActivityMove:
		return kind
	default:
		// The liking of a note travels under the kinds of the liking: the
		// Like of the vocabulary of Misskey, and the EmojiReaction and the
		// EmojiReact of the instances that speak Pleroma.
		//
		// Source: packages/backend/src/core/activitypub/type.ts (isLike)
		if IsLike(activity) {
			return ActivityLike
		}
		return ""
	}
}

// DispatchCollection returns the way that a collection of the activities of
// the federation takes.
//
// The upstream backend carries out the activities of a collection of them one
// after the other, and it refuses a collection that holds more activities than
// the limit of the resolution.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) DispatchCollection(activity IObject) string {
	if IsCollectionOrOrderedCollection(activity) {
		return "collection"
	}
	return ""
}

// PerformOneActivity carries out one activity of the federation.
//
// The upstream backend hands the activity to the method of its kind, and it
// answers with the answer of that method.
//
// The upstream backend ignores the activity of a suspended account, because
// the instance does not take the activities of a suspended account in.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) PerformOneActivity(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	if actor == nil {
		return "", newAPError("the account that sent the activity is missing")
	}
	if actor.IsSuspended {
		return "", nil
	}

	kind, _ := APType(activity)
	if kind == "" {
		kind = ActivityCreate
	}

	switch kind {
	case ActivityCreate:
		return s.create(ctx, actor, activity, resolver)
	case ActivityDelete:
		return s.delete(ctx, actor, activity)
	case ActivityUpdate:
		return s.update(ctx, actor, activity, resolver)
	case ActivityFollow:
		return s.follow(ctx, actor, activity)
	case ActivityAccept:
		return s.accept(ctx, actor, activity, resolver)
	case ActivityReject:
		return s.reject(ctx, actor, activity, resolver)
	case ActivityAdd:
		return s.add(ctx, actor, activity, resolver)
	case ActivityRemove:
		return s.remove(ctx, actor, activity, resolver)
	case ActivityAnnounce:
		return s.announce(ctx, actor, activity, resolver)
	case ActivityUndo:
		return s.undo(ctx, actor, activity, resolver)
	case ActivityBlock:
		return s.block(ctx, actor, activity)
	case ActivityFlag:
		return s.flag(ctx, actor, activity)
	case ActivityMove:
		return s.move(ctx, actor, activity, resolver)
	default:
		// The liking of a note travels under the kinds of the liking: the
		// Like of the vocabulary of Misskey, and the EmojiReaction and the
		// EmojiReact of the instances that speak Pleroma.
		//
		// Source: packages/backend/src/core/activitypub/type.ts (isLike)
		if IsLike(activity) {
			return s.like(ctx, actor, activity)
		}
		return fmt.Sprintf("unrecognized activity type: %s", kind), nil
	}
}

// follow accepts the request of an account of another instance to follow an
// account of the instance.
//
// The upstream backend looks the account that is followed up out of the
// database of the instance, and it ignores the request when the account is
// not one of the instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) follow(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error) {
	followee, err := s.userOf(ctx, activity["object"])
	if err != nil {
		return "", err
	}
	if followee == nil {
		return "skip: followee not found", nil
	}
	if followee.Host != "" {
		return "skip: フォローしようとしているユーザーはローカルユーザーではありません", nil
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}

	return s.Actions.Follow(ctx, actor, activity)
}

// like likes a note of the instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) like(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error) {
	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}
	return s.Actions.Like(ctx, actor, activity)
}

// accept accepts an activity of another instance.
//
// The upstream backend resolves the object of the activity, and it accepts
// only the request of an account of the instance to follow an account of
// another instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) accept(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	s.logInfo("Accept: " + identifierOf(activity))

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "skip: the reader of the documents of the federation is missing", nil
	}

	object, err := resolver.Resolve(ctx, activity["object"])
	if err != nil {
		s.logError("Resolution failed", err)
		return "", err
	}

	if IsActivityOfKind(object, ActivityFollow) {
		if s.Actions == nil {
			return "", newAPError("the actions of the inbox are missing")
		}
		return s.Actions.AcceptFollow(ctx, actor, object)
	}

	kind, _ := APType(object)
	return fmt.Sprintf("skip: Unknown Accept type: %s", kind), nil
}

// reject refuses an activity of another instance.
//
// The upstream backend resolves the object of the activity, and it refuses
// only the request of an account of the instance to follow an account of
// another instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) reject(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	s.logInfo("Reject: " + identifierOf(activity))

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "skip: the reader of the documents of the federation is missing", nil
	}

	object, err := resolver.Resolve(ctx, activity["object"])
	if err != nil {
		s.logError("Resolution failed", err)
		return "", err
	}

	if IsActivityOfKind(object, ActivityFollow) {
		if s.Actions == nil {
			return "", newAPError("the actions of the inbox are missing")
		}
		return s.Actions.RejectFollow(ctx, actor, object)
	}

	kind, _ := APType(object)
	return fmt.Sprintf("skip: Unknown Reject type: %s", kind), nil
}

// add adds a note of another instance to the collection of the featured notes
// of the account of it.
//
// The upstream backend refuses the activity when the account that sent it is
// not the account that the activity is in the name of.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) add(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	if actor.URI != identifierOf(activity["actor"]) {
		return "invalid actor", nil
	}
	if activity["target"] == nil {
		return "target is null", nil
	}

	target, _ := APHrefNullable(activity["target"])
	if target != actor.FeaturedValue() {
		return fmt.Sprintf("unknown target: %s", target), nil
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}
	return s.Actions.Add(ctx, actor, activity, resolver)
}

// remove takes a note of another instance out of the collection of the
// featured notes of the account of it.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) remove(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	if actor.URI != identifierOf(activity["actor"]) {
		return "invalid actor", nil
	}
	if activity["target"] == nil {
		return "target is null", nil
	}

	target, _ := APHrefNullable(activity["target"])
	if target != actor.FeaturedValue() {
		return fmt.Sprintf("unknown target: %s", target), nil
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}
	return s.Actions.Remove(ctx, actor, activity, resolver)
}

// announce shares a note of another instance with the accounts of the
// instance.
//
// The upstream backend resolves the object of the activity, and it shares
// only the notes.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) announce(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	s.logInfo("Announce: " + identifierOf(activity))

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "skip: the reader of the documents of the federation is missing", nil
	}

	if activity["object"] == nil {
		return "skip: activity has no object property", nil
	}

	// The upstream backend refuses the sharing of a document that is protected
	// with the bearers of the activity, because it cannot read it.
	target := identifierOf(activity["object"])
	if strings.HasPrefix(target, "bear:") {
		return "skip: bearcaps url not supported.", nil
	}

	resolved, err := resolver.Resolve(ctx, activity["object"])
	if err != nil {
		s.logError("Resolution failed", err)
		return "", err
	}

	if IsPost(resolved) {
		if s.Actions == nil {
			return "", newAPError("the actions of the inbox are missing")
		}
		return s.Actions.Announce(ctx, actor, activity, resolved, resolver)
	}

	kind, _ := APType(resolved)
	return fmt.Sprintf("skip: unknown object type %s", kind), nil
}

// block blocks an account of the instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) block(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error) {
	blockee, err := s.userOf(ctx, activity["object"])
	if err != nil {
		return "", err
	}
	if blockee == nil {
		return "skip: blockee not found", nil
	}
	if blockee.Host != "" {
		return "skip: ブロックしようとしているユーザーはローカルユーザーではありません", nil
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}
	return s.Actions.Block(ctx, actor, activity)
}

// create writes the note of a new object into the database of the instance.
//
// The upstream backend copies the audience of the activity into the audience
// of the object of it, because the instances of the other networks write the
// audience of the note in either of the two.
//
// The upstream backend writes the account that sent the activity into the
// author of the object of it, when the object holds none.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) create(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	s.logInfo("Create: " + identifierOf(activity))

	if activity["object"] == nil {
		return "skip: activity has no object property", nil
	}

	// The upstream backend refuses the object that is protected with the
	// bearers of the activity, because it cannot read it.
	if strings.HasPrefix(identifierOf(activity["object"]), "bear:") {
		return "skip: bearcaps url not supported.", nil
	}

	target, isObject := activity["object"].(map[string]any)
	if isObject {
		to := uniqueStrings(append(append([]string{}, idsOf(activity["to"])...), idsOf(target["to"])...))
		cc := uniqueStrings(append(append([]string{}, idsOf(activity["cc"])...), idsOf(target["cc"])...))

		// The audience is written back as the list of the values of a
		// document, which is the list that the upstream backend holds: a
		// list of the texts of the language is a list that the readers of
		// the other fields of the document do not read.
		activity["to"] = toArrayAP(to)
		activity["cc"] = toArrayAP(cc)
		target["to"] = activity["to"]
		target["cc"] = activity["cc"]

		if target["attributedTo"] == nil {
			target["attributedTo"] = activity["actor"]
		}
	}

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "skip: the reader of the documents of the federation is missing", nil
	}

	object, err := resolver.Resolve(ctx, activity["object"])
	if err != nil {
		s.logError("Resolution failed", err)
		return "", err
	}

	if !IsPost(object) {
		kind, _ := APType(object)
		return fmt.Sprintf("Unknown type: %s", kind), nil
	}

	// The upstream backend refuses the note whose author is not the account
	// that sent the activity, because an account of the other networks may
	// not write a note in the name of another one.
	if attributed, ok := object["attributedTo"].(string); !ok || attributed != actor.URI {
		return "skip: actor.uri !== note.attributedTo", nil
	}

	// The upstream backend refuses the note whose identifier lies on another
	// host than the account that sent the activity.
	identifier, ok := object["id"].(string)
	if !ok {
		return "skip: note.id is not a string", nil
	}
	if s.hostOf(identifier) != s.hostOf(actor.URI) {
		return "skip: host in actor.uri !== note.id", nil
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}
	return s.Actions.Create(ctx, actor, activity, object, resolver)
}

// delete takes a note or an account of the instance away.
//
// The upstream backend reads the kind of the object of the activity out of
// the activity itself, and it falls back to the account of the sender when
// the activity takes the account away.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) delete(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error) {
	if actor.URI != identifierOf(activity["actor"]) {
		return "invalid actor", nil
	}

	formerType := ""
	named := false
	switch typed := activity["object"].(type) {
	case string:
		// The kind of the object is not known, but the object is gone
		// anyway, so the port does not fetch it.
	case map[string]any:
		if IsTombstone(typed) {
			formerType, named = formerTypeOf(typed["formerType"])
		} else {
			formerType, named = formerTypeOf(typed["type"])
		}
	}

	// The upstream backend reads the address of the object of the activity
	// with the helper `getApId`, and the reading of an object that holds
	// no identifier of its own fails the activity before the port takes
	// anything away.
	uri, err := APID(activity["object"])
	if err != nil {
		return "", err
	}

	// The activity that takes an account away and that the account itself
	// sent is about that account.
	if !named && actor.URI == uri {
		formerType = "Person"
		named = true
	}

	// The activity that takes something else away is about a note.
	if !named {
		formerType = "Note"
	}

	if contains(ValidPost, formerType) {
		if s.Actions == nil {
			return "", newAPError("the actions of the inbox are missing")
		}
		return s.Actions.DeleteNote(ctx, actor, activity)
	}

	if contains(ValidActor, formerType) {
		if s.Actions == nil {
			return "", newAPError("the actions of the inbox are missing")
		}
		return s.Actions.DeleteActor(ctx, actor, activity)
	}

	return fmt.Sprintf("Unknown type %s", formerType), nil
}

// flag reports an account or a note of the instance.
//
// The upstream backend reads the accounts of the instance out of the
// addresses that the activity names, and it reports the first of them, and
// it keeps the rest of them in the comment of the report.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) flag(ctx context.Context, actor *RemoteAccount, activity IObject) (string, error) {
	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}
	return s.Actions.Flag(ctx, actor, activity)
}

// undo takes an activity of the federation back.
//
// The upstream backend resolves the object of the activity, and it takes back
// only the activities that it knows: the request of an account to follow
// another one, the blocking of an account, the liking of a note, the sharing
// of a note, and the acceptance of a request.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) undo(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	if actor.URI != identifierOf(activity["actor"]) {
		return "invalid actor", nil
	}

	s.logInfo("Undo: " + identifierOf(activity))

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "skip: the reader of the documents of the federation is missing", nil
	}

	object, err := resolver.Resolve(ctx, activity["object"])
	if err != nil {
		s.logError("Resolution failed", err)
		return "", err
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}

	switch {
	case IsActivityOfKind(object, ActivityFollow):
		return s.Actions.UndoFollow(ctx, actor, object)
	case IsActivityOfKind(object, ActivityBlock):
		return s.Actions.UndoBlock(ctx, actor, object)
	case IsLike(object):
		return s.Actions.UndoLike(ctx, actor, object)
	case IsActivityOfKind(object, ActivityAnnounce):
		return s.Actions.UndoAnnounce(ctx, actor, object)
	case IsActivityOfKind(object, ActivityAccept):
		return s.Actions.UndoAccept(ctx, actor, object)
	}

	kind, _ := APType(object)
	return fmt.Sprintf("skip: unknown object type %s", kind), nil
}

// update writes the changes of an account or of a question of another
// instance into the database of the instance.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) update(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	if actor.URI != identifierOf(activity["actor"]) {
		return "skip: invalid actor", nil
	}

	s.logDebug("Update")

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "skip: the reader of the documents of the federation is missing", nil
	}

	object, err := resolver.Resolve(ctx, activity["object"])
	if err != nil {
		s.logError("Resolution failed", err)
		return "", err
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}

	if IsActor(object) {
		if _, err := s.Actions.Update(ctx, actor, activity, object, resolver); err != nil {
			return "", err
		}
		return "ok: Person updated", nil
	}

	if kind, _ := APType(object); kind == "Note" {
		if _, err := s.Actions.Update(ctx, actor, activity, object, resolver); err != nil {
			return "", err
		}
		return "ok: Note updated", nil
	}

	if kind, _ := APType(object); kind == "Article" {
		if _, err := s.Actions.Update(ctx, actor, activity, object, resolver); err != nil {
			return "", err
		}
		return "ok: Article updated", nil
	}

	if kind, _ := APType(object); kind == "Question" {
		if _, err := s.Actions.Update(ctx, actor, activity, object, resolver); err != nil {
			return "", err
		}
		return "ok: Question updated", nil
	}

	kind, _ := APType(object)
	return fmt.Sprintf("skip: Unknown type: %s", kind), nil
}

// Move moves an account of another instance to another account.
//
// The upstream backend fetches the account of the sender again, because the
// document of the account holds the address of the account that it moved to.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *InboxService) move(ctx context.Context, actor *RemoteAccount, activity IObject, resolver Resolver) (string, error) {
	target, ok := APHrefNullable(activity["target"])
	if !ok || target == "" {
		return "skip: invalid activity target", nil
	}

	if s.Actions == nil {
		return "", newAPError("the actions of the inbox are missing")
	}
	return s.Actions.Move(ctx, actor, activity, target, resolver)
}

// userOf returns the account of the instance that the field names.
//
// The upstream backend reads the account out of the database of the instance,
// and it returns nothing when the instance holds no such account.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *InboxService) userOf(ctx context.Context, value APObject) (*RemoteAccount, error) {
	if s.Accounts == nil {
		return nil, newAPError("the store of the accounts is missing")
	}

	address, err := APID(value)
	if err != nil {
		return nil, err
	}

	if strings.HasPrefix(address, s.InstanceURL+"/users/") {
		id := strings.TrimPrefix(address, s.InstanceURL+"/users/")
		return s.Accounts.FindPersonByID(ctx, id)
	}

	return s.Accounts.FindPersonByURI(ctx, address)
}

// hostOf returns the name of the host of an address.
//
// The upstream backend reads the name of the host of an address with the
// service `UtilityService` of it.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *InboxService) hostOf(address string) string {
	host, err := punyHostOf(address)
	if err != nil {
		return ""
	}
	return host
}

// collectionItems returns the activities of a collection of them.
//
// The upstream backend reads the field `items` of a collection and the field
// `orderedItems` of an ordered collection, and it reads the list of them
// whether it holds one activity or many.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func collectionItems(collection IObject) []any {
	if IsOrderedCollection(collection) {
		return toArrayAP(collection["orderedItems"])
	}
	return toArrayAP(collection["items"])
}

// identifierOf returns the identifier of the field of an activity.
//
// The upstream backend reads it with the helper `getApId`, and it throws the
// error `cannot determine id` when the field holds no identifier.
//
// The port returns the empty string instead of the error, because the
// upstream backend compares the identifier of the field with the identifier
// of the account that sent the activity, and an activity without an
// identifier never matches.
//
// Source: packages/backend/src/core/activitypub/type.ts
func identifierOf(value APObject) string {
	identifier, err := APID(value)
	if err != nil {
		return ""
	}
	return identifier
}

// idsOf returns the identifiers of the field of an activity.
//
// The upstream backend reads them with the helper `getApIds`, and it throws
// the error `cannot determine id` when one of them holds no identifier.
//
// The port returns the empty list instead of the error, because the upstream
// backend copies the audience of the activity into the audience of the
// object of it, and an audience that holds an object without an identifier
// is of no use to the copy.
//
// Source: packages/backend/src/core/activitypub/type.ts
func idsOf(value APObject) []string {
	ids, err := APIDs(value)
	if err != nil {
		return nil
	}
	return ids
}

// formerTypeOf reads the kind of the object of an activity that takes
// something away, the way the upstream backend reads it with the helper
// `toSingle` and weighs the truth of the value of it.
//
// The upstream backend keeps the value the helper reads out of the field,
// and it weighs the truth of it: the nothing that is there, the telling
// that holds nothing, the number of the nothing, and the telling of the
// untruth leave the kind unknown, and the kind falls back to the account
// or the note. A value of another shape keeps the kind it holds, and the
// kinds the instance knows never match a kind of another shape, so the
// activity takes nothing away.
//
// Source: packages/backend/src/misc/prelude/array.ts,
// packages/backend/src/core/activitypub/ApInboxService.ts:483
func formerTypeOf(value APObject) (string, bool) {
	if list, ok := value.([]any); ok {
		if len(list) == 0 {
			return "", false
		}
		value = list[0]
	}
	switch typed := value.(type) {
	case string:
		return typed, typed != ""
	case bool:
		return fmt.Sprintf("%v", typed), typed
	case float64:
		return fmt.Sprintf("%v", typed), typed != 0
	case map[string]any, []any:
		return fmt.Sprintf("%v", typed), true
	}
	return "", false
}

// FeaturedValue returns the address of the collection of the featured notes
// of an account of another instance.
//
// The upstream backend compares the target of the activity of the collection
// of the featured notes with the address of the collection of the account.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (a *RemoteAccount) FeaturedValue() string {
	if a == nil || a.Featured == nil {
		return ""
	}
	return *a.Featured
}

// logDebug writes a notice of the federation of the level of the debug.
func (s *InboxService) logDebug(message string, args ...any) {
	if s.Logger != nil {
		s.Logger.Debug(message, args...)
	}
}

// logInfo writes a notice of the federation that tells what the instance did.
func (s *InboxService) logInfo(message string, args ...any) {
	if s.Logger != nil {
		s.Logger.Info(message, args...)
	}
}

// logError writes a notice of the federation that tells that the instance
// could not do something.
func (s *InboxService) logError(message string, args ...any) {
	if s.Logger != nil {
		s.Logger.Error(message, args...)
	}
}
