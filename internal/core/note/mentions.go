/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/remoteuser"
	"github.com/PaloMiku/miuno/internal/core/webfinger"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// mentionTimeout is the time the resolution of a mention of another instance
// waits for the answer of that instance.
//
// The upstream backend waits thirty seconds for the answer of a request of the
// federation.
const mentionTimeout = 30 * time.Second

// mentionUserIDs returns the identifiers of the accounts the mentions name.
//
// The mentions of this instance are read out of the database of the instance,
// and the mentions of another instance are resolved with the service of the
// accounts of the other instances, the way the upstream NoteCreateService
// resolves them with the RemoteUserResolveService.
//
// A mention that names no account is dropped. A mention of another instance
// names an account of that instance, and never the account of this instance
// that carries the same name, and an instance that does not answer names no
// account at all.
//
// Source: packages/backend/src/core/NoteCreateService.ts (extractMentionedUsers)
func (s *Service) mentionUserIDs(ctx context.Context, mentions []Mention) ([]string, error) {
	if len(mentions) == 0 {
		return nil, nil
	}

	instanceHost := hostOfInstance(s.cfg)

	var localNames []string
	for _, mention := range mentions {
		if mention.Host == "" || isHostOfInstance(mention.Host, instanceHost) {
			localNames = append(localNames, mention.Username)
		}
	}
	accounts, err := s.usersByNames(ctx, localNames)
	if err != nil {
		return nil, err
	}
	local := make(map[string]string, len(accounts))
	for _, account := range accounts {
		local[account.UsernameLower] = account.ID
	}

	// The resolver of the accounts of the other instances is built on the
	// first mention of one of them, so that a note that mentions none of them
	// pays for none of it.
	var remote *remoteuser.Service

	mentioned := make([]string, 0, len(mentions))
	for _, mention := range mentions {
		if mention.Host == "" || isHostOfInstance(mention.Host, instanceHost) {
			if id, ok := local[strings.ToLower(mention.Username)]; ok && !contains(mentioned, id) {
				mentioned = append(mentioned, id)
			}
			continue
		}

		if remote == nil {
			remote = s.remoteUsers()
		}

		host := mention.Host
		account, err := remote.Resolve(ctx, mention.Username, &host)
		if err != nil || account == nil {
			slog.Default().Debug("note: the mention names no account of another instance",
				"mention", mention.Username+"@"+mention.Host)
			continue
		}
		if !contains(mentioned, account.ID) {
			mentioned = append(mentioned, account.ID)
		}
	}

	return mentioned, nil
}

// remoteUsers returns the resolver of the accounts of the other instances.
//
// The upstream backend resolves a mention of another instance with the
// RemoteUserResolveService, which reads the account out of the database of the
// instance and asks the other instance for its document when the instance does
// not hold it yet.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) remoteUsers() *remoteuser.Service {
	instanceHost := hostOfInstance(s.cfg)
	instanceURL := addressOfInstance(s.cfg)

	var allowed []string
	if s.cfg != nil {
		allowed = s.cfg.AllowedPrivateNetworks
	}

	// The guard of the addresses of the private networks keeps a mention away
	// from the addresses that the other instances must not be read at, the way
	// it keeps the reader of the federation of the instance away from them.
	client := &http.Client{
		Timeout: mentionTimeout,
		Transport: &http.Transport{
			DialContext: netguard.New(allowed).DialContext,
		},
	}

	resolver := &activitypub.ResolverService{
		Host: instanceHost,
		Requests: &activitypub.RequestService{
			InstanceURL: instanceURL,
			Client:      mentionHTTPDoer{client: client},
		},
		Logger: activitypub.NewLogger(slog.Default()),
		// The rule of the hosts the instance refuses belongs to the reader of
		// the federation, which the instance wires itself; the resolution of a
		// mention reads the document that the WebFinger named.
		AllowedHost: func(string) bool { return true },
	}

	return &remoteuser.Service{
		Pool:        s.pool,
		Host:        instanceHost,
		InstanceURL: instanceURL,
		WebFinger:   webfinger.NewClient(client, allowHTTP(s.cfg)),
		Persons: &activitypub.PersonService{
			Host:        instanceHost,
			InstanceURL: instanceURL,
			Accounts:    &activitypub.SQLPersonStore{Pool: s.pool},
			Resolver:    resolver,
		},
	}
}

// mentionHTTPDoer sends the requests of the resolution of a mention with the
// client of the federation of the instance.
//
// The upstream backend sends them with the service `HttpRequestService`, and
// the port takes the client of the HTTP from the caller.
type mentionHTTPDoer struct {
	client *http.Client
}

// Do sends the request and returns the answer of it.
func (d mentionHTTPDoer) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	return d.client.Do(req.WithContext(ctx))
}

// hostOfInstance returns the name of the host of the instance.
//
// The address of the instance names the host, and the settings name it as well
// for the deployment that serves the instance behind another address. The name
// holds the port of the address, because a mention of an account of the
// instance is compared with it, and the address of an account of an instance
// on a port carries the port.
func hostOfInstance(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	if parsed, err := url.Parse(cfg.URL); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return cfg.Host
}

// addressOfInstance returns the address of the instance, which the accounts of
// the other instances are written with.
func addressOfInstance(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	return strings.TrimSuffix(cfg.URL, "/")
}

// isHostOfInstance reports whether a name is the name of the host of the
// instance of the port.
//
// The names are compared in the punycode, the way the resolver of the accounts
// of the other instances compares them.
func isHostOfInstance(host, instanceHost string) bool {
	if instanceHost == "" {
		return false
	}
	return federatedinstance.ToPuny(host) == federatedinstance.ToPuny(instanceHost)
}

// allowHTTP reports whether the instance reads the documents of the federation
// over the plain web as well.
func allowHTTP(cfg *config.Config) bool {
	if cfg == nil {
		return false
	}
	return cfg.FederationAllowHTTP
}
