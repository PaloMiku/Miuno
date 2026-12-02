/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package proxyaddr reads the address of a caller out of the headers of a
// request that went through a proxy.
//
// The upstream backend serves the instance behind a proxy and reads the
// address of a caller with the setting `trustProxy` of Fastify, which takes a
// list of the proxies it may believe. This package reads the setting and the
// header the same way, so that the rate limit of an instance, the history of
// the addresses of an account and the warnings of a sign in of a proxied
// instance all see the same address the upstream backend sees.
//
// The header is written by the proxies the instance believes and by the caller
// as well, so it is read from the right: the address a proxy adds is the one
// next to the instance, and the addresses on the left of it are the ones the
// caller may have written. That is the reason a caller whose own proxy is
// believed cannot name itself an address of its choosing.
package proxyaddr

import (
	"fmt"
	"net"
	"strings"
)

// The names of the networks that the setting may name instead of a network.
//
// The rules are the ones of the upstream `proxy-addr` library, which reads
// these names as the networks they hold.
var namedNetworks = map[string][]string{
	"loopback": {
		"127.0.0.0/8",
		"::1/128",
	},
	"linklocal": {
		"169.254.0.0/16",
		"fe80::/10",
	},
	"uniquelocal": {
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"fc00::/7",
	},
}

// defaultNetworks are the networks of the proxies an instance believes when
// the configuration names none.
//
// The rules are the ones of the upstream backend, which believes the proxies
// of the private networks and of the machine itself, because that is where the
// proxy of a deployment of the instance sits.
//
// Source: packages/backend/src/config.ts
var defaultNetworks = []string{
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"127.0.0.1/32",
	"::1/128",
	"fc00::/7",
}

// Trust is the set of the proxies the instance believes.
//
// The zero value believes no proxy at all, which is the reading of a setting
// the instance cannot read: an address of the header of a caller is worth
// nothing when the instance cannot tell which proxy wrote it.
type Trust struct {
	// all believes every proxy the header names.
	all bool
	// hops is the number of the proxies the instance believes, and zero
	// means that the setting names no number.
	hops int
	// networks are the addresses of the proxies the instance believes.
	networks []*net.IPNet
}

// Default returns the trust of an instance that names no proxies.
func Default() Trust {
	trust, err := Parse(defaultNetworks)
	if err != nil {
		// The networks are written in this package, so the error is the
		// work of the standard library rather than the work of the
		// configuration.
		return Trust{}
	}
	return trust
}

// Parse reads the setting of the proxies of the instance.
//
// The setting is the one of the upstream backend: a boolean that believes
// every proxy or no proxy at all, a network or a list of the networks that it
// believes, a number of the proxies it believes, or the name of a set of the
// networks. A missing setting is the set of the proxies of the private
// networks, which is the setting of the upstream backend.
func Parse(value any) (Trust, error) {
	switch setting := value.(type) {
	case nil:
		return Default(), nil

	case bool:
		return Trust{all: setting}, nil

	case int:
		if setting < 0 {
			return Trust{}, fmt.Errorf("proxyaddr: the number of the proxies is %d", setting)
		}
		return Trust{hops: setting}, nil

	case string:
		return parseList([]string{setting})

	case []string:
		return parseList(setting)

	case []any:
		names := make([]string, 0, len(setting))
		for _, item := range setting {
			name, ok := item.(string)
			if !ok {
				return Trust{}, fmt.Errorf("proxyaddr: the proxy %v is not a name", item)
			}
			names = append(names, name)
		}
		return parseList(names)

	default:
		return Trust{}, fmt.Errorf("proxyaddr: the setting of the proxies is a %T", value)
	}
}

// parseList reads a list of the names of the networks of the proxies.
func parseList(names []string) (Trust, error) {
	trust := Trust{}

	for _, name := range names {
		name = strings.TrimSpace(name)
		switch name {
		case "":
			continue
		case "true":
			return Trust{all: true}, nil
		case "false":
			return Trust{}, nil
		}

		networks := []string{name}
		if named, ok := namedNetworks[name]; ok {
			networks = named
		}

		for _, network := range networks {
			parsed, err := networkOf(network)
			if err != nil {
				return Trust{}, err
			}
			trust.networks = append(trust.networks, parsed)
		}
	}

	return trust, nil
}

// networkOf reads a network, or the address of a single machine.
func networkOf(name string) (*net.IPNet, error) {
	if !strings.Contains(name, "/") {
		address := net.ParseIP(name)
		if address == nil {
			return nil, fmt.Errorf("proxyaddr: the proxy %q is not an address", name)
		}
		bits := 128
		if address.To4() != nil {
			bits = 32
		}
		return &net.IPNet{IP: address, Mask: net.CIDRMask(bits, bits)}, nil
	}

	_, network, err := net.ParseCIDR(name)
	if err != nil {
		return nil, fmt.Errorf("proxyaddr: the proxy %q is not a network: %w", name, err)
	}
	return network, nil
}

// Empty reports whether the instance believes no proxy.
func (t Trust) Empty() bool {
	return !t.all && t.hops == 0 && len(t.networks) == 0
}

// TrustsEveryProxy reports whether the instance believes every proxy.
//
// The setting that believes every proxy reads the header of every request as
// the work of a proxy, so a client that is not behind one names its own
// address in it. The answer is read at start up, so that an operator learns
// that the limits of the instance and the addresses it records can be forged.
func (t Trust) TrustsEveryProxy() bool { return t.all }

// Client returns the address of the caller of a request.
//
// The remote address is the address of the connection, and the header is the
// value of the `X-Forwarded-For` header of the request. The answer holds no
// port.
//
// The header is read from the right, so that the address of the caller is the
// last address that one of the proxies of the instance wrote. The addresses on
// the left of it are the ones a caller may have written itself, and they are
// read only when the instance believes the proxies they name.
func (t Trust) Client(remoteAddr, forwardedFor string) string {
	direct := hostOf(remoteAddr)
	if t.Empty() {
		return direct
	}

	chain := []string{direct}

	// The header holds the addresses in the order the request went through
	// the proxies, so the address next to the instance is the last one.
	parts := strings.Split(forwardedFor, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		address := hostOf(parts[i])
		if address == "" {
			continue
		}
		chain = append(chain, address)
	}

	// The address of the caller is the first address of the chain that the
	// instance does not believe, which is the client of the last proxy it
	// does believe. An address the caller wrote itself is never read,
	// because the address of the proxy in front of it is one the instance
	// does not believe.
	for i := 0; i < len(chain)-1; i++ {
		if t.believes(chain[i], i) {
			continue
		}
		return chain[i]
	}

	// Every address of the chain is of a proxy the instance believes, so
	// the caller is the last one the header names.
	return chain[len(chain)-1]
}

// believes reports whether the instance believes the proxy at a place of the
// chain.
func (t Trust) believes(address string, place int) bool {
	if t.all {
		return true
	}
	if t.hops > 0 && place < t.hops {
		return true
	}

	ip := net.ParseIP(address)
	if ip == nil {
		return false
	}
	for _, network := range t.networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// hostOf returns the address of a text of a header or of a connection, without
// the port of it.
func hostOf(value string) string {
	value = strings.TrimSpace(value)

	if host, _, err := net.SplitHostPort(value); err == nil {
		return host
	}

	// An address of the internet that names an address of the sixth version
	// holds colons and no port, and it is kept as it is.
	return value
}
