/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package netguard keeps the instance away from the addresses of the private
// networks.
//
// The upstream backend destroys the connection of a server of such an address
// when it opens it, and it lets the networks that the instance allows through.
// The pages of the web, the feeds of the news and the pictures of the proxy of
// the media all go through this guard, the way the agents of the
// HttpRequestService of the upstream backend do.
package netguard

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// dialTimeout is the time the guard waits for the connection of a server.
const dialTimeout = 30 * time.Second

// Guard refuses the addresses of the private networks.
type Guard struct {
	// allowed holds the networks that the instance may read.
	allowed []*net.IPNet
}

// New returns the guard of the addresses of the private networks.
//
// The networks are the networks that the instance may read the addresses of.
// They are named the way the configuration of the instance names them, and a
// network may be named with the range of it or with the address of it alone.
func New(networks []string) *Guard {
	guard := &Guard{}

	for _, network := range networks {
		if _, block, err := net.ParseCIDR(network); err == nil {
			guard.allowed = append(guard.allowed, block)
			continue
		}
		if ip := net.ParseIP(network); ip != nil {
			bits := 128
			if ip.To4() != nil {
				bits = 32
			}
			guard.allowed = append(guard.allowed, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}

	return guard
}

// Allows reports whether the instance may read a page of the address.
//
// The rules are the ones of the isPrivateIp of the HttpRequestService of the
// upstream backend: an address that is not of the range of the unicast is
// refused, unless the network of it is one of the networks the instance
// allows.
func (g *Guard) Allows(ip net.IP) bool {
	if ip == nil || ip.To16() == nil {
		return false
	}

	for _, network := range g.allowed {
		if network.Contains(ip) {
			return true
		}
	}

	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}

	// The runtime of the upstream backend refuses the addresses that hold no
	// route on the web, such as the ones of the networks of the providers of
	// the service and the ones of the documents of the examples.
	for _, network := range reservedNetworks {
		if network.Contains(ip) {
			return false
		}
	}

	return true
}

// ValidateURL reports whether the instance may read the address.
//
// It is the check that a caller applies before it hands the address to a
// transport that cannot check the connection itself, such as a proxy: the
// proxy dials the address of the other instance, so the guard of the transport
// sees the proxy rather than the address the request names.
func (g *Guard) ValidateURL(ctx context.Context, target *url.URL) error {
	if target == nil {
		return fmt.Errorf("netguard: the address is missing")
	}
	if !strings.EqualFold(target.Scheme, "http") && !strings.EqualFold(target.Scheme, "https") {
		return fmt.Errorf("netguard: the scheme %q is not one of the web", target.Scheme)
	}

	if err := g.ValidateHost(ctx, target.Hostname()); err != nil {
		return err
	}
	return nil
}

// ValidateHost reports whether the instance may read the host.
//
// A literal address is checked as it is. A name is looked up, and every
// address of it has to be one the instance may read: a name that answers with
// both a public and a private address is refused, because a transport that
// picks the address to dial may pick the private one.
func (g *Guard) ValidateHost(ctx context.Context, host string) error {
	if host == "" {
		return fmt.Errorf("netguard: the host is missing")
	}

	if ip := net.ParseIP(host); ip != nil {
		if !g.Allows(ip) {
			return fmt.Errorf("netguard: the address %q is not a public one", host)
		}
		return nil
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("netguard: look up the host %q: %w", host, err)
	}
	return g.validateIPs(host, ips)
}

// validateIPs reports whether every address of a host may be read.
//
// It is kept apart from the lookup so that the rule of the mixed answers is
// checked without a resolver.
func (g *Guard) validateIPs(host string, ips []net.IPAddr) error {
	if len(ips) == 0 {
		return fmt.Errorf("netguard: the host %q resolves to no address", host)
	}
	for _, ip := range ips {
		if !g.Allows(ip.IP) {
			return fmt.Errorf("netguard: the host %q resolves to the address %q, which is not a public one", host, ip.IP)
		}
	}
	return nil
}

// DialContext opens the connection of a server and refuses the addresses of
// the private networks.
//
// The rules are the ones of the agents of the HttpRequestService of the
// upstream backend: the address is looked up, every address of the name has to
// be one the instance may read, and the connection is opened with the first
// one of them.
//
// The connection is opened with the address that was checked rather than with
// the name: a second lookup would be a second answer, and a name that answers
// with a public address for the check and a private one for the connection is
// the reason the check exists.
func (g *Guard) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if err := g.validateIPs(host, ips); err != nil {
		return nil, err
	}

	dialer := &net.Dialer{Timeout: dialTimeout}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
}

// reservedNetworks holds the networks that hold no address of the web.
//
// The rules are the ones of the ranges of the ipaddr of the upstream backend,
// which refuses every address that is not of the range of the unicast.
var reservedNetworks = func() []*net.IPNet {
	cidrs := []string{
		// The address of the documents of the cloud providers, which answers
		// the credentials of the machine and is not a private one.
		"169.254.0.0/16",
		// The network of the providers of the service.
		"100.64.0.0/10",
		// The networks of the documents of the examples.
		//
		// The first network is the one that names the host itself: a connection
		// to an address of it reaches the service that listens on the machine,
		// the way a connection to the loopback address does.
		"0.0.0.0/8",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"192.88.99.0/24",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		// The address that reaches every host of the network.
		"255.255.255.255/32",
		// The network that holds no address at all.
		"240.0.0.0/4",
		// The networks of the version 6 that carry an address of the version 4:
		// NAT64 and the translation of the old addresses of the version 4.
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"::/96",
		// The network that carries no traffic, the network of the tunnels of the
		// version 4, and the networks of the documents and of the measures.
		"100::/64",
		"2001::/32",
		"2001:2::/48",
		"2001:10::/28",
		"2001:20::/28",
		"2001:db8::/32",
		"2002::/16",
		"3fff::/20",
		// The addresses of the links of the version 6 of the network, which
		// is the counterpart of the link local addresses of the version 4.
		"fe80::/10",
	}

	networks := make([]*net.IPNet, 0, len(cidrs))
	for _, cidr := range cidrs {
		if _, network, err := net.ParseCIDR(cidr); err == nil {
			networks = append(networks, network)
		}
	}
	return networks
}()
