/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/queue"
)

// TestTheFailureOfADeliveryIsRetriedOrGivenUp checks which failures of a
// delivery wait for another attempt and which give the job up.
//
// A job that waits for an attempt that cannot succeed holds a worker of the
// queue and keeps the failure of the other instance out of the log of the
// instance, and a job that is given up for a failure that may pass is an
// activity that the other instance never receives.
func TestTheFailureOfADeliveryIsRetriedOrGivenUp(t *testing.T) {
	processor := &DeliveryProcessor{}

	shared := DeliverJobData{To: "https://remote.example/inbox", IsSharedInbox: true}
	inbox := DeliverJobData{To: "https://remote.example/users/actor/inbox"}

	cases := []struct {
		name          string
		data          DeliverJobData
		failure       error
		unrecoverable bool
	}{
		{
			name:          "the server of the other instance failed",
			data:          shared,
			failure:       &StatusError{StatusCode: http.StatusServiceUnavailable, Message: "the server is away"},
			unrecoverable: false,
		},
		{
			name:          "the other instance asks the instance to slow down",
			data:          shared,
			failure:       &StatusError{StatusCode: http.StatusTooManyRequests, Message: "too many requests"},
			unrecoverable: false,
		},
		{
			name:          "the network of the other instance failed",
			data:          shared,
			failure:       errors.New("dial tcp 192.0.2.1:443: connect: connection refused"),
			unrecoverable: false,
		},
		{
			name:          "the other instance refused the request",
			data:          shared,
			failure:       &StatusError{StatusCode: http.StatusBadRequest, Message: "the activity is malformed"},
			unrecoverable: true,
		},
		{
			name:          "the inbox of the other instance is not there",
			data:          shared,
			failure:       &StatusError{StatusCode: http.StatusNotFound, Message: "the inbox is not there"},
			unrecoverable: true,
		},
		{
			name:          "the shared inbox of the other instance answered the gone",
			data:          shared,
			failure:       &StatusError{StatusCode: http.StatusGone, Message: "the instance is gone"},
			unrecoverable: true,
		},
		{
			name:          "the inbox of the account answered the gone",
			data:          inbox,
			failure:       &StatusError{StatusCode: http.StatusGone, Message: "the account is gone"},
			unrecoverable: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			failure := processor.failureOf(c.data, c.failure)
			if failure == nil {
				t.Fatal("the failure of the delivery was answered with nothing")
			}

			if got := errors.Is(failure, queue.ErrUnrecoverable); got != c.unrecoverable {
				t.Fatalf("the failure is given up: %v, want %v (the failure is %v)", got, c.unrecoverable, failure)
			}
		})
	}
}

// TestTheDeliveryOfAnActivityThatCannotBeReadIsGivenUp checks that a job
// whose data cannot be read is given up at once rather than waited for.
func TestTheDeliveryOfAnActivityThatCannotBeReadIsGivenUp(t *testing.T) {
	processor := &DeliveryProcessor{Requests: failingRequester{}}

	_, err := processor.Handle(context.Background(), &queue.Job{
		ID:   "broken",
		Data: []byte(`{"to": 1}`),
	})
	if !errors.Is(err, queue.ErrUnrecoverable) {
		t.Fatalf("the job whose data cannot be read answered with %v, want the failure that is given up", err)
	}
}

// TestTheDeliveryOfAnAddressWithoutAHostIsGivenUp checks that a delivery to
// an address that names no host is given up rather than waited for.
func TestTheDeliveryOfAnAddressWithoutAHostIsGivenUp(t *testing.T) {
	processor := &DeliveryProcessor{Requests: failingRequester{}}

	_, err := processor.Handle(context.Background(), &queue.Job{
		ID:   "no-host",
		Data: []byte(`{"to": "https:///inbox", "content": "{}"}`),
	})
	if !errors.Is(err, queue.ErrUnrecoverable) {
		t.Fatalf("the job of an address without a host answered with %v, want the failure that is given up", err)
	}
}

// failingRequester is a sender of the requests of the federation that the
// tests that never reach the network hold.
type failingRequester struct{}

// SignedPostWithDigest reports that the request was not sent.
func (failingRequester) SignedPostWithDigest(context.Context, string, string, []byte, string) error {
	return errors.New("the test sends no request")
}
