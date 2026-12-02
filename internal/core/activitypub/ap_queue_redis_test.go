/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/queue"
	redisqueue "github.com/PaloMiku/miuno/internal/core/queue/redis"
	goredis "github.com/redis/go-redis/v9"
)

type testPrivateKey string

func (k testPrivateKey) PrivateKey(context.Context, string) (string, error) { return string(k), nil }

// This exercises a signed delivery through Redis and the receiver's inbox
// processor; it does not contact any external instance.
func TestFederationDeliveryAndInboxThroughRedis(t *testing.T) {
	address := os.Getenv("MIUNO_TEST_REDIS")
	if address == "" {
		t.Skip("MIUNO_TEST_REDIS is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := goredis.NewClient(&goredis.Options{Addr: address})
	defer client.Close()
	prefix := fmt.Sprintf("miuno-test-federation-%d", time.Now().UnixNano())
	backend := redisqueue.NewWithClient(client, prefix)
	t.Cleanup(func() {
		it := client.Scan(context.Background(), 0, prefix+"*", 100).Iterator()
		for it.Next(context.Background()) {
			_ = client.Del(context.Background(), it.Val()).Err()
		}
	})
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	private := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	public := &PersonPublicKey{KeyID: inboxTestActorURI + "#main-key", KeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}))}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, e := io.ReadAll(r.Body)
		if e != nil {
			http.Error(w, "body", 400)
			return
		}
		activity, e := DecodeActivity(body)
		if e != nil {
			http.Error(w, "activity", 400)
			return
		}
		data, e := InboxJobOf(r, activity)
		if e != nil {
			http.Error(w, "signature", 400)
			return
		}
		if _, e = backend.Add(r.Context(), "inbox", "activity", data, queue.Options{Attempts: 1}); e != nil {
			http.Error(w, "queue", 500)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	requests := &RequestService{InstanceURL: "https://other.example", Keys: testPrivateKey(private), Client: plainClient{}}
	delivery := &DeliveryProcessor{Requests: requests}
	renderer := &Renderer{InstanceURL: requests.InstanceURL}
	like := renderer.RenderLike("reaction", "actor", "", "https://miuno.example/notes/1", "👍")
	body, err := MarshalDocument(renderer.AddContext(like))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Add(ctx, DeliverQueue, "delivery", DeliverJobData{UserID: "actor", Content: string(body), To: server.URL + "/inbox"}, queue.Options{Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	job, err := backend.Take(ctx, DeliverQueue)
	if err != nil {
		t.Fatal(err)
	}
	result, err := delivery.Handle(ctx, job)
	if err != nil || result != AnswerDeliverySucceeded {
		t.Fatalf("delivery: %q %v", result, err)
	}
	if err := backend.Done(ctx, DeliverQueue, job, result); err != nil {
		t.Fatal(err)
	}
	incoming, err := backend.Take(ctx, "inbox")
	if err != nil {
		t.Fatal(err)
	}
	actions := &inboxTestActions{}
	processor := newInboxTestProcessor(actions, public, inboxTestActorID)
	result, err = processor.Handle(ctx, incoming)
	if err != nil || result != AnswerOK || !actions.liked {
		t.Fatalf("inbox: %q %v, activity=%v", result, err, actions.liked)
	}
	if err := backend.Done(ctx, "inbox", incoming, result); err != nil {
		t.Fatal(err)
	}

	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer unavailable.Close()
	if _, err := backend.Add(ctx, DeliverQueue, "retry", DeliverJobData{UserID: "actor", Content: string(body), To: unavailable.URL + "/inbox"}, queue.Options{Attempts: 2}); err != nil {
		t.Fatal(err)
	}
	job, err = backend.Take(ctx, DeliverQueue)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := delivery.Handle(ctx, job); err == nil {
		t.Fatal("a temporary remote failure was reported as successful")
	} else if errors.Is(err, queue.ErrUnrecoverable) {
		t.Fatalf("a temporary failure was marked unrecoverable: %v", err)
	} else if retry, failErr := backend.Fail(ctx, DeliverQueue, job, err.Error(), false); failErr != nil || !retry {
		t.Fatalf("temporary failure was not retried: retry=%v, error=%v", retry, failErr)
	}
	counts, err := backend.Counts(ctx, DeliverQueue)
	if err != nil || counts.Delayed != 1 {
		t.Fatalf("failed delivery not held for retry: %+v, %v", counts, err)
	}
}
