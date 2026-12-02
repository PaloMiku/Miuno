/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/core/queue"
)

// InboxJobData is the work of one activity that the instance receives.
//
// The upstream backend holds it as the type `InboxJobData`, and it puts it
// into the queue of the inbox of the instance.
//
// Source: packages/backend/src/queue/types.ts
type InboxJobData struct {
	// Activity is the activity that the instance received.
	Activity IObject `json:"activity"`

	// Signature is the signature of the request that carried the activity.
	//
	// The upstream backend puts the signature of the request into the data
	// of the job, and the processor of the queue of the inbox verifies the
	// activity against it, because the signature cannot be verified while
	// the request is still being read.
	//
	// Source: packages/backend/src/queue/types.ts
	Signature InboxSignature `json:"signature"`
}

// InboxSignature is the signature of a request that carried an activity.
//
// The upstream backend holds it as the type `IParsedSignature` of the package
// `@peertube/http-signature`, and the processor of the queue of the inbox
// reads the name of the key out of it.
//
// Source: packages/backend/src/queue/types.ts
type InboxSignature struct {
	// KeyID is the identifier of the key that signed the request.
	KeyID string `json:"keyId"`

	// Algorithm is the algorithm of the signature.
	Algorithm string `json:"algorithm"`

	// Headers are the names of the headers that the signature covers.
	Headers []string `json:"headers"`

	// Signature is the base64 of the raw signature.
	Signature string `json:"signature"`

	// SigningString is the string the signature was made of.
	SigningString string `json:"signingString"`
}

// InboxJobOf returns the data of the job of the queue of the inbox for an
// activity that a request carried.
//
// The route of the inbox of the instance and the processor of its queue read
// the signature of the request through this function, so that the two read it
// the same way: a signature that the route puts into the queue as the header
// it was cut from is a signature that the processor can never check.
//
// Source: packages/backend/src/core/QueueService.ts
func InboxJobOf(r *http.Request, activity IObject) (InboxJobData, error) {
	signature, err := httpsig.Parse(r)
	if err != nil {
		return InboxJobData{}, err
	}

	return InboxJobData{
		Activity: activity,
		Signature: InboxSignature{
			KeyID:     signature.KeyID,
			Algorithm: signature.Algorithm,
			Headers:   signature.Headers,
			Signature: signature.Signature,
			// The signing string of the job was made out of the headers of
			// the request as the server read them, and the processor verifies
			// the signature against that string rather than against the
			// request, which is gone by then.
			SigningString: signature.SigningString,
		},
	}, nil
}

// InboxRequiredHeaders names the headers that the signature of a post to the
// inbox of the instance has to cover.
//
// The upstream backend reads the signature of a post with the options that
// name these headers. A signature that covers the day alone may be replayed at
// another path, on another instance, or with another body for the whole window
// of the clock skew.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
var InboxRequiredHeaders = []string{"(request-target)", "host", "date", "digest"}

// InboxProcessor carries out the activities that the instance receives.
//
// The upstream backend carries them out with the service
// `InboxProcessorService`, which refuses the activities of the instances that
// the instance does not federate with, and hands the activities to the service
// of the inbox of the instance.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
type InboxProcessor struct {
	// Inbox carries out the activities that the instance receives.
	Inbox *InboxService

	// Policy answers the questions of the processor about the instances of
	// the federation.
	Policy DeliveryPolicy

	// Keys reads the public keys of the accounts of the other instances.
	//
	// The upstream backend reads them out of the table of the keys of the
	// instance, and it looks them up by the name of the key that signed the
	// request.
	//
	// A nil value means that the instance verifies no signature, and the
	// port trusts the route of the inbox of the instance, which verified the
	// signature of the request already.
	//
	// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
	Keys PublicKeyStore

	// Persons reads the accounts of the other instances, and writes them
	// into the database of the instance when the instance does not hold them
	// yet.
	//
	// The upstream backend reads the account that sent an activity out of the
	// document of it when the instance does not hold the account, because the
	// first activity of an account of another instance is the one that the
	// instance hears of it by. A nil value means that the processor reads no
	// document, and an activity of an account that the instance does not hold
	// is left alone then.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts,
	// packages/backend/src/core/activitypub/models/ApPersonService.ts
	Persons PersonResolver

	// Metadata reads the metadata of the instances of the federation anew.
	//
	// A nil value means that the metadata of the instances of the federation
	// is not read at all, and the row of an instance holds the readings of it
	// from before then.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:247
	Metadata InstanceMetadataRefresher

	// Logger writes the notices of the processor.
	Logger *Logger
}

// Handle carries out one activity of the queue of the inbox.
//
// The upstream backend reads the activity and the signature of the job out
// of it, and it refuses the activity of an instance that the instance does
// not federate with.
//
// The answer of the processor is the answer of the service of the inbox, and
// the upstream backend writes the answers that do not begin with `ok` into the
// log of the queue and gives the job up.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
func (p *InboxProcessor) Handle(ctx context.Context, job *queue.Job) (string, error) {
	if p == nil || p.Inbox == nil {
		return "", newAPError("the service of the inbox of the instance is missing")
	}

	var data InboxJobData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		// The data of the job that cannot be read is never read again, so the
		// job is given up at once.
		return "", fmt.Errorf("%w: %w", queue.ErrUnrecoverable, err)
	}

	// The header names the key of the request, and the signature itself is
	// carried as the base64 value it holds: a value that is handed to the
	// check of the signature as the header it was cut from can never match.
	if data.Signature.KeyID == "" {
		return "", fmt.Errorf("%w: the signature of the activity names no key", queue.ErrUnrecoverable)
	}
	if data.Signature.Signature == "" {
		return "", fmt.Errorf("%w: the signature of the activity carries no signature", queue.ErrUnrecoverable)
	}

	actor, err := ActivityActor(data.Activity)
	if err != nil {
		return "", fmt.Errorf("%w: %w", queue.ErrUnrecoverable, err)
	}

	if p.Policy != nil {
		allowed, err := p.Policy.FederationAllowedURI(ctx, actor)
		if err != nil {
			return "", err
		}
		if !allowed {
			return fmt.Sprintf("Blocked request: %s", hostOfName(actor)), nil
		}
	}

	// The upstream backend ignores the taking away of an account that the
	// instance does not hold: an account that is gone already cannot be gone
	// again, and the document of it is not read for the want of a row to
	// take away. The activity is about the account itself only when the
	// object of it is an account, or when the object of it is the account
	// that sent the activity; the taking away of a note of an account that
	// the instance does not hold still reads the account, because the note
	// of it may be there.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
	if kind, _ := APType(data.Activity); kind == ActivityDelete {
		if object, ok := data.Activity["object"].(IObject); ok && p.Inbox.Accounts != nil {
			if IsActor(object) || identifierOf(data.Activity["actor"]) == identifierOf(object) {
				known, err := p.Inbox.Accounts.FindPersonByURI(ctx, actor)
				if err != nil {
					return "", err
				}
				if known == nil {
					return fmt.Sprintf("skip: user not found for delete activity. %s", actor), nil
				}
			}
		}
	}

	// The upstream backend reads the account that sent the activity up, and
	// it gives the activity up when the instance does not know the account.
	remote, err := p.account(ctx, actor)
	if err != nil {
		return "", err
	}
	if remote == nil {
		return fmt.Sprintf("skip: failed to resolve user %s", actor), nil
	}

	// The upstream backend checks the signature of the request against the
	// key of the account that sent the activity, and it gives the activity
	// up when the signature does not match.
	//
	// The day of the request is not checked here: the route of the inbox
	// checked it when it accepted the request, and the signing string keeps
	// the day of that moment while the job waits in the queue. A second check
	// against the clock would refuse every activity that waited longer than
	// the window of the clock skew, although the instance accepted it.
	// Replays that survive the route are a separate matter from the age of
	// the job and are left to the idempotence of the activities.
	//
	// The key has to be the key of the account: a key that verifies its own
	// signature verifies the signature of anybody, and the name of the key
	// is written by the sender. The route of the inbox makes the same check
	// before it puts the activity into the queue, and the queue repeats it
	// because the job of the queue is the record of the request.
	if p.Keys != nil {
		key, ownerID, err := p.Keys.FindPublicKeyByKeyID(ctx, data.Signature.KeyID)
		if err != nil {
			return "", err
		}
		if key == nil {
			return "", fmt.Errorf("%w: the account holds no key that signed the activity", queue.ErrUnrecoverable)
		}
		if ownerID != remote.ID {
			return "", fmt.Errorf("%w: the key that signed the activity is not the key of the account that sent it", queue.ErrUnrecoverable)
		}
		if err := httpsig.VerifySigningString(data.Signature.Algorithm, data.Signature.Signature, data.Signature.SigningString, key.KeyPEM); err != nil {
			return "", fmt.Errorf("%w: %w", queue.ErrUnrecoverable, err)
		}
	}

	// The upstream backend counts the activity in the chart of the federation
	// and writes the health of the instance that sent it down when the
	// signature of the request checked out: the instance spoke, so it
	// answers, and an instance that was suspended for its silence speaks
	// again.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:228
	commitFederationInbox(ctx, remote.Host)
	if p.Policy != nil {
		if err := p.Policy.InboxAnswered(ctx, remote.Host); err != nil {
			p.Logger.Warn("ap: write the health of the instance of the inbox down", "host", remote.Host, "error", err)
		}
	}

	// The upstream backend reads the metadata of the instance that the
	// activity came from anew, because the software of it may have changed
	// since the last reading of it.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:247
	if p.Metadata != nil {
		p.Metadata.RefreshIfStale(ctx, remote.Host)
	}

	answer, err := p.Inbox.PerformActivity(ctx, remote, data.Activity, p.Inbox.Resolver)
	if err != nil {
		return "", err
	}

	if answer != "" && !strings.HasPrefix(answer, AnswerOK) {
		return answer, nil
	}

	return AnswerOK, nil
}

// account returns the account of another instance with the given address.
//
// The upstream backend looks the account up by the name of the key that
// signed the request, and it looks it up by the address of the account that
// sent the activity when the name of the key names no account. It reads the
// account out of the document of it when the instance does not hold it yet,
// and it gives the activity up only when the document cannot be read: the
// first activity of an account of another instance is the one the instance
// hears of the account by, so an activity of an account that is not there is
// the one activity that must not be dropped.
//
// It returns nil when the instance holds no such account and reads no
// document.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts,
// packages/backend/src/core/activitypub/ApDbResolverService.ts
func (p *InboxProcessor) account(ctx context.Context, uri string) (*RemoteAccount, error) {
	if p.Inbox.Accounts == nil {
		return nil, newAPError("the store of the accounts is missing")
	}

	account, err := p.Inbox.Accounts.FindPersonByURI(ctx, uri)
	if err != nil {
		return nil, err
	}
	if account != nil {
		return account, nil
	}

	if p.Persons == nil {
		return nil, nil
	}

	return p.Persons.ResolvePerson(ctx, uri, nil)
}

// hostOfName returns the name of the host of the address of an account.
//
// The upstream backend reads the name of the host out of the address of the
// key that signed the request with the class `URL` of the runtime of Node.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
func hostOfName(uri string) string {
	host, err := punyHostOf(uri)
	if err != nil {
		return uri
	}
	return host
}
