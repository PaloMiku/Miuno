/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package federatedinstance reads and writes the rows that hold the state of
// the instances of the federation.
//
// The upstream backend holds the metadata of a remote server in the table
// `instance`, the ActivityPub relay servers in the table `relay`, and the
// public halves of the key pairs of the accounts in the table
// `user_publickey`. The restore migration 0004 puts all three tables back
// into the database, and this package is the part of the port that reads and
// writes them.
//
// The rules of the package are the ones of the upstream services
// `FederatedInstanceService` and `RelayService`
// (packages/backend/src/core/FederatedInstanceService.ts,
// packages/backend/src/core/RelayService.ts).
package federatedinstance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// ErrNoSuchInstance reports that the instance of the federation holds no
// remote server with that host.
//
// The upstream backend throws the error `instance not found` for it
// (packages/backend/src/server/api/endpoints/admin/federation/update-instance.ts).
var ErrNoSuchInstance = errors.New("federatedinstance: no such instance")

// Instance is a row of the instance table.
//
// The upstream backend holds the metadata of a remote server in the model
// `MiInstance`.
//
// Source: packages/backend/src/models/Instance.ts
type Instance struct {
	// ID is the identifier of the row.
	ID string `db:"id"`
	// FirstRetrievedAt is the moment the instance was caught for the first
	// time.
	FirstRetrievedAt time.Time `db:"firstRetrievedAt"`
	// Host is the name of the host of the instance.
	Host string `db:"host"`
	// UsersCount is the number of the accounts of the instance.
	UsersCount int32 `db:"usersCount"`
	// NotesCount is the number of the notes of the instance.
	NotesCount int32 `db:"notesCount"`
	// FollowingCount is the number of follows from this remote instance to
	// local accounts.
	FollowingCount int32 `db:"followingCount"`
	// FollowersCount is the number of follows from local accounts to this
	// remote instance.
	FollowersCount int32 `db:"followersCount"`
	// LatestRequestReceivedAt is the moment the instance sent a request to
	// the instance for the last time.
	LatestRequestReceivedAt *time.Time `db:"latestRequestReceivedAt"`
	// IsNotResponding tells whether the instance answers the requests of the
	// instance.
	IsNotResponding bool `db:"isNotResponding"`
	// SoftwareName is the name of the software of the instance.
	SoftwareName *string `db:"softwareName"`
	// SoftwareVersion is the version of the software of the instance.
	SoftwareVersion *string `db:"softwareVersion"`
	// OpenRegistrations tells whether the instance accepts new accounts.
	OpenRegistrations *bool `db:"openRegistrations"`
	// Name is the name of the instance.
	Name *string `db:"name"`
	// Description is the description of the instance.
	Description *string `db:"description"`
	// MaintainerName is the name of the one that keeps the instance.
	MaintainerName *string `db:"maintainerName"`
	// MaintainerEmail is the address of the mail of the one that keeps the
	// instance.
	MaintainerEmail *string `db:"maintainerEmail"`
	// InfoUpdatedAt is the moment the metadata of the instance was read for
	// the last time.
	InfoUpdatedAt *time.Time `db:"infoUpdatedAt"`
	// SuspensionState tells whether the instance suspended the instance.
	SuspensionState string `db:"suspensionState"`
	// IconURL is the address of the icon of the instance.
	IconURL *string `db:"iconUrl"`
	// ThemeColor is the colour of the theme of the instance.
	ThemeColor *string `db:"themeColor"`
	// FaviconURL is the address of the little icon of the instance.
	FaviconURL *string `db:"faviconUrl"`
	// ModerationNote is the note of the moderators about the instance.
	ModerationNote string `db:"moderationNote"`
	// NotRespondingSince is the moment the instance stopped answering.
	NotRespondingSince *time.Time `db:"notRespondingSince"`
	// IsBubbled tells whether the instance is on the bubble timeline.
	IsBubbled bool `db:"isBubbled"`
}

// instanceOf answers the row of the compiler as the instance the domain
// answers.
func instanceOf(row *sqlc.Instance) *Instance {
	return &Instance{
		ID:                      row.ID,
		FirstRetrievedAt:        row.FirstRetrievedAt.Time,
		Host:                    row.Host,
		UsersCount:              row.UsersCount,
		NotesCount:              row.NotesCount,
		FollowingCount:          row.FollowingCount,
		FollowersCount:          row.FollowersCount,
		LatestRequestReceivedAt: pgtypeOf(row.LatestRequestReceivedAt),
		IsNotResponding:         row.IsNotResponding,
		SoftwareName:            row.SoftwareName,
		SoftwareVersion:         row.SoftwareVersion,
		OpenRegistrations:       row.OpenRegistrations,
		Name:                    row.Name,
		Description:             row.Description,
		MaintainerName:          row.MaintainerName,
		MaintainerEmail:         row.MaintainerEmail,
		InfoUpdatedAt:           pgtypeOf(row.InfoUpdatedAt),
		SuspensionState:         string(row.SuspensionState),
		IconURL:                 row.IconURL,
		ThemeColor:              row.ThemeColor,
		FaviconURL:              row.FaviconURL,
		ModerationNote:          row.ModerationNote,
		NotRespondingSince:      pgtypeOf(row.NotRespondingSince),
		IsBubbled:               row.IsBubbled,
	}
}

// pgtypeOf answers the moment the driver holds, and nothing when it holds
// none.
func pgtypeOf(moment pgtype.Timestamptz) *time.Time {
	if !moment.Valid {
		return nil
	}
	value := moment.Time
	return &value
}

// momentOf answers the moment that the caller of Update named, in the type
// that the compiler of the queries holds, and whether the caller named a
// moment at all.
//
// The caller of Update names a moment as the time of the language or as the
// pointer to it, and it names nothing - the taking of the moment out of the
// row - with nothing. A moment that the caller named in a type that is
// neither of them is not written into the row: the caller named it in a way
// that the change of the row cannot hold, and the change of the row holds the
// moment the row had before it.
func momentOf(value any) (pgtype.Timestamptz, bool) {
	switch moment := value.(type) {
	case pgtype.Timestamptz:
		return moment, true
	case nil:
		return pgtype.Timestamptz{}, true
	case time.Time:
		return pgtype.Timestamptz{Time: moment, Valid: true}, true
	case *time.Time:
		if moment == nil {
			return pgtype.Timestamptz{}, true
		}
		return pgtype.Timestamptz{Time: *moment, Valid: true}, true
	}
	return pgtype.Timestamptz{}, false
}

// Relay is a row of the relay table.
//
// The upstream backend holds the ActivityPub relay servers in the model
// `MiRelay`.
//
// Source: packages/backend/src/models/Relay.ts
type Relay struct {
	// ID is the identifier of the row.
	ID string `db:"id"`
	// Inbox is the address of the inbox of the relay.
	Inbox string `db:"inbox"`
	// Status tells whether the relay asked for the activities of the
	// instance, whether it accepted them, or whether it refused them.
	Status string `db:"status"`
}

// The states of a relay.
//
// The upstream backend names the states of a relay
// (packages/backend/src/models/Relay.ts), and the port uses the same names.
const (
	// RelayAccepted is the state of a relay that accepted the activities of
	// the instance.
	RelayAccepted = "accepted"
	// RelayRejected is the state of a relay that refused the activities of
	// the instance.
	RelayRejected = "rejected"
)

// Service reads and writes the state of the instances of the federation.
//
// The upstream backend holds this state in the services
// `FederatedInstanceService` and `RelayService`, and it keeps it in the
// cache of Redis. The port reads it out of the database every time, because
// the port has no cache of its own yet.
type Service struct {
	queries           *sqlc.Queries
	pool              *db.Pool
	metadataClient    *http.Client
	metadataAllowHTTP bool
	metadataMu        sync.Mutex
	metadataAttempts  map[string]time.Time
	metadataSlots     chan struct{}
	metadataRefresher MetadataRefresher
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries, metadataAttempts: make(map[string]time.Time), metadataSlots: make(chan struct{}, 4)}
}

// Fetch returns the instance of the federation with the given host.
//
// It returns nil when the instance of the federation holds no such remote
// server.
//
// The rules are the ones of the upstream FederatedInstanceService.fetch: the
// host is compared in its punycode form.
//
// Source: packages/backend/src/core/FederatedInstanceService.ts
func (s *Service) Fetch(ctx context.Context, host string) (*Instance, error) {
	row, err := s.queries.InstanceOfHost(ctx, ToPuny(host))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federatedinstance: read the instance: %w", err)
	}
	return instanceOf(&row), nil
}

// FetchOrRegister returns the instance of the federation with the given host,
// and it records the host when the instance of the federation does not know
// it yet.
//
// The rules are the ones of the upstream FederatedInstanceService.fetchOrRegister:
// the host is compared in its punycode form, and a new row holds the moment
// of the present in the column `firstRetrievedAt`.
//
// Source: packages/backend/src/core/FederatedInstanceService.ts
func (s *Service) FetchOrRegister(ctx context.Context, host string) (*Instance, error) {
	puny := ToPuny(host)

	instance, err := s.Fetch(ctx, puny)
	if err != nil {
		return nil, err
	}
	if instance != nil {
		return instance, nil
	}

	now := sqlc.Now()
	id := mid.AID(now.Time)

	row, err := s.queries.InstanceCreate(ctx, sqlc.InstanceCreateParams{
		ID:               id,
		FirstRetrievedAt: now,
		Host:             puny,
	})
	if err != nil {
		return nil, fmt.Errorf("federatedinstance: record the instance: %w", err)
	}
	return instanceOf(&row), nil
}

// ListOptions describes a request for a list of the instances of the
// federation.
type ListOptions struct {
	// Host narrows the list to the instances whose host holds the text.
	Host *string
	// Blocked keeps only the instances the instance does not federate with,
	// or only the ones it does federate with.
	//
	// A nil value keeps them all.
	Blocked *bool
	// Bubble keeps only the instances on the bubble timeline, or only the ones
	// that are not.
	//
	// A nil value keeps them all.
	Bubble *bool
	// NotResponding keeps only the instances that do not answer, or only the
	// ones that do.
	//
	// A nil value keeps them all.
	NotResponding *bool
	// Suspended keeps only the instances that suspended the instance, or
	// only the ones that did not.
	//
	// A nil value keeps them all.
	Suspended *bool
	// Silenced keeps only the instances whose accounts are silenced, or only
	// the ones whose accounts are not.
	//
	// A nil value keeps them all.
	Silenced *bool
	// Federating keeps only the instances that federate with the instance in
	// one way or in the other, or only the ones that do not.
	//
	// A nil value keeps them all.
	Federating *bool
	// Subscribing keeps only the instances that follow the instance, or only
	// the ones that do not.
	//
	// A nil value keeps them all.
	Subscribing *bool
	// Publishing keeps only the instances that the instance follows, or only
	// the ones that it does not.
	//
	// A nil value keeps them all.
	Publishing *bool
	// Sort names the column the list is ordered by.
	Sort string
	// Limit is the number of the instances the list holds.
	Limit int
	// Offset is the number of the instances the list leaves out.
	Offset int
}

// List returns the instances of the federation that match the options.
//
// The rules are the ones of the upstream federation/instances endpoint: the
// list is ordered by the column that the sort names, and the filters of the
// options narrow it down.
//
// Source: packages/backend/src/server/api/endpoints/federation/instances.ts
func (s *Service) List(ctx context.Context, opts ListOptions) ([]*Instance, error) {
	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	if opts.Silenced != nil && *opts.Silenced && len(settings.SilencedHosts) == 0 {
		return nil, nil
	}

	var hostPattern *string
	if opts.Host != nil && *opts.Host != "" {
		pattern := "%" + likeEscape(strings.ToLower(*opts.Host)) + "%"
		hostPattern = &pattern
	}
	params := sqlc.InstanceListDefaultParams{
		HostPattern: hostPattern, Blocked: opts.Blocked, BlockedHosts: settings.BlockedHosts,
		Bubble: opts.Bubble, BubbleInstances: settings.BubbleInstances,
		NotResponding: opts.NotResponding, Suspended: opts.Suspended,
		Silenced: opts.Silenced, SilencedHosts: settings.SilencedHosts,
		Federating: opts.Federating, Subscribing: opts.Subscribing, Publishing: opts.Publishing,
		PageLimit: int64(opts.Limit), PageOffset: int64(opts.Offset),
	}
	var rows []sqlc.Instance
	switch opts.Sort {
	case "+pubSub":
		rows, err = s.queries.InstanceListPubSubDesc(ctx, sqlc.InstanceListPubSubDescParams(params))
	case "-pubSub":
		rows, err = s.queries.InstanceListPubSubAsc(ctx, sqlc.InstanceListPubSubAscParams(params))
	case "+notes":
		rows, err = s.queries.InstanceListNotesDesc(ctx, sqlc.InstanceListNotesDescParams(params))
	case "-notes":
		rows, err = s.queries.InstanceListNotesAsc(ctx, sqlc.InstanceListNotesAscParams(params))
	case "+users":
		rows, err = s.queries.InstanceListUsersDesc(ctx, sqlc.InstanceListUsersDescParams(params))
	case "-users":
		rows, err = s.queries.InstanceListUsersAsc(ctx, sqlc.InstanceListUsersAscParams(params))
	case "+following":
		rows, err = s.queries.InstanceListFollowingDesc(ctx, sqlc.InstanceListFollowingDescParams(params))
	case "-following":
		rows, err = s.queries.InstanceListFollowingAsc(ctx, sqlc.InstanceListFollowingAscParams(params))
	case "+followers":
		rows, err = s.queries.InstanceListFollowersDesc(ctx, sqlc.InstanceListFollowersDescParams(params))
	case "-followers":
		rows, err = s.queries.InstanceListFollowersAsc(ctx, sqlc.InstanceListFollowersAscParams(params))
	case "+firstRetrievedAt":
		rows, err = s.queries.InstanceListFirstRetrievedDesc(ctx, sqlc.InstanceListFirstRetrievedDescParams(params))
	case "-firstRetrievedAt":
		rows, err = s.queries.InstanceListFirstRetrievedAsc(ctx, sqlc.InstanceListFirstRetrievedAscParams(params))
	case "+latestRequestReceivedAt":
		rows, err = s.queries.InstanceListLatestRequestDesc(ctx, sqlc.InstanceListLatestRequestDescParams(params))
	case "-latestRequestReceivedAt":
		rows, err = s.queries.InstanceListLatestRequestAsc(ctx, sqlc.InstanceListLatestRequestAscParams(params))
	default:
		rows, err = s.queries.InstanceListDefault(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("federatedinstance: read the instances: %w", err)
	}
	out := make([]*Instance, 0, len(rows))
	for i := range rows {
		out = append(out, instanceOf(&rows[i]))
	}
	return out, nil
}

// Update changes the state of the instance of the federation with the given
// identifier.
//
// The rules are the ones of the upstream FederatedInstanceService.update: only
// the fields that the caller named change.
//
// Source: packages/backend/src/core/FederatedInstanceService.ts
func (s *Service) Update(ctx context.Context, id string, sets map[string]any) error {
	if len(sets) == 0 {
		return nil
	}

	params := sqlc.InstanceUpdateParams{ID: id}

	for name, value := range sets {
		switch name {
		case "suspensionState":
			params.GivenSuspensionState = true
			if text, ok := value.(string); ok {
				state := sqlc.InstanceSuspensionstateEnum(text)
				params.SuspensionState = &state
			}
		case "moderationNote":
			params.GivenModerationNote = true
			if text, ok := value.(string); ok {
				params.ModerationNote = &text
			}
		case "softwareName":
			params.GivenSoftwareName = true
			if text, ok := value.(string); ok {
				params.SoftwareName = &text
			}
		case "softwareVersion":
			params.GivenSoftwareVersion = true
			if text, ok := value.(string); ok {
				params.SoftwareVersion = &text
			}
		case "infoUpdatedAt":
			params.GivenInfoUpdatedAt = true
			if moment, ok := momentOf(value); ok {
				params.InfoUpdatedAt = moment
			}
		case "isNotResponding":
			params.GivenIsNotResponding = true
			if flag, ok := value.(bool); ok {
				params.IsNotResponding = &flag
			}
		case "notRespondingSince":
			params.GivenNotRespondingSince = true
			if moment, ok := momentOf(value); ok {
				params.NotRespondingSince = moment
			}
		case "usersCount":
			params.GivenUsersCount = true
			if count, ok := value.(int32); ok {
				params.UsersCount = &count
			}
		case "notesCount":
			params.GivenNotesCount = true
			if count, ok := value.(int32); ok {
				params.NotesCount = &count
			}
		case "followingCount":
			params.GivenFollowingCount = true
			if count, ok := value.(int32); ok {
				params.FollowingCount = &count
			}
		case "followersCount":
			params.GivenFollowersCount = true
			if count, ok := value.(int32); ok {
				params.FollowersCount = &count
			}
		case "name":
			params.GivenName = true
			if text, ok := value.(string); ok {
				params.Name = &text
			}
		case "description":
			params.GivenDescription = true
			if text, ok := value.(string); ok {
				params.Description = &text
			}
		case "maintainerName":
			params.GivenMaintainerName = true
			if text, ok := value.(string); ok {
				params.MaintainerName = &text
			}
		case "maintainerEmail":
			params.GivenMaintainerEmail = true
			if text, ok := value.(string); ok {
				params.MaintainerEmail = &text
			}
		case "openRegistrations":
			params.GivenOpenRegistrations = true
			if flag, ok := value.(bool); ok {
				params.OpenRegistrations = &flag
			}
		case "iconUrl":
			params.GivenIconURL = true
			if text, ok := value.(string); ok {
				params.IconURL = &text
			}
		case "themeColor":
			params.GivenThemeColor = true
			if text, ok := value.(string); ok {
				params.ThemeColor = &text
			}
		case "faviconUrl":
			params.GivenFaviconURL = true
			if text, ok := value.(string); ok {
				params.FaviconURL = &text
			}
		case "latestRequestReceivedAt":
			params.GivenLatestRequestReceivedAt = true
			if moment, ok := momentOf(value); ok {
				params.LatestRequestReceivedAt = moment
			}
		case "firstRetrievedAt":
			params.GivenFirstRetrievedAt = true
			if moment, ok := momentOf(value); ok {
				params.FirstRetrievedAt = moment
			}
		}
	}

	if err := s.queries.InstanceUpdate(ctx, params); err != nil {
		return fmt.Errorf("federatedinstance: change the instance: %w", err)
	}
	return nil
}

// Pack renders the instance of the federation as the upstream backend renders
// it.
//
// The rules are the ones of the upstream InstanceEntityService.pack: the note
// of the moderators is only shown to a moderator, and the state of the
// suspension is the state of the column when the software of the instance is
// not suspended.
//
// Source: packages/backend/src/core/entities/InstanceEntityService.ts
func (s *Service) Pack(ctx context.Context, instance *Instance, iAmModerator bool) (map[string]any, error) {
	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}

	return packInstance(instance, settings, iAmModerator), nil
}

// packInstance renders an instance against a loaded copy of the instance
// settings.
func packInstance(instance *Instance, settings *meta.Meta, iAmModerator bool) map[string]any {
	moderationNote := any(nil)
	if iAmModerator {
		moderationNote = instance.ModerationNote
	}

	return map[string]any{
		"id":                      instance.ID,
		"firstRetrievedAt":        instance.FirstRetrievedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
		"host":                    instance.Host,
		"usersCount":              instance.UsersCount,
		"notesCount":              instance.NotesCount,
		"followingCount":          instance.FollowingCount,
		"followersCount":          instance.FollowersCount,
		"isNotResponding":         instance.IsNotResponding,
		"isSuspended":             instance.SuspensionState != "none",
		"suspensionState":         instance.SuspensionState,
		"isBlocked":               containsHost(settings.BlockedHosts, instance.Host),
		"isBubbled":               settings.IsBubbledHost(instance.Host),
		"softwareName":            instance.SoftwareName,
		"softwareVersion":         instance.SoftwareVersion,
		"openRegistrations":       instance.OpenRegistrations,
		"name":                    instance.Name,
		"description":             instance.Description,
		"maintainerName":          instance.MaintainerName,
		"maintainerEmail":         instance.MaintainerEmail,
		"isSilenced":              containsHost(settings.SilencedHosts, instance.Host),
		"isMediaSilenced":         containsHost(settings.MediaSilencedHosts, instance.Host),
		"iconUrl":                 instance.IconURL,
		"faviconUrl":              instance.FaviconURL,
		"themeColor":              instance.ThemeColor,
		"infoUpdatedAt":           nullableTime(instance.InfoUpdatedAt),
		"latestRequestReceivedAt": nullableTime(instance.LatestRequestReceivedAt),
		"moderationNote":          moderationNote,
	}
}

// PackMany renders a list of the instances of the federation.
//
// The rules are the ones of the upstream InstanceEntityService.packMany.
//
// Source: packages/backend/src/core/entities/InstanceEntityService.ts
func (s *Service) PackMany(ctx context.Context, instances []*Instance, iAmModerator bool) ([]any, error) {
	out := make([]any, 0, len(instances))
	if len(instances) == 0 {
		return out, nil
	}

	// Every instance is packed against the settings of the instance, so they
	// are read once for the page rather than once per row.
	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}

	for _, instance := range instances {
		out = append(out, packInstance(instance, settings, iAmModerator))
	}
	return out, nil
}

// ListRelays returns the relay servers of the instance.
//
// The rules are the ones of the upstream RelayService.listRelay.
//
// Source: packages/backend/src/core/RelayService.ts
func (s *Service) ListRelays(ctx context.Context) ([]*Relay, error) {
	rows, err := s.queries.RelayList(ctx)
	if err != nil {
		return nil, fmt.Errorf("federatedinstance: read the relays: %w", err)
	}

	out := make([]*Relay, 0, len(rows))
	for i := range rows {
		out = append(out, relayOf(&rows[i]))
	}
	return out, nil
}

// relayOf answers the row of the compiler as the relay the domain answers.
func relayOf(row *sqlc.Relay) *Relay {
	return &Relay{
		ID:     row.ID,
		Inbox:  row.Inbox,
		Status: string(row.Status),
	}
}

// AddRelay records a relay server of the instance.
//
// The rules are the ones of the upstream RelayService.addRelay: the row is
// written first, so that the answer of the relay finds it, and the following
// of the relay is delivered afterwards, which the caller does because the
// delivery is the work of the queue of the instance. The state of the relay is
// the state of a relay that has not answered yet.
//
// Source: packages/backend/src/core/RelayService.ts
func (s *Service) AddRelay(ctx context.Context, inbox string) (*Relay, error) {
	now := time.Now().UTC()
	id := mid.AID(now)

	relay, err := s.queries.RelayCreate(ctx, sqlc.RelayCreateParams{
		ID:     id,
		Inbox:  NormalizeRelayInbox(inbox),
		Status: sqlc.RelayStatusEnumRequesting,
	})
	if err != nil {
		return nil, fmt.Errorf("federatedinstance: record the relay: %w", err)
	}
	return relayOf(&relay), nil
}

// AnswerRelay records the answer of a relay to the request of the following of
// the instance.
//
// The rules are the ones of the upstream RelayService.updateRequestingRelayStatus:
// only the relay that was asked may answer, so the answer names the inbox or
// the shared inbox of the account that answered, and only a request that is
// still waiting takes an answer. It answers with the number of the rows it
// changed, which is nothing when the answer came from somebody else or when
// the request was answered already.
//
// Source: packages/backend/src/core/RelayService.ts
func (s *Service) AnswerRelay(ctx context.Context, id, inbox, sharedInbox, status string) (int64, error) {
	relays, err := s.ListRelays(ctx)
	if err != nil {
		return 0, err
	}

	var matched *Relay
	for _, relay := range relays {
		if relay.ID != id {
			continue
		}
		if SameRelayInbox(relay.Inbox, inbox) || (sharedInbox != "" && SameRelayInbox(relay.Inbox, sharedInbox)) {
			matched = relay
		}
		break
	}
	if matched == nil {
		return 0, nil
	}

	taken, err := s.queries.RelayAnswer(ctx, sqlc.RelayAnswerParams{
		ID:          matched.ID,
		Status:      sqlc.RelayStatusEnum(status),
		Requesting:  sqlc.RelayStatusEnumRequesting,
		Inbox:       matched.Inbox,
		SharedInbox: matched.Inbox,
	})
	if err != nil {
		return 0, fmt.Errorf("federatedinstance: record the answer of the relay: %w", err)
	}
	return taken, nil
}

// AcceptedRelayInboxes returns the inboxes of the relays that accepted the
// activities of the instance.
//
// The upstream backend keeps them in the cache of it and reads the row of the
// relay out of the database when the cache holds nothing, and the port reads
// them out of the database every time, because the port has no cache of its
// own yet.
//
// Source: packages/backend/src/core/RelayService.ts (getAcceptedRelays)
func (s *Service) AcceptedRelayInboxes(ctx context.Context) ([]string, error) {
	rows, err := s.queries.RelayAcceptedInboxes(ctx, sqlc.RelayStatusEnumAccepted)
	if err != nil {
		return nil, fmt.Errorf("federatedinstance: read the relays that accepted: %w", err)
	}
	return rows, nil
}

// RemoveRelay takes the relay server with the given address away.
//
// It reports that there is no such relay when the instance holds none.
//
// The rules are the ones of the upstream RelayService.removeRelay.
//
// Source: packages/backend/src/core/RelayService.ts
func (s *Service) RemoveRelay(ctx context.Context, inbox string) error {
	relays, err := s.ListRelays(ctx)
	if err != nil {
		return err
	}

	var target string
	found := false
	for _, relay := range relays {
		if SameRelayInbox(relay.Inbox, inbox) {
			target = relay.Inbox
			found = true
			break
		}
	}
	if !found {
		return ErrNoSuchInstance
	}

	taken, err := s.queries.RelayDelete(ctx, target)
	if err != nil {
		return fmt.Errorf("federatedinstance: take the relay away: %w", err)
	}
	if taken == 0 {
		return ErrNoSuchInstance
	}
	return nil
}

// PackRelay renders a relay server as the upstream backend renders it.
//
// The rules are the ones of the upstream admin/relays endpoints: the answer
// holds the identifier, the address of the inbox and the state of the relay.
//
// Source: packages/backend/src/server/api/endpoints/admin/relays/list.ts
func PackRelay(relay *Relay) map[string]any {
	return map[string]any{
		"id":     relay.ID,
		"inbox":  relay.Inbox,
		"status": relay.Status,
	}
}

// nullableTime renders a moment the way the upstream backend renders it.
func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// containsHost reports whether the list of the hosts holds the host.
//
// The rules are the ones of the upstream UtilityService.isBlockedHost and its
// siblings: the host of the list may name the host itself or a domain that
// holds it.
//
// Source: packages/backend/src/core/UtilityService.ts
func containsHost(hosts []string, host string) bool {
	if host == "" {
		return false
	}
	for _, candidate := range hosts {
		if candidate == host {
			return true
		}
		if strings.HasSuffix(host, "."+candidate) {
			return true
		}
	}
	return false
}

// likeEscape escapes the wildcards of a text of a pattern of SQL.
//
// The rules are the ones of the upstream sqlLikeEscape
// (packages/backend/src/misc/sql-like-escape.ts).
func likeEscape(text string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(text)
}
