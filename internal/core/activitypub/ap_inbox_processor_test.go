/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/core/queue"
)

// inboxTestAccountStore answers the lookup of the account that sent an
// activity, and leaves the other parts of the store to the caller.
type inboxTestAccountStore struct {
	AccountStore
	account *RemoteAccount
}

func (s *inboxTestAccountStore) FindPersonByURI(context.Context, string) (*RemoteAccount, error) {
	return s.account, nil
}

// inboxTestAbsentStore answers that the instance holds no account at all.
type inboxTestAbsentStore struct {
	AccountStore
}

func (inboxTestAbsentStore) FindPersonByURI(context.Context, string) (*RemoteAccount, error) {
	return nil, nil
}

// inboxTestPublicKeyStore answers the lookup of the key that signed an
// activity, and leaves the other part of the store to the caller.
type inboxTestPublicKeyStore struct {
	PublicKeyStore
	key     *PersonPublicKey
	ownerID string
}

func (s *inboxTestPublicKeyStore) FindPublicKeyByKeyID(context.Context, string) (*PersonPublicKey, string, error) {
	return s.key, s.ownerID, nil
}

// inboxTestActions records the activity that the inbox carried out, and
// leaves the other kinds of activity to the caller.
type inboxTestActions struct {
	InboxActions
	liked bool
}

func (a *inboxTestActions) Like(context.Context, *RemoteAccount, IObject) (string, error) {
	a.liked = true
	return AnswerOK, nil
}

const (
	inboxTestActorID  = "account-1"
	inboxTestActorURI = "https://other.example/users/actor"
)

// newInboxTestJob makes the job of an activity whose request was signed at
// the given moment, with the pair of keys that signed it.
func newInboxTestJob(t *testing.T, signedAt time.Time) (InboxJobData, *PersonPublicKey, *rsa.PrivateKey) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("make the key of the account: %v", err)
	}

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("write the public key of the account: %v", err)
	}
	publicKeyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))

	body := []byte(`{"id":"https://other.example/activities/1","type":"Like","actor":"` + inboxTestActorURI + `","object":"https://miuno.example/notes/1"}`)
	request := httptest.NewRequest(http.MethodPost, "https://miuno.example/inbox", bytes.NewReader(body))
	request.Header.Set("Host", request.Host)
	request.Header.Set("Date", signedAt.UTC().Format(http.TimeFormat))
	request.Header.Set("Digest", httpsig.Digest(body))

	keyID := inboxTestActorURI + "#main-key"
	signed, err := httpsig.Sign(request.Method, request.URL.String(), request.Header, key, keyID, httpsig.SignedHeadersPost)
	if err != nil {
		t.Fatalf("sign the request of the inbox: %v", err)
	}
	request.Header.Set(httpsig.HeaderSignature, signed.Signature)

	activity, err := DecodeActivity(body)
	if err != nil {
		t.Fatalf("read the activity of the inbox: %v", err)
	}
	data, err := InboxJobOf(request, activity)
	if err != nil {
		t.Fatalf("make the job of the inbox: %v", err)
	}

	return data, &PersonPublicKey{KeyID: keyID, KeyPEM: publicKeyPEM}, key
}

// newInboxTestProcessor makes a processor that carries out the activity of
// the test job with the given actions and the given owner of the key.
func newInboxTestProcessor(actions *inboxTestActions, key *PersonPublicKey, ownerID string) *InboxProcessor {
	return &InboxProcessor{
		Inbox: &InboxService{
			Accounts: &inboxTestAccountStore{account: &RemoteAccount{
				ID:   inboxTestActorID,
				URI:  inboxTestActorURI,
				Host: "other.example",
			}},
			Actions: actions,
		},
		Keys: &inboxTestPublicKeyStore{key: key, ownerID: ownerID},
	}
}

// inboxTestJobData writes the data of a job down the way the queue does.
func inboxTestJobData(t *testing.T, data InboxJobData) []byte {
	t.Helper()

	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("write the job of the inbox: %v", err)
	}
	return raw
}

// TestInboxProcessorCarriesOutAnActivityThatWaitedPastTheClockSkew checks
// that the processor carries out an activity whose request was accepted
// before the window of the clock skew closed.
//
// The route of the inbox checks the day of the request when it accepts it,
// and the activity waits in the queue afterwards. The day of the signing
// string does not move while the job waits, so a second check against the
// clock at processing time would refuse every activity that waited longer
// than the window, although the instance accepted it.
func TestInboxProcessorCarriesOutAnActivityThatWaitedPastTheClockSkew(t *testing.T) {
	data, key, _ := newInboxTestJob(t, time.Now().Add(-6*time.Minute))

	actions := &inboxTestActions{}
	processor := newInboxTestProcessor(actions, key, inboxTestActorID)

	answer, err := processor.Handle(context.Background(), &queue.Job{Data: inboxTestJobData(t, data)})
	if err != nil {
		t.Fatalf("carry out the activity that waited six minutes: %v", err)
	}
	if answer != AnswerOK {
		t.Errorf("the activity was answered with %q, want %q", answer, AnswerOK)
	}
	if !actions.liked {
		t.Error("the activity that waited six minutes was not carried out")
	}
}

// TestInboxProcessorChecksAJobThatWaitedPastTheClockSkew checks that the
// processor still checks the key that signed an activity when the activity
// waited in the queue, although it no longer checks the day of the request.
func TestInboxProcessorChecksAJobThatWaitedPastTheClockSkew(t *testing.T) {
	cases := []struct {
		name    string
		ownerID string
		tamper  bool
	}{
		{name: "a key that belongs to another account", ownerID: "account-2"},
		{name: "a signature that does not match", ownerID: inboxTestActorID, tamper: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, key, _ := newInboxTestJob(t, time.Now().Add(-6*time.Minute))
			if c.tamper {
				data.Signature.SigningString += "\n"
			}

			actions := &inboxTestActions{}
			processor := newInboxTestProcessor(actions, key, c.ownerID)

			_, err := processor.Handle(context.Background(), &queue.Job{Data: inboxTestJobData(t, data)})
			if !errors.Is(err, queue.ErrUnrecoverable) {
				t.Fatalf("the activity was answered with %v, want %v", err, queue.ErrUnrecoverable)
			}
			if actions.liked {
				t.Error("the activity was carried out although its key was refused")
			}
		})
	}
}

// TestInboxProcessorRefusesAnActivityOfAnotherHost checks that the processor
// refuses an activity whose identifier lies on another host than the account
// that sent it, and an activity that names no identifier at all.
//
// The identifier of an activity is what the instance tells the activities of
// the federation apart by, and an account of another instance may not speak
// in the name of an activity of yet another instance.
func TestInboxProcessorRefusesAnActivityOfAnotherHost(t *testing.T) {
	cases := []struct {
		name     string
		activity string
	}{
		{
			name:     "an activity that names no identifier",
			activity: `{"type":"Like","actor":"` + inboxTestActorURI + `","object":"https://miuno.example/notes/1"}`,
		},
		{
			name:     "an activity of another host",
			activity: `{"id":"https://elsewhere.example/activities/1","type":"Like","actor":"` + inboxTestActorURI + `","object":"https://miuno.example/notes/1"}`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, key, privateKey := newInboxTestJob(t, time.Now())
			request := httptest.NewRequest(http.MethodPost, "https://miuno.example/inbox", bytes.NewReader([]byte(c.activity)))
			request.Header.Set("Host", request.Host)
			request.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
			request.Header.Set("Digest", httpsig.Digest([]byte(c.activity)))

			keyID := inboxTestActorURI + "#main-key"
			signed, err := httpsig.Sign(request.Method, request.URL.String(), request.Header, privateKey, keyID, httpsig.SignedHeadersPost)
			if err != nil {
				t.Fatalf("sign the request of the inbox: %v", err)
			}
			request.Header.Set(httpsig.HeaderSignature, signed.Signature)

			activity, err := DecodeActivity([]byte(c.activity))
			if err != nil {
				t.Fatalf("read the activity of the inbox: %v", err)
			}
			data, err := InboxJobOf(request, activity)
			if err != nil {
				t.Fatalf("make the job of the inbox: %v", err)
			}

			actions := &inboxTestActions{}
			processor := newInboxTestProcessor(actions, key, inboxTestActorID)

			answer, err := processor.Handle(context.Background(), &queue.Job{Data: inboxTestJobData(t, data)})
			if err != nil {
				t.Fatalf("carry out the activity: %v", err)
			}
			if answer == AnswerOK || answer == "" {
				t.Errorf("the activity was answered with %q, want a reason that names it refused", answer)
			}
			if actions.liked {
				t.Error("the activity was carried out although its identifier was refused")
			}
		})
	}
}

// TestInboxProcessorIgnoresTheTakingAwayOfAnUnknownAccount checks that the
// processor ignores the taking away of an account that the instance does not
// hold, without reading the document of it.
//
// An account that is gone already cannot be gone again, and an account that
// the instance never heard of has no row to take away. The activity of a
// note of an account that the instance does not hold still reads the
// account, because the note of it may be there.
func TestInboxProcessorIgnoresTheTakingAwayOfAnUnknownAccount(t *testing.T) {
	_, key, privateKey := newInboxTestJob(t, time.Now())

	body := []byte(`{"id":"` + inboxTestActorURI + `#delete","type":"Delete","actor":"` + inboxTestActorURI + `","object":{"id":"` + inboxTestActorURI + `","type":"Person"}}`)
	request := httptest.NewRequest(http.MethodPost, "https://miuno.example/inbox", bytes.NewReader(body))
	request.Header.Set("Host", request.Host)
	request.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	request.Header.Set("Digest", httpsig.Digest(body))

	keyID := inboxTestActorURI + "#main-key"
	signed, err := httpsig.Sign(request.Method, request.URL.String(), request.Header, privateKey, keyID, httpsig.SignedHeadersPost)
	if err != nil {
		t.Fatalf("sign the request of the inbox: %v", err)
	}
	request.Header.Set(httpsig.HeaderSignature, signed.Signature)

	activity, err := DecodeActivity(body)
	if err != nil {
		t.Fatalf("read the activity of the inbox: %v", err)
	}
	data, err := InboxJobOf(request, activity)
	if err != nil {
		t.Fatalf("make the job of the inbox: %v", err)
	}

	processor := &InboxProcessor{
		Inbox: &InboxService{
			Accounts: inboxTestAbsentStore{},
			Actions:  &inboxTestActions{},
		},
		Keys: &inboxTestPublicKeyStore{key: key, ownerID: inboxTestActorID},
	}

	answer, err := processor.Handle(context.Background(), &queue.Job{Data: inboxTestJobData(t, data)})
	if err != nil {
		t.Fatalf("carry out the activity: %v", err)
	}
	if answer != "skip: user not found for delete activity. "+inboxTestActorURI {
		t.Errorf("the activity was answered with %q, want the account to be left alone", answer)
	}
}

// deleteTestActions records the notes and the accounts that an activity
// that takes something away took away, by the object the activity holds.
type deleteTestActions struct {
	InboxActions

	notesTaken  []any
	actorsTaken []any
}

func (a *deleteTestActions) DeleteNote(_ context.Context, _ *RemoteAccount, activity IObject) (string, error) {
	a.notesTaken = append(a.notesTaken, activity["object"])
	return AnswerOK, nil
}

func (a *deleteTestActions) DeleteActor(_ context.Context, _ *RemoteAccount, activity IObject) (string, error) {
	a.actorsTaken = append(a.actorsTaken, activity["object"])
	return AnswerOK, nil
}

// TestTheActivityThatTakesSomethingAwayReadsTheKindTheWayTheTellingNamesIt
// checks the ways the activity that takes something away reads the kind of
// the object of it.
//
// The upstream backend reads the kind out of the field of the object of the
// activity with the helper `toSingle`, and it weighs the truth of the value
// of it: the nothing that is there, the telling that holds nothing, the
// number of the nothing, and the telling of the untruth leave the kind
// unknown, and the kind falls back to the account the sender holds when the
// activity takes that account away, and to the note otherwise. A kind of
// another shape keeps the kind it holds, and the kinds the instance knows
// never match a kind of another shape, so the activity takes nothing away.
// The reading of the address of an object that holds no identifier of its
// own fails the activity before anything is taken away.
//
// Source: packages/backend/src/core/activitypub/ApInboxService.ts:483
func TestTheActivityThatTakesSomethingAwayReadsTheKindTheWayTheTellingNamesIt(t *testing.T) {
	actor := &RemoteAccount{URI: inboxTestActorURI}
	noteURI := "https://gone.example/notes/1"
	actorURI := inboxTestActorURI

	perform := func(object IObject) (string, []any, []any, error) {
		actions := &deleteTestActions{}
		service := &InboxService{Actions: actions}
		activity := IObject{
			"type":   "Delete",
			"actor":  actorURI,
			"object": object,
		}
		answer, err := service.delete(context.Background(), actor, activity)
		if len(actions.notesTaken) > 1 || len(actions.actorsTaken) > 1 {
			t.Errorf("the activity took %d things away", len(actions.notesTaken)+len(actions.actorsTaken))
		}
		return answer, actions.notesTaken, actions.actorsTaken, err
	}

	// The kinds the instance knows take the note or the account away, by
	// the address the object of the activity holds.

	tombstoneOf := func(fields ...any) IObject {
		tombstone := IObject{"type": "Tombstone", "id": noteURI}
		for i := 0; i+1 < len(fields); i += 2 {
			tombstone[fields[i].(string)] = fields[i+1]
		}
		return tombstone
	}

	// The kinds the instance knows take the kinds of the tombstone and of
	// the object away.
	answer, notes, _, err := perform(tombstoneOf("formerType", "Note"))
	if err != nil || answer != AnswerOK {
		t.Errorf("the tombstone of the note was answered with %q, %v", answer, err)
	}
	if len(notes) != 1 {
		t.Errorf("the tombstone of the note took %d notes away", len(notes))
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", []any{"Note"}))
	if answer != AnswerOK {
		t.Errorf("the tombstone that names the kind in a list was answered with %q", answer)
	}
	answer, _, actors, _ := perform(tombstoneOf("formerType", "Person"))
	if answer != AnswerOK {
		t.Errorf("the tombstone of the account was answered with %q", answer)
	}
	if len(actors) != 1 {
		t.Errorf("the tombstone of the account took %d accounts away", len(actors))
	}
	answer, _, _, _ = perform(IObject{"type": "Note", "id": noteURI})
	if answer != AnswerOK {
		t.Errorf("the object of the note itself was answered with %q", answer)
	}

	// The kind that holds nothing falls back to the note, and the activity
	// that takes the account itself away falls back to the account.
	answer, _, _, _ = perform(tombstoneOf())
	if answer != AnswerOK {
		t.Errorf("the tombstone that names no kind was answered with %q", answer)
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", []any{}))
	if answer != AnswerOK {
		t.Errorf("the tombstone that names an empty list of kinds was answered with %q", answer)
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", ""))
	if answer != AnswerOK {
		t.Errorf("the tombstone that names the empty kind was answered with %q", answer)
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", false))
	if answer != AnswerOK {
		t.Errorf("the tombstone that names the untruth was answered with %q", answer)
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", float64(0)))
	if answer != AnswerOK {
		t.Errorf("the tombstone that names the nothing of the numbers was answered with %q", answer)
	}
	answer, _, actors, _ = perform(IObject{"id": actorURI})
	if answer != AnswerOK {
		t.Errorf("the activity that takes the sender away was answered with %q", answer)
	}
	if len(actors) != 1 {
		t.Errorf("the activity that takes the sender away took %d accounts away", len(actors))
	}

	// A kind of another shape keeps the kind it holds, and the kinds the
	// instance knows never match it, so the activity takes nothing away.
	answer, _, _, _ = perform(tombstoneOf("formerType", float64(42)))
	if answer == AnswerOK {
		t.Error("the tombstone that names the number of the kind took something away")
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", true))
	if answer == AnswerOK {
		t.Error("the tombstone that names the truth of the kind took something away")
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", IObject{"x": float64(1)}))
	if answer == AnswerOK {
		t.Error("the tombstone that names an object of a kind took something away")
	}
	answer, _, _, _ = perform(IObject{"id": noteURI, "type": float64(42)})
	if answer == AnswerOK {
		t.Error("the object that names the number of its kind took something away")
	}
	answer, _, _, _ = perform(tombstoneOf("formerType", []any{float64(42)}))
	if answer == AnswerOK {
		t.Error("the tombstone that names the number in the list of its kind took something away")
	}

	// The object that holds no identifier of its own fails the activity
	// before anything is taken away.
	if _, _, _, err := perform(IObject{"type": "Tombstone", "formerType": "Note"}); !errors.Is(err, ErrCannotDetermineID) {
		t.Errorf("the object that holds no identifier was answered with %v, want the failure of the identifier", err)
	}
	if _, _, _, err := perform(nil); !errors.Is(err, ErrCannotDetermineID) {
		t.Errorf("the object that is nothing was answered with %v, want the failure of the identifier", err)
	}
}
