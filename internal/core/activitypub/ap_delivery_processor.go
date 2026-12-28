/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The answers of the worker of the delivery.
//
// The upstream backend answers with the text that tells what it did with the
// delivery, and the port keeps the texts of it, so that an operator may read
// the answers of the worker of the upstream backend in the answers of the
// worker of the port.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
const (
	// AnswerDeliverySucceeded tells that the activity was delivered.
	AnswerDeliverySucceeded = "Success"

	// AnswerDeliveryBlocked tells that the instance does not federate with
	// the host of the inbox.
	AnswerDeliveryBlocked = "skip (blocked)"

	// AnswerDeliverySuspended tells that the instance of the other instance
	// suspended the instance.
	AnswerDeliverySuspended = "skip (suspended)"

	// AnswerDeliverySoftwareSuspended tells that the software of the instance
	// of the other instance is suspended.
	AnswerDeliverySoftwareSuspended = "skip (software suspended)"
)

// DeliveryPolicy answers the questions of the worker of the delivery about
// the instances of the federation.
//
// The upstream backend asks the service `UtilityService` and the service
// `FederatedInstanceService` for them, and the port declares them as one
// interface, because the port and the upstream backend reach into the
// database of the instance in different ways.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
type DeliveryPolicy interface {
	// FederationAllowedURI reports whether the instance federates with the
	// host of the address.
	//
	// The upstream backend reads the setting of the federation of the
	// instance and the setting of the blocked hosts of it.
	//
	// Source: packages/backend/src/core/UtilityService.ts
	FederationAllowedURI(ctx context.Context, uri string) (bool, error)

	// SuspendedHosts returns the names of the hosts that suspended the
	// instance.
	//
	// The upstream backend reads them out of the table of the instances of
	// the federation, and it keeps them in the memory of the worker for an
	// hour.
	//
	// Source: packages/backend/src/core/FederatedInstanceService.ts
	SuspendedHosts(ctx context.Context) ([]string, error)

	// SoftwareSuspended reports whether the software of the instance of the
	// other instance is suspended.
	//
	// The upstream backend reads the setting `deliverSuspendedSoftware` of
	// the instance and the name of the software and the version of it of the
	// instance of the other instance.
	//
	// Source: packages/backend/src/core/UtilityService.ts
	SoftwareSuspended(ctx context.Context, softwareName, softwareVersion string) (bool, error)

	// SoftwareOfHost returns the name of the software of the instance of the
	// other instance and the version of it.
	//
	// The upstream backend reads them out of the table of the instances of
	// the federation, and it holds nothing when the instance of the port
	// does not know the instance of the other instance yet.
	//
	// Source: packages/backend/src/core/FederatedInstanceService.ts
	SoftwareOfHost(ctx context.Context, host string) (software string, version string, err error)

	// DeliveryAnswered writes the health of the instance of the other
	// instance down after the delivery to it was answered.
	//
	// The upstream backend reads the row of the instance of the other
	// instance and takes the mark of the instance that does not answer out
	// of it, because the instance answered the delivery of this one.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:85
	DeliveryAnswered(ctx context.Context, host string) error

	// DeliveryFailed writes the health of the instance of the other instance
	// down after the delivery to it failed.
	//
	// The upstream backend marks the instance of the other instance as one
	// that does not answer from the moment of the failure, and it suspends
	// the instance of the other instance for the instance of the port when
	// it has not answered for seven days, because an instance that is away
	// for a week is an instance that the deliveries of this instance wait
	// for in vain.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:110
	DeliveryFailed(ctx context.Context, host string) error

	// SuspendGoneHost suspends the instance of the other instance, because
	// it told the instance that it does not exist any more.
	//
	// The upstream backend writes the state of the suspension `goneSuspended`
	// into the row of the instance of the other instance.
	//
	// The worker of the delivery no longer calls it on the answer of the
	// gone, but the state stays in the table of the instances, and an
	// instance that ran an older build may hold hosts in it: the endpoint
	// that lists and takes the suspension away reads the state through this
	// method of the service of the instances.
	//
	// Source: packages/backend/src/core/FederatedInstanceService.ts
	SuspendGoneHost(ctx context.Context, host string) error

	// InboxAnswered writes the health of the instance of the other instance
	// down when a signed activity of it reached the instance of the port.
	//
	// The upstream backend reads the row of the instance of the other
	// instance, and it writes the moment the activity of it arrived into the
	// row, takes the mark of the instance that does not answer out of it and
	// takes the instance out of the suspension that the silence of it brought
	// it into, because an instance that speaks again is an instance that
	// speaks. The instance that the statistics of the instance do not count
	// is read without the register of it, and an instance that is in no row
	// is an instance that the activity of it names nothing about. The chart
	// of the instances of the federation holds the request of it too, when
	// the charts of the federation are counted.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:232
	InboxAnswered(ctx context.Context, host string) error

	// InstanceRequestRecorded writes the outcome of a delivery down into the
	// chart of the instances of the federation.
	//
	// The upstream backend writes the outcome into the row of the chart of
	// the instance of the other instance when the instance holds the row of
	// it, because a chart of an instance that the instance of the port does
	// not know is a chart of nothing.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:104
	InstanceRequestRecorded(ctx context.Context, host string, succeeded bool) error
}

// DeliveryRequester signs the requests of the federation.
//
// The upstream backend signs them with the service `ApRequestService`, and
// the port declares the part of it that the worker of the delivery needs as
// an interface, because the port and the upstream backend hold the key of the
// account in different ways.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
type DeliveryRequester interface {
	// SignedPostWithDigest sends a document of the federation to the inbox of
	// another instance, with the digest of the body that the caller named.
	//
	// Source: packages/backend/src/core/activitypub/ApRequestService.ts
	SignedPostWithDigest(ctx context.Context, userID string, target string, body []byte, digest string) error
}

// DeliveryProcessor carries out the deliveries of the instance.
//
// The upstream backend carries them out with the service
// `DeliverProcessorService`, which refuses the deliveries that the instance
// must not make, signs the request of the delivery and sends it to the inbox
// of the other instance.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
type DeliveryProcessor struct {
	// Policy answers the questions of the processor about the instances of
	// the federation.
	Policy DeliveryPolicy

	// Requests signs the requests of the delivery.
	Requests DeliveryRequester

	// Metadata reads the metadata of the instances of the federation anew.
	//
	// A nil value means that the metadata of the instances of the federation
	// is not read at all, and the row of an instance holds the readings of it
	// from before then.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:100
	Metadata InstanceMetadataRefresher

	// Logger writes the notices of the processor.
	Logger *Logger
}

// Handle carries out one delivery of the queue of the delivery.
//
// The upstream backend takes the data of the job of the delivery out of it,
// and it refuses the delivery when the instance does not federate with the
// host of the inbox, and when the instance of the other instance suspended
// the instance.
//
// A refusal of the other instance that may not pass is given up at once, so
// that the job does not wait for an attempt that cannot succeed, and a
// refusal of the server of the other instance waits for its next attempt.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
func (p *DeliveryProcessor) Handle(ctx context.Context, job *queue.Job) (string, error) {
	if p == nil || p.Requests == nil {
		return "", newAPError("the service of the requests of the federation is missing")
	}

	var data DeliverJobData
	if err := json.Unmarshal(job.Data, &data); err != nil {
		// The data of the job that cannot be read is never read again, so the
		// job is given up at once.
		return "", fmt.Errorf("%w: %w", queue.ErrUnrecoverable, err)
	}

	host, err := hostOfDelivery(data.To)
	if err != nil {
		return "", fmt.Errorf("%w: %w", queue.ErrUnrecoverable, err)
	}

	if p.Policy != nil {
		allowed, err := p.Policy.FederationAllowedURI(ctx, data.To)
		if err != nil {
			return "", err
		}
		if !allowed {
			return AnswerDeliveryBlocked, nil
		}

		suspended, err := p.Policy.SuspendedHosts(ctx)
		if err != nil {
			return "", err
		}
		if containsHost(suspended, host) {
			// A skipped delivery is counted as carried out, so without this
			// notice a host that the instance suspended is a host that
			// nothing ever reaches again and nothing ever reports.
			p.Logger.Warn("the delivery was skipped, the host is suspended",
				"host", host, "inbox", data.To, "answer", AnswerDeliverySuspended)
			return AnswerDeliverySuspended, nil
		}

		// The upstream backend refuses the delivery when the software of the
		// instance of the other instance is suspended by the moderators of
		// this instance.
		software, version, err := p.Policy.SoftwareOfHost(ctx, host)
		if err != nil {
			return "", err
		}
		if software != "" {
			softwareSuspended, err := p.Policy.SoftwareSuspended(ctx, software, version)
			if err != nil {
				return "", err
			}
			if softwareSuspended {
				return AnswerDeliverySoftwareSuspended, nil
			}
		}
	}

	if err := p.Requests.SignedPostWithDigest(ctx, data.UserID, data.To, []byte(data.Content), data.Digest); err != nil {
		// The account that queued the delivery was deleted before the job ran.
		// Retrying cannot succeed, and the remote instance did not fail.
		if errors.Is(err, errAccountKeyMissing) {
			return "", fmt.Errorf("%w: %w", queue.ErrUnrecoverable, err)
		}
		p.recordFailureOf(ctx, host, err)
		p.recordDeliveryCharts(ctx, host, false)
		return "", p.failureOf(data, err)
	}

	// The upstream backend counts the delivery in the chart of the federation
	// and in the chart of the instance of the other instance, beside the
	// counter of the requests of the federation that the sender of the
	// requests holds.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:87
	p.recordDeliveryCharts(ctx, host, true)

	// The upstream backend takes the mark of the instance that does not
	// answer out of the row of the instance of the other instance when the
	// delivery reached it, because the instance answered this time.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:85
	if p.Policy != nil {
		if err := p.Policy.DeliveryAnswered(ctx, host); err != nil {
			slog.Default().Warn("ap: write the health of the instance of the delivery down", "host", host, "error", err)
		}
	}

	// The upstream backend reads the metadata of the instance of the other
	// instance anew when the delivery reached it, because the software of it
	// may have changed since the last reading of it.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:100
	if p.Metadata != nil {
		p.Metadata.RefreshIfStale(ctx, host)
	}

	return AnswerDeliverySucceeded, nil
}

// recordDeliveryCharts writes the outcome of a delivery down into the charts
// of the federation, and it writes the failure of the writing alone, because
// a counter that was not written down is a counter that an operator misses,
// not a delivery that the instance lost.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:87
func (p *DeliveryProcessor) recordDeliveryCharts(ctx context.Context, host string, succeeded bool) {
	commitFederationDelivered(ctx, host, succeeded)
	if p.Policy == nil {
		return
	}
	if err := p.Policy.InstanceRequestRecorded(ctx, host, succeeded); err != nil {
		p.Logger.Warn("ap: write the counter of the instance of the delivery down", "host", host, "error", err)
	}
}

// goneOf tells whether the other instance told the instance that it is gone.
//
// The upstream backend refuses the delivery when the shared inbox of the
// other instance answers with the status of the gone, because the other
// instance told the instance that it does not exist any more.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
func goneOf(data DeliverJobData, status *StatusError) bool {
	return data.IsSharedInbox && status.StatusCode == http.StatusGone
}

// failureOf turns the failure of a delivery into the failure of the job of
// it.
//
// The upstream backend gives the job up at once when the other instance
// refuses it with a status of the client that may not pass, and it lets the
// job wait for its next attempt when the other instance refuses it with a
// status of the server.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
func (p *DeliveryProcessor) failureOf(data DeliverJobData, err error) error {
	var status *StatusError
	if !errors.As(err, &status) {
		// The failure that is not a refusal of the other instance is a
		// failure of the network of it, and the job waits for its next
		// attempt.
		return err
	}

	if status.IsRetryable() {
		// The upstream backend lets the job wait for its next attempt, and
		// the delay of the wait grows with the number of the attempts that
		// were made.
		return fmt.Errorf("%d %s", status.StatusCode, status.Message)
	}

	// The upstream backend suspends the instance of the other instance when
	// the shared inbox of it answers with the status of the gone, because
	// the other instance told the instance that it does not exist any more.
	//
	// The port does not take the answer at its word: a shared inbox that
	// answers with the gone once has told the instance nothing that a proxy,
	// a rewrite or a migration could not have told it, and a host that is
	// suspended for it never delivers again, silently and without a failure
	// that the log would show. The failure stays a failure of the attempt,
	// so the job is given up after its attempts, and the host is named in
	// the log, so that an operator who sees the host go silent can read why.
	if goneOf(data, status) {
		goneHost, _ := hostOfDelivery(data.To)
		p.Logger.Warn("the shared inbox of the other instance answered with the gone",
			"host", goneHost, "inbox", data.To, "status", status.StatusCode)
		return fmt.Errorf("%w: %s answered the gone", queue.ErrUnrecoverable, goneHost)
	}

	return fmt.Errorf("%w: %d %s", queue.ErrUnrecoverable, status.StatusCode, status.Message)
}

// recordFailureOf writes the health of the instance of the delivery down
// when the delivery to it failed, and it logs the failure of the writing
// alone, because a delivery that failed is recorded however the writing of
// the health of the instance of it goes.
func (p *DeliveryProcessor) recordFailureOf(ctx context.Context, host string, _ error) {
	if p.Policy == nil {
		return
	}
	if err := p.Policy.DeliveryFailed(ctx, host); err != nil {
		slog.Default().Warn("ap: write the health of the instance of the delivery down", "host", host, "error", err)
	}
}

// hostOfDelivery returns the name of the host of the inbox of the delivery.
//
// The upstream backend reads it out of the address of the inbox with the
// class `URL` of the runtime of Node, and the property `host` of it keeps the
// port of the address. The setting of the federation names a host with the
// port when the instance listens on one that is not the default of the
// scheme, so a name that lost the port matches no line of the setting, and
// every delivery to such an instance is blocked.
//
// Source: packages/backend/src/core/UtilityService.ts (extractDbHost)
func hostOfDelivery(to string) (string, error) {
	parsed, err := url.Parse(to)
	if err != nil {
		return "", fmt.Errorf("read the address of the inbox: %w", err)
	}
	if parsed.Host == "" {
		return "", errors.New("the address of the inbox holds no host")
	}
	return parsed.Host, nil
}

// containsHost reports whether the list of the hosts holds the host.
//
// The upstream backend compares the name of the host with the names of the
// list in the punycode, and it compares them without regard to the case of
// them.
//
// Source: packages/backend/src/core/UtilityService.ts
func containsHost(hosts []string, host string) bool {
	puny := federatedinstance.ToPuny(host)
	for _, candidate := range hosts {
		if federatedinstance.ToPuny(candidate) == puny {
			return true
		}
	}
	return false
}

// SQLDeliveryPolicy answers the questions of the worker of the delivery
// about the instances of the federation.
//
// The upstream backend reads them out of the settings of the instance and out
// of the table of the instances of the federation, and the port reads them
// with the queries of this file.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
type SQLDeliveryPolicy struct {
	// Pool is the database connection pool of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Host is the name of the host of the instance.
	//
	// The upstream backend reads the name of the host of the instance out of
	// the configuration of it, and it compares the name of the host of an
	// address with it in the punycode.
	//
	// Source: packages/backend/src/core/UtilityService.ts
	Host string

	// inboxHealthMu guards the map of the writes of the health of the inbox.
	//
	// The upstream backend holds the writes of the health of the inbox in the
	// queue that folds the writes of one instance together, and the port
	// holds the moment of the last write of every instance in the memory of
	// the process instead.
	//
	// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:43
	inboxHealthMu sync.Mutex

	// inboxHealthWritten holds the moment of the last write of the health of
	// the inbox of every instance, by the identifier of the row of it.
	inboxHealthWritten map[string]time.Time
}

// FederationAllowedURI reports whether the instance federates with the host
// of the address.
//
// The upstream backend refuses the address of an instance that the setting of
// the federation of the instance forbids, and it refuses the address of an
// instance that the setting of the blocked hosts of the instance names.
//
// Source: packages/backend/src/core/UtilityService.ts
func (p *SQLDeliveryPolicy) FederationAllowedURI(ctx context.Context, uri string) (bool, error) {
	host, err := hostOfDelivery(uri)
	if err != nil {
		return false, err
	}

	settings, err := meta.Load(ctx, p.Pool)
	if err != nil {
		return false, err
	}

	// The upstream backend lets the instance deliver to itself, whatever the
	// setting of the federation of the instance says.
	if p.Host != "" && federatedinstance.ToPuny(host) == federatedinstance.ToPuny(p.Host) {
		return true, nil
	}

	switch settings.Federation {
	case "none":
		return false, nil
	case "specified":
		if !anyHostEndsWith(settings.FederationHosts, host) {
			return false, nil
		}
	}

	return !anyHostEndsWith(settings.BlockedHosts, host), nil
}

// SuspendedHosts returns the names of the hosts that suspended the instance.
//
// The upstream backend reads them out of the table of the instances of the
// federation, and it keeps the ones whose state of the suspension is not
// `none`.
//
// Source: packages/backend/src/core/FederatedInstanceService.ts
func (p *SQLDeliveryPolicy) SuspendedHosts(ctx context.Context) ([]string, error) {
	hosts, err := queriesOf(p.Pool, p.Queries).FederationSuspendedHosts(ctx)
	if err != nil {
		return nil, fmt.Errorf("activitypub: read the suspended instances: %w", err)
	}

	return hosts, nil
}

// SoftwareOfHost returns the name of the software of the instance of the
// other instance and the version of it.
//
// The upstream backend reads them out of the table of the instances of the
// federation, and it holds nothing when the instance of the port does not
// know the instance of the other instance yet.
//
// Source: packages/backend/src/core/FederatedInstanceService.ts
func (p *SQLDeliveryPolicy) SoftwareOfHost(ctx context.Context, host string) (string, string, error) {
	instance, err := queriesOf(p.Pool, p.Queries).InstanceOfHost(ctx, federatedinstance.ToPuny(host))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", nil
		}
		return "", "", fmt.Errorf("activitypub: read the software of the other instance: %w", err)
	}

	out := ""
	if instance.SoftwareName != nil {
		out = *instance.SoftwareName
	}
	release := ""
	if instance.SoftwareVersion != nil {
		release = *instance.SoftwareVersion
	}

	return out, release, nil
}

// SuspendGoneHost suspends the instance of the other instance, because it
// told the instance that it does not exist any more.
//
// The upstream backend writes the state of the suspension `goneSuspended`
// into the row of the instance of the other instance, and it records the
// instance of the other instance when the instance of the port does not know
// it yet.
//
// Source: packages/backend/src/core/FederatedInstanceService.ts
func (p *SQLDeliveryPolicy) SuspendGoneHost(ctx context.Context, host string) error {
	instances := federatedinstance.NewService(p.Pool, p.Queries)

	instance, err := instances.FetchOrRegister(ctx, host)
	if err != nil {
		return err
	}

	return instances.Update(ctx, instance.ID, map[string]any{
		"suspensionState": "goneSuspended",
	})
}

// autoSuspendAfterNotResponding is the time that an instance of another
// instance may stay away before the instance of the port suspends it, and
// the deliveries of the instance wait for it no more.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:121
const autoSuspendAfterNotResponding = 7 * 24 * time.Hour

// DeliveryAnswered takes the mark of the instance that does not answer out
// of the row of the instance of the other instance, because the delivery to
// it was answered.
//
// The upstream backend reads the row of the instance of the other instance
// before the delivery is made, and it takes the mark out when the instance
// holds it. The instance that the statistics of the instance do not count
// is read without the register of it, and an instance that is in no row is
// an instance that the answer of it names nothing about.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:85
func (p *SQLDeliveryPolicy) DeliveryAnswered(ctx context.Context, host string) error {
	instance, err := p.healthInstance(ctx, federatedinstance.ToPuny(host))
	if err != nil || instance == nil {
		return err
	}
	if !instance.IsNotResponding {
		return nil
	}

	return federatedinstance.NewService(p.Pool, p.Queries).Update(ctx, instance.ID, map[string]any{
		"isNotResponding":    false,
		"notRespondingSince": nil,
	})
}

// DeliveryFailed marks the instance of the other instance as one that does
// not answer from the moment of the failure, and it suspends it for the
// instance of the port when it has not answered for seven days.
//
// The upstream backend writes the mark of the failure into the row of the
// instance even when the statistics of the instance do not count it, and it
// registers the instance for that, because an instance that fails the
// deliveries of this instance is an instance the instance holds all the
// same.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:110
func (p *SQLDeliveryPolicy) DeliveryFailed(ctx context.Context, host string) error {
	instances := federatedinstance.NewService(p.Pool, p.Queries)
	instance, err := instances.FetchOrRegister(ctx, federatedinstance.ToPuny(host))
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	switch {
	case !instance.IsNotResponding:
		return instances.Update(ctx, instance.ID, map[string]any{
			"isNotResponding":    true,
			"notRespondingSince": now,
		})
	case instance.NotRespondingSince == nil:
		return instances.Update(ctx, instance.ID, map[string]any{
			"notRespondingSince": now,
		})
	case instance.SuspensionState == "none" &&
		instance.NotRespondingSince.Before(now.Add(-autoSuspendAfterNotResponding)):
		return instances.Update(ctx, instance.ID, map[string]any{
			"suspensionState": "autoSuspendedForNotResponding",
		})
	}
	return nil
}

// inboxHealthWindow is the time that the writes of the health of the inbox of
// an instance wait between them.
//
// The upstream backend folds the writes of the health of the inbox of one
// instance together, and it writes them five minutes after the first one, so
// that an instance of the federation that is busy with the activities of it
// does not write the same words into the row of itself with every one of
// them. The port holds the moment of the last write of every instance in the
// memory of the process, and it writes the health of the inbox of an instance
// once in the window all the same.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:62
const inboxHealthWindow = 5 * time.Minute

// inboxHealthDue tells whether the health of the inbox of an instance is due
// for a write, and it keeps the moment of the write when it is, so that the
// writes that follow in the window wait for the next one.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:279
func (p *SQLDeliveryPolicy) inboxHealthDue(id string) bool {
	p.inboxHealthMu.Lock()
	defer p.inboxHealthMu.Unlock()

	now := time.Now()
	if last, ok := p.inboxHealthWritten[id]; ok && now.Sub(last) < inboxHealthWindow {
		return false
	}
	if p.inboxHealthWritten == nil {
		p.inboxHealthWritten = map[string]time.Time{}
	} else if len(p.inboxHealthWritten) > 4096 {
		// The instances of the federation that went away hold their moments
		// in the memory no longer than the window of the writes, so a map
		// that grew past the instances of a busy federation is a map that
		// holds the ones that are written out of the window, and those are
		// taken away.
		for key, last := range p.inboxHealthWritten {
			if now.Sub(last) >= inboxHealthWindow {
				delete(p.inboxHealthWritten, key)
			}
		}
	}
	p.inboxHealthWritten[id] = now
	return true
}

// InboxAnswered writes the health of the instance of the other instance down
// when a signed activity of it reached the instance of the port.
//
// The upstream backend reads the row of the instance of the other instance in
// the moment that follows the receipt of the activity, and it writes the
// moment of the receipt into the row, the answer of the instance into it and
// the taking of the suspension of the silence into it, and it holds the
// request of it in the chart of the instances of the federation when the
// charts of the federation are counted.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts:232
func (p *SQLDeliveryPolicy) InboxAnswered(ctx context.Context, host string) error {
	settings, err := meta.Load(ctx, p.Pool)
	if err != nil {
		return err
	}

	instances := federatedinstance.NewService(p.Pool, p.Queries)
	var instance *federatedinstance.Instance
	if settings != nil && settings.EnableStatsForFederatedInstances {
		instance, err = instances.FetchOrRegister(ctx, host)
	} else {
		instance, err = instances.Fetch(ctx, host)
	}
	if err != nil || instance == nil {
		return err
	}

	if settings != nil && settings.EnableChartsForFederatedInstances {
		group := instance.Host
		commit := chart.Commit{Amounts: map[string]int{"requests.received": 1}}
		if err := chart.NewCounter(p.Pool, chart.Instance).Commit(ctx, commit, &group); err != nil {
			slog.Default().Warn("ap: write the counter of the instance of the inbox down", "host", instance.Host, "error", err)
		}
	}

	if !p.inboxHealthDue(instance.ID) {
		return nil
	}

	sets := map[string]any{
		"latestRequestReceivedAt": time.Now().UTC(),
		"isNotResponding":         false,
	}
	if instance.SuspensionState == "autoSuspendedForNotResponding" {
		// An instance that the instance of the port suspended because it did
		// not answer the deliveries of it speaks again, and the instance of
		// the port trusts it again.
		sets["suspensionState"] = "none"
	}
	return instances.Update(ctx, instance.ID, sets)
}

// InstanceRequestRecorded writes the outcome of a delivery down into the
// chart of the instances of the federation.
//
// The upstream backend writes the outcome into the row of the chart of the
// instance of the other instance when the instance holds the row of it. The
// instance of a delivery that failed holds a row always, because the writer
// of the health of the failures registers the instance before the chart is
// written, and the instance of a delivery that was answered holds no row when
// the statistics of the instance do not count it and the instance of the
// other instance is unknown to the port.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:104
func (p *SQLDeliveryPolicy) InstanceRequestRecorded(ctx context.Context, host string, succeeded bool) error {
	settings, err := meta.Load(ctx, p.Pool)
	if err != nil {
		return err
	}
	if settings == nil || !settings.EnableChartsForFederatedInstances {
		return nil
	}

	instance, err := queriesOf(p.Pool, p.Queries).InstanceOfHost(ctx, federatedinstance.ToPuny(host))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("activitypub: read the instance of the delivery: %w", err)
	}

	counter := "requests.failed"
	if succeeded {
		counter = "requests.succeeded"
	}
	group := instance.Host
	commit := chart.Commit{Amounts: map[string]int{counter: 1}}
	return chart.NewCounter(p.Pool, chart.Instance).Commit(ctx, commit, &group)
}

// healthInstance reads the row of the instance of the other instance for
// the health of it, and it answers with nothing when the statistics of the
// instance do not count the instances of the other instances or when the
// instance of the other instance is in no row.
func (p *SQLDeliveryPolicy) healthInstance(ctx context.Context, host string) (*federatedinstance.Instance, error) {
	settings, err := meta.Load(ctx, p.Pool)
	if err != nil {
		return nil, err
	}
	if settings == nil || !settings.EnableStatsForFederatedInstances {
		return nil, nil
	}
	return federatedinstance.NewService(p.Pool, p.Queries).Fetch(ctx, host)
}

// SoftwareSuspended reports whether the software of the instance of the
// other instance is suspended.
//
// The upstream backend reads the setting `deliverSuspendedSoftware` of the
// instance, which holds the names of the software and the ranges of the
// versions of them, and it holds the version of the software of the other
// instance.
//
// The upstream backend reads the ranges of the versions with the package
// `semver` of the runtime of Node, and the port reads only the range that
// names every version, because the port holds no library of the versions.
//
// Source: packages/backend/src/core/UtilityService.ts
func (p *SQLDeliveryPolicy) SoftwareSuspended(ctx context.Context, softwareName, _ string) (bool, error) {
	if softwareName == "" {
		return false, nil
	}

	settings, err := meta.LoadAdmin(ctx, p.Queries)
	if err != nil {
		return false, err
	}

	entries, ok := settings["deliverSuspendedSoftware"].([]any)
	if !ok {
		return false, nil
	}

	for _, entry := range entries {
		item, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if name, _ := item["software"].(string); name != softwareName {
			continue
		}
		versionRange, _ := item["versionRange"].(string)
		if strings.TrimSpace(versionRange) == "*" {
			return true, nil
		}
	}

	return false, nil
}

// anyHostEndsWith reports whether one of the hosts of the list is the host
// or a host that the host is a part of.
//
// The upstream backend compares the name of the host with the names of the
// list in the way that a host of the list holds the host of the address, so
// that the setting of the blocked hosts of the instance holds the subdomains
// of the hosts that it names.
//
// Source: packages/backend/src/core/UtilityService.ts
func anyHostEndsWith(hosts []string, host string) bool {
	lower := strings.ToLower(host)
	for _, candidate := range hosts {
		if candidate == "" {
			continue
		}
		if lower == strings.ToLower(candidate) {
			return true
		}
		if strings.HasSuffix(lower, "."+strings.ToLower(candidate)) {
			return true
		}
	}
	return false
}
