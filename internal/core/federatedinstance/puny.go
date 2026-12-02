/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federatedinstance

import (
	"net"
	"strings"

	"golang.org/x/net/idna"
)

// The profile that writes the name of a host in the punycode.
//
// The upstream backend writes the name of the host of an address in the
// punycode with the function `domainToASCII` of the runtime of Node, which
// writes the name of the host in small letters.
//
// The profile does not refuse the name of a host that begins or ends with a
// dash, because the function of the runtime of Node keeps it.
//
// Source: packages/backend/src/core/UtilityService.ts
var punycodeProfile = idna.New(
	idna.MapForLookup(),
	idna.CheckHyphens(false),
	idna.StrictDomainName(false),
)

// ToPuny writes the name of a host in the punycode.
//
// The upstream backend writes the name of the host of an address in the
// punycode and in small letters with the function `domainToASCII` of the
// runtime of Node, and it compares the hosts of the federation in that form.
//
// The port returns the name of the host unchanged when the punycode of it
// cannot be written, because the function of the runtime of Node returns the
// empty string in that case, and the port needs the name of the host to find
// the instance of it.
// When the host carries a port, only the host name is converted and the port
// is preserved after it.
//
// Source: packages/backend/src/core/UtilityService.ts
func ToPuny(host string) string {
	lower := strings.ToLower(host)
	hostname, port, err := net.SplitHostPort(lower)
	if err != nil {
		hostname = lower
		port = ""
	}

	ip := strings.TrimPrefix(strings.TrimSuffix(hostname, "]"), "[")
	if net.ParseIP(ip) != nil {
		if port != "" {
			return net.JoinHostPort(ip, port)
		}
		return lower
	}

	ascii, err := punycodeProfile.ToASCII(hostname)
	if err != nil {
		return lower
	}
	if port != "" {
		return net.JoinHostPort(ascii, port)
	}
	return ascii
}
