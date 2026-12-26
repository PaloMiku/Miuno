/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// serveInbox answers with a post to the inbox of the instance.
//
// The upstream backend reads the activity of the post into the queue of the
// inbox of the instance, and the processor of that queue does the work of it.
//
// The port verifies the signature of the post, and it reads the activity of
// the post out of it, and it hands the activity to the service of the inbox
// of the instance, which dispatches it.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveInbox(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	body, err := readInboxBody(r)
	if err != nil {
		s.logger.Error("read the body of the post to the inbox", "error", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// The upstream backend limits the size of the body of a post to an inbox
	// to 64 kilobytes, because the activities of the federation are small.
	if len(body) > inboxBodyLimit {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}

	if err := s.verifySignature(r, body); err != nil {
		s.logger.Warn("refuse the post to the inbox", "reason", "the signature was refused")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	// The upstream backend refuses a post that holds no activity, and it
	// refuses a post whose activity holds no actor, because an activity
	// without an actor can never be told apart from another one.
	activity, err := activitypub.DecodeActivity(body)
	if err != nil {
		s.logger.Warn("refuse the post to the inbox", "reason", "the activity was not readable")
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if _, err := activitypub.ActivityActor(activity); err != nil {
		s.logger.Warn("refuse the post to the inbox", "error", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// The upstream backend puts the activity into the queue of the inbox of
	// the instance, and the processor of that queue carries it out.
	//
	// The port puts the activity into the queue of the inbox of the
	// instance too, when it holds one, and the worker of that queue carries
	// the activity out. The port carries the activity out in the request
	// itself when it holds no queue, because the activity must not be lost.
	if err := s.enqueueInboxActivity(r.Context(), r, activity); err != nil {
		s.logger.Error("the activity of the post to the inbox could not be put into the queue", "reason", "the queue did not take the activity")
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// The upstream backend answers with the status of a request that was
	// accepted, because the activity of the post was put into the queue of
	// the inbox.
	w.WriteHeader(http.StatusAccepted)
}

// enqueueInboxActivity puts the activity of a post to the inbox of the
// instance into the queue of the inbox of the instance.
//
// The upstream backend puts the activity and the signature of the request
// that carried it into the queue, and the processor of that queue verifies
// the signature of the request against the key of the account that sent the
// activity.
//
// The port carries the activity out in the request itself when the instance
// holds no queue of the inbox, because an activity that is lost is never
// carried out.
//
// Source: packages/backend/src/core/QueueService.ts
func (s *Service) enqueueInboxActivity(ctx context.Context, r *http.Request, activity activitypub.IObject) error {
	backend := s.queueBackend()
	if backend == nil {
		return s.dispatchInboxActivity(ctx, r, activity)
	}

	// The data of the job is read the way the processor of the queue reads
	// it, so that the two do not drift: the signature that the route puts
	// into the queue is the one the processor takes out of it.
	data, err := activitypub.InboxJobOf(r, activity)
	if err != nil {
		return fmt.Errorf("%w: %w", errInboxActivityRefused, err)
	}

	// The upstream backend names the job of the inbox after the identifier of
	// the activity, so that an operator may tell the activities of the
	// instances from each other in the list of the jobs of the queue.
	name := ""
	if id, ok := activity["id"].(string); ok {
		name = strings.ReplaceAll(strings.ReplaceAll(id, "https://", ""), "/activity", "")
	}

	_, err = backend.Add(ctx, "inbox", name, data, queue.Options{
		Attempts: s.inboxAttempts(),
	})
	return err
}

// errInboxActivityRefused reports that the post to the inbox holds no
// activity that the instance may carry out.
//
// The upstream backend answers with the status of a request that was refused
// for a post that holds no activity, and the port answers with the same
// status for it.
var errInboxActivityRefused = errors.New("federation: the post to the inbox holds no activity")

// dispatchInboxActivity carries out the activity of a post to the inbox of
// the instance.
//
// The upstream backend puts the activity into the queue of the inbox of the
// instance, and the processor of that queue resolves the account that sent
// it, checks the signature of the request against the key of that account,
// and hands the activity to the service of the inbox of the instance.
//
// The port does the work of it in the request itself when the instance holds
// no queue of the inbox of the instance, because an activity that is lost is
// never carried out.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts,
// packages/backend/src/core/activitypub/ApInboxService.ts
func (s *Service) dispatchInboxActivity(ctx context.Context, r *http.Request, activity activitypub.IObject) error {
	actorURI, err := activitypub.ActivityActor(activity)
	if err != nil {
		return fmt.Errorf("%w: %w", errInboxActivityRefused, err)
	}

	// The upstream backend refuses an activity of an instance that the
	// instance does not federate with, and it refuses it before it reads
	// anything else of the activity (InboxProcessorService.ts:75-80).
	//
	// The check is here as well as in the worker of the queue, because the
	// port carries the activity out in the request itself when the instance
	// holds no queue: without it the settings of the federation of the
	// instance - the setting of the federation and the blocked hosts - hold
	// for the worker and for nothing else, and an instance that the instance
	// blocked writes into it.
	if !s.federationAllowsHost(hostOfAddress(actorURI)) {
		s.logger.Info("the activity of the post to the inbox is of an instance that the instance does not federate with", "actor", actorURI)
		return nil
	}

	actor, err := s.findRemoteAccountByURI(ctx, actorURI)
	if err != nil {
		return err
	}
	if actor == nil {
		// The upstream backend reads the account that sent an activity out of
		// the document of it when the instance does not hold the account, and
		// it gives the activity up only when the document cannot be read
		// (InboxProcessorService.ts:107-139). The first activity of an account
		// of another instance is the one the instance hears of the account by,
		// so the activity of a cold instance is the one that must not be
		// dropped.
		actor, err = s.personService().ResolvePerson(ctx, actorURI, nil)
		if err != nil {
			return fmt.Errorf("federation: read the account of the post to the inbox: %w", err)
		}
	}
	if actor == nil {
		// The post of the port is answered with the status of a request that
		// was accepted, and the activity is left alone.
		s.logger.Info("the activity of the post to the inbox is in the name of an account that the instance does not know", "actor", actorURI)
		return nil
	}

	// The upstream backend checks the signature of the request against the
	// key of the account that sent it, and it refuses the post when the
	// signature does not match.
	if err := s.verifySignatureOfActor(ctx, r, actor); err != nil {
		return fmt.Errorf("%w: %w", errInboxActivityRefused, err)
	}

	inbox := s.inboxService()

	if inbox == nil {
		return errors.New("federation: the service of the inbox is missing")
	}

	answer, err := inbox.PerformActivity(ctx, actor, activity, nil)
	if err != nil {
		return err
	}

	if answer != "" {
		s.logger.Info("the activity of the post to the inbox was not carried out", "answer", answer)
	}

	return nil
}

// readInboxBody reads the body of a post to the inbox of the instance.
//
// The upstream backend reads the body of the post out of the request of it,
// and it reads the body of the post before it reads anything else out of the
// request, because the digest of the body must match the body.
//
// The body is read within the time of the read of the request: a peer that
// trickles its body one byte at a second holds the connection for as long as
// it wants, and the route answers 413 when the body is longer than the limit.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func readInboxBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, errors.New("federation: the post to the inbox holds no body")
	}
	defer r.Body.Close()

	return io.ReadAll(io.LimitReader(r.Body, inboxBodyLimit+1))
}

// findRemoteAccountByURI returns the account of another instance with the
// given address.
//
// It returns nil when no such account exists.
//
// The upstream backend looks the account of another instance up by the
// address of it, and the port looks it up the same way.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *Service) findRemoteAccountByURI(ctx context.Context, uri string) (*activitypub.RemoteAccount, error) {
	user, err := s.queries().FederationRemoteUserOfURIActive(ctx, &uri)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the account of the other instance: %w", err)
	}

	return remoteAccountOf(&user), nil
}

// remoteAccountOf returns the account of another instance as the models of
// the federation hold it.
//
// The upstream backend holds the accounts of the other instances as the model
// `MiRemoteUser`, and the port holds the fields of it that the models of the
// federation need.
//
// Source: packages/backend/src/models/User.ts
func remoteAccountOf(user *sqlc.User) *activitypub.RemoteAccount {
	if user == nil {
		return nil
	}

	account := &activitypub.RemoteAccount{
		ID:            user.ID,
		Username:      user.Username,
		UsernameLower: user.UsernameLower,
		IsSuspended:   user.IsSuspended,
	}

	if user.Host != nil {
		account.Host = *user.Host
	}
	if user.URI != nil {
		account.URI = *user.URI
	}
	if user.Inbox != nil {
		account.Inbox = *user.Inbox
	}
	if user.SharedInbox != nil {
		account.SharedInbox = user.SharedInbox
	}
	if user.FollowersURI != nil {
		account.FollowersURI = user.FollowersURI
	}
	if user.Featured != nil {
		account.Featured = user.Featured
	}
	if user.Name != nil {
		account.Name = user.Name
	}
	if sqlc.HasMoment(user.LastFetchedAt) {
		moment := sqlc.Moment(user.LastFetchedAt).UTC().Format("2006-01-02T15:04:05.000Z")
		account.LastFetchedAt = &moment
	}

	return account
}

// inboxService returns the service of the inbox of the instance.
//
// The upstream backend holds the service of the inbox of the instance in the
// module of the core of it, and the port holds it in the service of the
// federation of it.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *Service) inboxService() *activitypub.InboxService {
	if s.inbox == nil {
		pool := s.database()

		s.inbox = &activitypub.InboxService{
			InstanceURL: instanceURL(s.cfg),
			Host:        hostOf(s.cfg),
			Resolver:    s.federationResolver(),
			Accounts:    &activitypub.SQLPersonStore{Pool: pool},
			Notes:       &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
			Logger:      activitypub.NewLogger(s.logger),
			Actions:     s.inboxActions(),
		}
	}

	return s.inbox
}

// inboxActions returns the things that the instance does with the
// activities that it receives.
//
// The upstream backend holds the work of the activities of the inbox of the
// instance in a dozen services of it, and the port asks the services of the
// instance that it holds for them.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts
func (s *Service) inboxActions() *inboxActions {
	pool := s.database()
	apNotes := s.noteService()

	return &inboxActions{
		following: s.deps.Following,
		reactions: s.deps.Reactions,
		blocks:    s.deps.Blockings,
		// Use the services from the composition root for inbound notes.
		deps:        s.deps,
		notes:       s.deps.Notes,
		apNotes:     apNotes,
		questions:   &activitypub.QuestionService{Host: hostOf(s.cfg), Resolver: s.federationResolver()},
		apPerson:    s.personService(),
		pollStore:   &activitypub.SQLNoteStore{Pool: pool, Config: s.cfg, Queue: s.backend},
		users:       s.deps.Accounts,
		accounts:    s.deps.Users,
		audience:    apNotes.Audience,
		instanceURL: instanceURL(s.cfg),
		cfg:         s.cfg,
		pool:        pool,
		deliverer:   s.deliverer,
		relays:      s.deps.FederatedInstances,
	}
}

// verifySignatureOfActor checks the signature of a post to the inbox of the
// instance against the key of the account that sent it.
//
// The upstream backend checks the signature of the request in the processor
// of the queue of the inbox of the instance, and it looks the key of the
// account up by the name of it, and it refuses the activity when the
// signature does not match.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
func (s *Service) verifySignatureOfActor(ctx context.Context, r *http.Request, actor *activitypub.RemoteAccount) error {
	keyID, err := httpsig.Parse(r)
	if err != nil {
		return err
	}

	keys := &activitypub.SQLPublicKeyStore{Pool: s.database()}

	key, ownerID, err := keys.FindPublicKeyByKeyID(ctx, keyID.KeyID)
	if err != nil {
		return err
	}
	if key == nil {
		return errFederation("federation: the account holds no key that signed the post")
	}

	// The upstream backend refuses the activity when the account that signed
	// it is not the account that the activity is in the name of.
	if ownerID != actor.ID {
		return errFederation("federation: the signature of the post is not the signature of the account that sent it")
	}

	// The route of the inbox checked the day of the request before it handed
	// the activity to the service, so the check is not repeated here: the
	// processor verifies what does not depend on the clock, the signature of
	// the request and the account that owns the key.
	if _, err := httpsig.VerifyWithOptions(r, key.KeyPEM, httpsig.Options{
		Required: activitypub.InboxRequiredHeaders,
	}); err != nil {
		return err
	}

	return nil
}

// verifySignature checks the signature of a post to the inbox of the
// instance.
//
// The upstream backend reads the signature with the options that name the
// headers `(request-target)`, `host` and `date` as the headers that the
// signature must cover, and the library of the upstream backend refuses a
// signature that covers none of them.
//
// The upstream backend checks three more things about the signature of the
// post: the host of the request must be named in the signature and must be
// the host of the instance, the digest of the body must be named in the
// signature, and the body of the post must match the digest that names it.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) verifySignature(r *http.Request, body []byte) error {
	signature, err := httpsig.Parse(r)
	if err != nil {
		return err
	}

	if signature.Format == httpsig.FormatRFC9421 {
		return s.verifyRFC9421InboxSignature(r, body, signature)
	}

	// The upstream backend reads the signature with the headers
	// `(request-target)`, `host` and `date` as the headers that it must
	// cover, and the library of the upstream backend refuses a signature that
	// covers none of them.
	for _, name := range []string{"(request-target)", "host", "date"} {
		if !namesHeader(signature.Headers, name) {
			return errHeaderNotSigned
		}
	}

	// The upstream backend refuses a signature that does not name the host of
	// the request, because the signature of a request that may be sent to any
	// host protects nothing.
	//
	// The upstream backend reads the host of the request out of the header
	// `Host`, and it compares it with the host of the instance, and it
	// compares the two without regard to the case of them.
	host := r.Host
	if host == "" {
		host = r.Header.Get("Host")
	}
	if !strings.EqualFold(host, hostOf(s.cfg)) {
		return errHostMismatch
	}

	// The upstream backend refuses a signature that does not name the digest
	// of the body, because the signature of a request that may carry any body
	// protects nothing.
	if !namesHeader(signature.Headers, "digest") {
		return errDigestNotSigned
	}

	if err := verifyDigestHeader(r, body); err != nil {
		return err
	}

	// The signature covers the day of the request, and the upstream backend
	// reads it with the window of the library and leaves the window unchecked
	// at the route. A route that accepts a post of any day answers the post
	// with the status of a request that was accepted, and the activity is
	// carried out later by the queue of the inbox, which keeps the job: the
	// window has to close before the post is queued.
	if err := httpsig.CheckSkew(r, httpsig.DefaultClockSkew); err != nil {
		return err
	}

	return nil
}

// verifyRFC9421InboxSignature checks an RFC 9421 signature of a post to the
// inbox of the instance.
//
// The signature must cover a digest of the body and the signature parameters
// name the time the signature was made; the format of the request was checked
// when the request was parsed.
func (s *Service) verifyRFC9421InboxSignature(r *http.Request, body []byte, signature *httpsig.Signature) error {
	host := r.Host
	if host == "" {
		host = r.Header.Get("Host")
	}
	if !strings.EqualFold(host, hostOf(s.cfg)) {
		return errHostMismatch
	}

	if namesHeader(signature.Headers, httpsig.HeaderContentDigest) {
		value := r.Header.Get(httpsig.HeaderContentDigest)
		if value == "" {
			return errDigestMissing
		}
		err := httpsig.VerifyContentDigest(value, body)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, httpsig.ErrContentDigestUnsupported):
			return errDigestUnsupported
		case errors.Is(err, httpsig.ErrContentDigestMismatch):
			return errDigestMismatch
		default:
			return errDigestMalformed
		}
	}

	if namesHeader(signature.Headers, "digest") {
		return verifyDigestHeader(r, body)
	}
	return errDigestNotSigned
}

// verifyDigestHeader checks the digest of the body of the draft format.
func verifyDigestHeader(r *http.Request, body []byte) error {
	digest := r.Header.Get("Digest")
	if digest == "" {
		return errDigestMissing
	}

	// The upstream backend accepts only the digest of the hash of SHA-256.
	name, value, found := strings.Cut(digest, "=")
	if !found {
		return errDigestMalformed
	}
	if !strings.EqualFold(name, "SHA-256") {
		return errDigestUnsupported
	}

	sum := sha256.Sum256(body)
	if !strings.EqualFold(value, base64.StdEncoding.EncodeToString(sum[:])) {
		return errDigestMismatch
	}
	return nil
}

// errFederation builds the reason a post to the inbox of the instance may be
// refused.
//
// The upstream backend does not tell the caller why it refused the post, and
// the port does not either, so the reasons are only for the log of the
// instance.
func errFederation(message string) error {
	return errors.New(message)
}

// namesHeader reports whether the signature names the given header.
//
// The upstream backend looks the name of the header up in the list of the
// headers of the signature.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func namesHeader(headers []string, name string) bool {
	for _, header := range headers {
		if strings.EqualFold(header, name) {
			return true
		}
	}
	return false
}

// The reasons a post to the inbox of the instance may be refused.
//
// The upstream backend answers with the status of a request that was not
// allowed for every one of them.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
var (
	errHeaderNotSigned   = errFederation("federation: the signature does not name a header that it must cover")
	errHostMismatch      = errFederation("federation: the host of the request is not the host of the instance")
	errDigestNotSigned   = errFederation("federation: the signature does not name the digest")
	errDigestMissing     = errFederation("federation: the request names no digest")
	errDigestMalformed   = errFederation("federation: the digest is malformed")
	errDigestUnsupported = errFederation("federation: the digest names a hash that is not supported")
	errDigestMismatch    = errFederation("federation: the body does not match the digest that names it")
)
