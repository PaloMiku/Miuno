/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"net/url"
	"strings"
)

// hashRouteHosts holds the sites that name a page in the fragment of its
// address and serve the same page at the path the fragment names.
//
// Netease Cloud Music is the site of the report: its player addresses a song
// as https://music.163.com/#/song?id=..., and the client of the upstream
// project drops the fragment before it asks the instance for a summary. The
// page the instance reads then is the landing page of the site, whose tags
// name the site and not the song. The site renders the same tags at
// https://music.163.com/song?id=..., so the route can be lifted into the path.
var hashRouteHosts = map[string]bool{
	"music.163.com":   true,
	"y.music.163.com": true,
}

// NormalizeHashRoute lifts the route of a page that a site names in the
// fragment of the address into the path of the address, and drops every other
// fragment.
//
// A fragment never reaches the server of a page, so an address that keeps one
// would only make the key of the cache and the address of the summary differ
// from the page that was read. The sites of hashRouteHosts are the ones whose
// servers are known to answer the same page at the lifted path; the fragments
// of every other site are dropped, the way the client of the upstream project
// drops them.
func NormalizeHashRoute(rawURL string) string {
	target, err := url.Parse(rawURL)
	if err != nil || target.Fragment == "" {
		return rawURL
	}

	if hashRouteHosts[strings.ToLower(target.Hostname())] &&
		(target.Path == "" || target.Path == "/") &&
		strings.HasPrefix(target.Fragment, "/") {
		if lifted := liftHashRoute(target); lifted != "" {
			return lifted
		}
	}

	target.Fragment = ""
	target.RawFragment = ""
	return target.String()
}

// liftHashRoute answers the address of the page with the route of the fragment
// in the path of it, or an empty address when the fragment names no route.
//
// A route that names a host or that begins with two slashes is not a route of
// the site: accepting one would let the caller choose the server the instance
// reads a page from.
func liftHashRoute(target *url.URL) string {
	route, err := url.Parse(target.Fragment)
	if err != nil || route.Host != "" || route.Scheme != "" ||
		!strings.HasPrefix(route.Path, "/") || strings.HasPrefix(route.Path, "//") {
		return ""
	}

	page := *target
	page.Path = route.Path
	page.RawPath = ""
	page.RawQuery = route.RawQuery
	page.Fragment = ""
	page.RawFragment = ""
	return page.String()
}
