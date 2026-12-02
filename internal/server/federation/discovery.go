/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The handlers of the discovery of the instance.
//
// The upstream backend serves the WebFinger, the host-meta and the NodeInfo
// with the service of the server of the well known names and with the service
// of the server of the NodeInfo.
//
// Source: packages/backend/src/server/WellKnownServerService.ts,
// packages/backend/src/server/NodeinfoServerService.ts

// serveWebFinger answers with the WebFinger of an account of the instance.
//
// The upstream backend accepts the address of the account in three forms: the
// address of the account of the instance, the address of the page of the
// account, and the address of the account with the name of the instance of
// it. It answers with the status of a request that is not allowed when the
// instance does not federate, with the status of a request with a wrong
// parameter when the caller names no resource, with the status of a request
// that cannot be processed when the address names another instance, and with
// the status of a request for something that is not there when no such
// account exists.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func (s *Service) serveWebFinger(w http.ResponseWriter, r *http.Request) {
	s.writeVaryAccept(w)

	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	resource := r.URL.Query().Get("resource")
	if resource == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	account, status, err := s.accountOfResource(r.Context(), strings.ToLower(resource))
	if err != nil {
		s.logger.Error("look up the account of the WebFinger", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// The upstream backend answers with the status of a request that cannot
	// be processed when the resource names another instance, because the
	// WebFinger of the instance holds the accounts of the instance only.
	if status != 0 {
		w.WriteHeader(status)
		return
	}

	// The upstream backend answers with the status of a request for something
	// that is not there when no such account exists.
	//
	// The upstream backend asks for the accounts that are not suspended, and
	// the account that is suspended is answered with the status of a request
	// for something that is not there.
	if account == nil || account.IsSuspended {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	subject := "acct:" + account.Username + "@" + hostOf(s.cfg)

	self := map[string]any{
		"rel":  "self",
		"type": "application/activity+json",
		"href": instanceURL(s.cfg) + "/users/" + account.ID,
	}
	profilePage := map[string]any{
		"rel":  "http://webfinger.net/rel/profile-page",
		"type": "text/html",
		"href": instanceURL(s.cfg) + "/@" + account.Username,
	}
	subscribe := map[string]any{
		"rel":      "http://ostatus.org/schema/1.0/subscribe",
		"template": instanceURL(s.cfg) + "/authorize-follow?acct={uri}",
	}

	links := []any{self, profilePage, subscribe}

	// The upstream backend answers with the vocabulary of the XML when the
	// caller asks for it, and with the vocabulary of the JSON otherwise.
	if acceptsXRD(r) {
		w.Header().Set("Content-Type", XRDXML)
		w.Header().Set("Cache-Control", "public, max-age=180")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(webFingerXRD(subject, self, profilePage, subscribe))); err != nil {
			s.logger.Error("write the WebFinger of the account", "error", err)
		}
		return
	}

	w.Header().Set("Content-Type", JRDJSON)
	w.Header().Set("Cache-Control", "public, max-age=180")
	w.WriteHeader(http.StatusOK)
	s.writeJSONBody(w, map[string]any{
		"subject": subject,
		"links":   links,
	})
}

// accountOfResource returns the account of the instance that the resource of
// the WebFinger names.
//
// It returns the status of a request that cannot be processed when the
// resource names another instance, because the WebFinger of the instance holds
// the accounts of the instance only.
//
// The upstream backend accepts the resource in four forms: the address of the
// account of the instance, the address of the page of the account, the
// address of the account with the name of the instance of it, and the name
// of the account alone.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func (s *Service) accountOfResource(ctx context.Context, resource string) (*sqlc.User, int, error) {
	base := strings.ToLower(instanceURL(s.cfg))

	switch {
	case strings.HasPrefix(resource, base+"/users/"):
		account, err := s.findLocalUser(ctx, strings.TrimPrefix(resource, base+"/users/"))
		return account, 0, err

	case strings.HasPrefix(resource, base+"/@"):
		username, _ := splitAcct(strings.TrimPrefix(resource, base+"/@"))
		account, err := s.findUserByUsername(ctx, username)
		return account, 0, err

	case strings.HasPrefix(resource, "acct:"):
		username, host := splitAcct(strings.TrimPrefix(resource, "acct:"))

		// The upstream backend answers with the status of a request that
		// cannot be processed when the address names another instance.
		if host != "" && !s.isSelfHost(&host) {
			return nil, http.StatusUnprocessableEntity, nil
		}

		account, err := s.findUserByUsername(ctx, username)
		return account, 0, err

	default:
		// The upstream backend reads the name of the account out of the
		// resource itself, when the resource names no address.
		username, host := splitAcct(resource)
		if host != "" && !s.isSelfHost(&host) {
			return nil, http.StatusUnprocessableEntity, nil
		}

		account, err := s.findUserByUsername(ctx, username)
		return account, 0, err
	}
}

// serveHostMeta answers with the host-meta of the instance.
//
// The upstream backend answers with the vocabulary of the XML, and it holds
// the address of the WebFinger in it.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func (s *Service) serveHostMeta(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	w.Header().Set("Content-Type", XRDXML)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(hostMetaXRD(instanceURL(s.cfg) + WebFingerPath + "?resource={uri}"))); err != nil {
		s.logger.Error("write the host-meta of the instance", "error", err)
	}
}

// serveChangePassword sends the account to the page where it changes its
// password. The clients of the network read this discovery route to find
// that page, and the settings of the account are where the client of the
// instance keeps the change of the password.
func (s *Service) serveChangePassword(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, instanceURL(s.cfg)+"/settings", http.StatusFound)
}

// serveHostMetaJSON answers with the host-meta of the instance, in the
// vocabulary of the JSON.
//
// The upstream backend answers with the address of the WebFinger in it.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func (s *Service) serveHostMetaJSON(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	s.writeJSON(w, map[string]any{
		"links": []any{
			map[string]any{
				"rel":      "lrdd",
				"type":     JRDJSON,
				"template": instanceURL(s.cfg) + WebFingerPath + "?resource={uri}",
			},
		},
	})
}

// serveNodeInfoLinks answers with the addresses of the NodeInfo documents of
// the instance.
//
// The upstream backend answers with the addresses of the documents of both
// versions, and it answers with the status of a request that is not allowed
// when the instance does not federate.
//
// Source: packages/backend/src/server/WellKnownServerService.ts,
// packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) serveNodeInfoLinks(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	s.writeJSON(w, map[string]any{
		"links": []any{
			map[string]any{
				"rel":  "http://nodeinfo.diaspora.software/ns/schema/2.1",
				"href": instanceURL(s.cfg) + NodeInfo21Path,
			},
			map[string]any{
				"rel":  "http://nodeinfo.diaspora.software/ns/schema/2.0",
				"href": instanceURL(s.cfg) + NodeInfo20Path,
			},
		},
	})
}

// serveNodeInfo20 answers with the NodeInfo document of the version 2.0.
//
// The upstream backend answers with the software of the instance, with the
// protocols of it, with the use of it and with the settings of it.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) serveNodeInfo20(w http.ResponseWriter, r *http.Request) {
	s.serveNodeInfo(w, r, "2.0")
}

// serveNodeInfo21 answers with the NodeInfo document of the version 2.1.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) serveNodeInfo21(w http.ResponseWriter, r *http.Request) {
	s.serveNodeInfo(w, r, "2.1")
}

// serveNodeInfo answers with a NodeInfo document of the instance.
//
// The upstream backend answers with the version of the document in the field
// `version` of it, and it writes the address of the source of the instance
// into the software of it only for the version 2.1.
//
// The upstream backend does not refuse the NodeInfo documents when the
// instance does not federate, because the documents hold no address of
// anything of the federation.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) serveNodeInfo(w http.ResponseWriter, r *http.Request, version string) {
	s.writeCORS(w)

	document, err := s.nodeInfo(r.Context(), version)
	if err != nil {
		s.logger.Error("build the NodeInfo of the instance", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", `application/json; profile="http://nodeinfo.diaspora.software/ns/schema/`+version+`#"`)
	w.Header().Set("Cache-Control", "public, max-age=600")
	w.WriteHeader(http.StatusOK)
	s.writeJSONBody(w, document)
}

// nodeInfoCacheLifetime is the time the NodeInfo document of the instance is
// kept before it is built again.
//
// The upstream backend keeps it for ten minutes with the class
// `MemorySingleCache`. The document costs two counts of the tables of the
// instance, and a directory of the instances of the network asks for it as
// often as it likes.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
const nodeInfoCacheLifetime = 10 * time.Minute

// nodeInfoCacheEntry is a NodeInfo document of the instance, with the moment
// it was built.
type nodeInfoCacheEntry struct {
	// at is the moment the document was built.
	at time.Time

	// document is the document of the version it was built for.
	document map[string]any
}

// nodeInfo returns the NodeInfo document of the version of the instance.
//
// The document is built once and kept for ten minutes, the way the upstream
// backend keeps it. The version is a part of the key of the cache, because the
// document of the version 2.1 names the address of the source of the instance
// and the document of the version 2.0 does not.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) nodeInfo(ctx context.Context, version string) (map[string]any, error) {
	if document := s.cachedNodeInfo(version); document != nil {
		return document, nil
	}

	document, err := s.buildNodeInfo(ctx, version)
	if err != nil {
		return nil, err
	}

	s.keepNodeInfo(version, document)

	return document, nil
}

// cachedNodeInfo returns the NodeInfo document that the cache holds, and it
// returns nothing when the cache holds none of the version or holds one that
// is too old.
func (s *Service) cachedNodeInfo(version string) map[string]any {
	s.nodeInfoMu.Lock()
	defer s.nodeInfoMu.Unlock()

	entry, ok := s.nodeInfoCache[version]
	if !ok || time.Since(entry.at) > nodeInfoCacheLifetime {
		return nil
	}

	return entry.document
}

// keepNodeInfo puts a NodeInfo document into the cache.
func (s *Service) keepNodeInfo(version string, document map[string]any) {
	s.nodeInfoMu.Lock()
	defer s.nodeInfoMu.Unlock()

	if s.nodeInfoCache == nil {
		s.nodeInfoCache = map[string]*nodeInfoCacheEntry{}
	}

	s.nodeInfoCache[version] = &nodeInfoCacheEntry{at: time.Now(), document: document}
}

// buildNodeInfo builds the NodeInfo document of the instance.
//
// The upstream backend builds the document out of the settings of the
// instance, out of the counts of the notes of it and out of the counts of the
// accounts of it.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) buildNodeInfo(ctx context.Context, version string) (map[string]any, error) {
	pool := s.database()
	if pool == nil {
		return nil, errors.New("federation: the instance holds no database")
	}

	settings, err := meta.Load(ctx, pool)
	if err != nil {
		return nil, err
	}

	software := map[string]any{
		"name":     appinfo.Name,
		"version":  versionOf(),
		"homepage": nodeinfoHomepage,
	}

	// The upstream backend writes the address of the source of the instance
	// into the software of it for the version 2.1 only.
	if version == "2.1" {
		software["repository"] = stringOf(settings.RepositoryURL)
		software["homepage"] = stringOf(settings.RepositoryURL)
	}

	users := s.countUsers(ctx)
	localPosts := s.countNotes(ctx)

	admins := []any{}
	if settings.MaintainerName != nil || settings.MaintainerEmail != nil {
		admins = append(admins, map[string]any{
			"name":  stringOf(settings.MaintainerName),
			"email": stringOf(settings.MaintainerEmail),
		})
	}

	document := map[string]any{
		"version":   version,
		"software":  software,
		"protocols": []any{"activitypub"},
		"services": map[string]any{
			"inbound":  []any{},
			"outbound": []any{"atom1.0", "rss2.0"},
		},
		"openRegistrations": !settings.DisableRegistration,
		"usage": map[string]any{
			"users": map[string]any{
				"total":          users,
				"activeHalfyear": nil,
				"activeMonth":    nil,
			},
			"localPosts":    localPosts,
			"localComments": 0,
		},
		"metadata": map[string]any{
			"nodeName":               stringOf(settings.Name),
			"nodeDescription":        stringOf(settings.Description),
			"nodeAdmins":             admins,
			"maintainer":             map[string]any{"name": stringOf(settings.MaintainerName), "email": stringOf(settings.MaintainerEmail)},
			"langs":                  settings.Langs,
			"tosUrl":                 stringOf(settings.TermsOfServiceURL),
			"privacyPolicyUrl":       stringOf(settings.PrivacyPolicyURL),
			"inquiryUrl":             stringOf(settings.InquiryURL),
			"impressumUrl":           stringOf(settings.ImpressumURL),
			"repositoryUrl":          stringOf(settings.RepositoryURL),
			"feedbackUrl":            stringOf(settings.FeedbackURL),
			"disableRegistration":    settings.DisableRegistration,
			"emailRequiredForSignup": settings.EmailRequiredForSignup,
			"enableHcaptcha":         settings.EnableHcaptcha,
			"enableRecaptcha":        settings.EnableRecaptcha,
			"enableMcaptcha":         settings.EnableMcaptcha,
			"enableTurnstile":        settings.EnableTurnstile,
			"maxNoteTextLength":      meta.MaxNoteTextLength,
			"enableEmail":            settings.EnableEmail,
			"enableServiceWorker":    settings.EnableServiceWorker,
			"proxyAccountName":       s.proxyAccountName(ctx),
			"themeColor":             themeColorOf(settings),
		},
	}

	return document, nil
}

// countUsers returns the number of the accounts of the instance.
//
// The upstream backend reads the count out of the chart of the accounts, and
// the port reads it out of the table of the accounts, because the chart of the
// accounts holds only the accounts that were counted.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) countUsers(ctx context.Context) int {
	queries := s.queries()
	if queries == nil {
		return 0
	}

	total, err := queries.FederationCountLocalUsers(ctx)
	if err != nil {
		s.logger.Error("count the accounts of the instance", "error", err)
		return 0
	}
	return int(total)
}

// countNotes returns the number of the notes of the instance.
//
// The upstream backend reads the count out of the chart of the notes, and the
// port reads it out of the table of the notes, because the chart of the notes
// holds only the notes that were counted.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) countNotes(ctx context.Context) int {
	queries := s.queries()
	if queries == nil {
		return 0
	}

	total, err := queries.FederationCountLocalPublicNotes(ctx)
	if err != nil {
		s.logger.Error("count the notes of the instance", "error", err)
		return 0
	}
	return int(total)
}

// proxyAccountName returns the name of the account of the proxy of the
// instance.
//
// The upstream backend reads the name of it out of the account of the system
// of the instance, and it writes it into the NodeInfo document.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func (s *Service) proxyAccountName(ctx context.Context) string {
	queries := s.queries()
	if queries == nil {
		return ""
	}

	name, err := queries.FederationProxyAccountName(ctx)
	if err != nil {
		// The instance holds no account of the proxy, and the upstream
		// backend creates one when the federation is turned on.
		return ""
	}
	return name
}

// themeColorOf returns the colour of the theme of the instance.
//
// The upstream backend writes the colour of the theme of the instance into the
// NodeInfo document, and it writes the colour of the upstream backend when
// the instance holds none.
//
// Source: packages/backend/src/server/NodeinfoServerService.ts
func themeColorOf(settings *meta.Meta) string {
	if settings.ThemeColor != nil && *settings.ThemeColor != "" {
		return *settings.ThemeColor
	}
	return "#7B5CFF"
}

// stringOf returns the text of a pointer of a text.
//
// The upstream backend writes a field that holds nothing as nothing at all,
// and not as an empty text, so that a client of the NodeInfo document can
// tell the two apart.
func stringOf(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// versionOf returns the version of the software of the instance.
//
// The upstream backend writes the version of the backend into the NodeInfo
// document, and the port writes the version of the port, because the port is
// not the upstream backend.
func versionOf() string {
	return appinfo.Version
}

// acceptsXRD reports whether the caller asked for the vocabulary of the XML.
//
// The upstream backend asks the caller with the header `Accept`, and it
// answers with the vocabulary of the XML only when the caller named it.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func acceptsXRD(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return false
	}

	for _, part := range strings.Split(accept, ",") {
		media := strings.TrimSpace(part)
		if index := strings.IndexByte(media, ';'); index >= 0 {
			media = strings.TrimSpace(media[:index])
		}
		if strings.EqualFold(media, XRDXML) {
			return true
		}
	}

	return false
}

// webFingerXRD builds the WebFinger of an account in the vocabulary of the
// XML.
//
// The upstream backend writes the subject of the account and the links of it
// into the document of it.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func webFingerXRD(subject string, links ...map[string]any) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	builder.WriteString(`<XRD xmlns="http://docs.oasis-open.org/ns/xri/xrd-1.0">`)
	builder.WriteString("<Subject>" + escapeXMLValue(subject) + "</Subject>")
	for _, link := range links {
		builder.WriteString("<Link")
		for _, name := range []string{"rel", "type", "href", "template"} {
			value, ok := link[name]
			if !ok {
				continue
			}
			text, ok := value.(string)
			if !ok {
				continue
			}
			builder.WriteString(" " + name + `="` + escapeXMLAttribute(text) + `"`)
		}
		builder.WriteString("/>")
	}
	builder.WriteString("</XRD>")
	return builder.String()
}

// hostMetaXRD builds the host-meta of the instance in the vocabulary of the
// XML.
//
// The upstream backend writes the address of the WebFinger into the template
// of the link of it.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func hostMetaXRD(template string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>` +
		`<XRD xmlns="http://docs.oasis-open.org/ns/xri/xrd-1.0">` +
		`<Link rel="lrdd" type="` + XRDXML + `" template="` + escapeXMLAttribute(template) + `"/>` +
		`</XRD>`
}

// escapeXMLValue escapes the text of an element of the vocabulary of the XML.
//
// The rules are the ones of the upstream misc/prelude/xml, which escapes the
// five characters that the vocabulary of the XML reserves.
//
// Source: packages/backend/src/misc/prelude/xml.ts
func escapeXMLValue(value string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(value)
}

// escapeXMLAttribute escapes the text of an attribute of the vocabulary of the
// XML.
//
// The rules are the ones of the upstream misc/prelude/xml.
//
// Source: packages/backend/src/misc/prelude/xml.ts
func escapeXMLAttribute(value string) string {
	return escapeXMLValue(value)
}

// writeJSONBody writes a JSON document into a response.
//
// The response holds the status of it already, because the caller of it
// writes the headers of the document before it builds it.
func (s *Service) writeJSONBody(w http.ResponseWriter, body any) {
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.logger.Error("write the document of the discovery of the instance", "error", err)
	}
}
