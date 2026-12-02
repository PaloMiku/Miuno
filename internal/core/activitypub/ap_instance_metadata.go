/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"golang.org/x/net/html"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The size of the body of an answer of the metadata that the port reads.
//
// The upstream backend reads the answers of the metadata without a limit, and
// the port reads at most a megabyte of them, because an instance of the
// federation that answers with a body that has no end is an instance that the
// worker of the metadata would wait for in vain.
const metadataBodyLimit = 1024 * 1024

// The kinds of the nodeinfo that the well-known document of an instance names.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:147
const (
	nodeinfoRelation1_0 = "http://nodeinfo.diaspora.software/ns/schema/1.0"
	nodeinfoRelation2_0 = "http://nodeinfo.diaspora.software/ns/schema/2.0"
	nodeinfoRelation2_1 = "http://nodeinfo.diaspora.software/ns/schema/2.1"
)

// InstanceMetadataRefresher reads the metadata of the instances of the
// federation anew, and it holds the name of the software of them and the
// counts of them and the pictures of them up to date.
//
// The upstream backend holds the service FetchInstanceMetadataService, and the
// port declares the part of it that the workers of the federation need as one
// interface, because the port and the upstream backend hold the client of the
// requests in different ways.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts
type InstanceMetadataRefresher interface {
	// RefreshIfStale reads the metadata of an instance anew when the last
	// read of it lies further back than a day.
	//
	// The reading goes on beside the work of the caller, and the caller is
	// never held by it.
	//
	// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:63
	RefreshIfStale(ctx context.Context, host string)
}

// SQLInstanceMetadata reads the metadata of the instances of the federation
// out of the documents of them, and it writes the readings into the rows of
// the instances.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts
type SQLInstanceMetadata struct {
	// Pool is the database connection pool of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Client sends the requests of the metadata to the other instances.
	Client HTTPDoer

	// InstanceURL is the address of the instance of the port, and the agent
	// that the requests of the metadata name themselves by follows from it.
	InstanceURL string

	// Logger writes the notices of the reader of the metadata.
	Logger *Logger

	// metadataMu guards the map of the readings that go on.
	//
	// The upstream backend locks the reading of the metadata of one instance
	// in the storage of Redis for the half of a minute, and the port holds
	// the readings that go on in the memory of the process instead.
	//
	// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:42
	metadataMu sync.Mutex

	// metadataInFlight holds the instances whose metadata is being read.
	metadataInFlight map[string]bool
	metadataAttempts map[string]time.Time
}

// metadataFreshFor is the time that a reading of the metadata of an instance
// stays young.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:66
const metadataFreshFor = 24 * time.Hour

func metadataImageURLPresent(value *string) bool {
	return value != nil && strings.TrimSpace(*value) != ""
}

func metadataIsFresh(instance *federatedinstance.Instance, now time.Time) bool {
	return instance != nil && instance.InfoUpdatedAt != nil && now.Sub(*instance.InfoUpdatedAt) < metadataFreshFor &&
		(metadataImageURLPresent(instance.IconURL) || metadataImageURLPresent(instance.FaviconURL))
}

// RefreshIfStale reads the metadata of an instance anew when the last read of
// it lies further back than a day.
//
// The upstream backend reads the row of the instance first - the instance that
// the statistics of the instance of the port count is registered when the row
// of it is missing - and an instance that is in no row is an instance whose
// metadata is read for nothing. A reading that is young enough is kept, and
// the reading that goes on already is not begun again: the upstream backend
// locks it in the storage of Redis, and the port holds it in the memory of the
// process. The reading itself goes on beside the work of the caller.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:63
func (r *SQLInstanceMetadata) RefreshIfStale(ctx context.Context, host string) {
	if r == nil || r.Client == nil {
		return
	}

	instance, err := r.instanceOf(ctx, host)
	if err != nil {
		r.Logger.Warn("ap: read the row of the instance of the metadata", "host", host, "error", err)
		return
	}
	if instance == nil {
		return
	}

	missingIcons := !metadataImageURLPresent(instance.IconURL) && !metadataImageURLPresent(instance.FaviconURL)
	if metadataIsFresh(instance, time.Now()) {
		return
	}

	if !r.metadataBegun(host, missingIcons) {
		return
	}
	go r.refresh(context.Background(), instance)
}

// instanceOf reads the row of an instance of the federation, and it registers
// the instance when the row of it is missing and the statistics of the
// instance of the port count the instances of the federation.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts:69
func (r *SQLInstanceMetadata) instanceOf(ctx context.Context, host string) (*federatedinstance.Instance, error) {
	settings, err := meta.Load(ctx, r.Pool)
	if err != nil {
		return nil, err
	}

	instances := federatedinstance.NewService(r.Pool, r.Queries)
	if settings != nil && settings.EnableStatsForFederatedInstances {
		return instances.FetchOrRegister(ctx, host)
	}
	return instances.Fetch(ctx, host)
}

// metadataBegun marks the reading of the metadata of an instance as one that
// goes on, and it tells that the reading may begin when no reading of it went
// on.
func (r *SQLInstanceMetadata) metadataBegun(host string, missingIcons bool) bool {
	puny := federatedinstance.ToPuny(host)
	now := time.Now()
	r.metadataMu.Lock()
	defer r.metadataMu.Unlock()
	if r.metadataInFlight[puny] {
		return false
	}
	if missingIcons {
		if last, ok := r.metadataAttempts[puny]; ok && now.Sub(last) < metadataFreshFor {
			return false
		}
		delete(r.metadataAttempts, puny)
		if len(r.metadataAttempts) > 1024 {
			for host, last := range r.metadataAttempts {
				if now.Sub(last) >= metadataFreshFor {
					delete(r.metadataAttempts, host)
				}
			}
		}
		if len(r.metadataAttempts) >= 4096 {
			return false
		}
		if r.metadataAttempts == nil {
			r.metadataAttempts = map[string]time.Time{}
		}
		r.metadataAttempts[puny] = now
	}
	if r.metadataInFlight == nil {
		r.metadataInFlight = map[string]bool{}
	}
	r.metadataInFlight[puny] = true
	return true
}

// metadataDone takes the mark of the reading of the metadata of an instance
// out of the memory of the process, because the reading ended - well or
// badly.
func (r *SQLInstanceMetadata) metadataDone(host string) {
	puny := federatedinstance.ToPuny(host)
	r.metadataMu.Lock()
	defer r.metadataMu.Unlock()
	delete(r.metadataInFlight, puny)
}

// nodeinfoDocument holds the metadata of the software of an instance that the
// document of the nodeinfo of it names.
//
// The upstream backend reads the document without the types of it, and the
// port reads the parts of it that the metadata of an instance needs out of the
// document, so that a document that names a part in a kind that was not
// expected does not take the whole reading down.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:15
type nodeinfoDocument map[string]any

// refresh reads the documents of an instance and writes what they name into
// the row of it.
//
// The upstream backend reads the nodeinfo, the page of the instance and the
// manifest of it beside one another, and a document that cannot be read leaves
// the parts that follow it empty: a reading that fails in one of its three
// parts still writes the parts that it read.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:70
func (r *SQLInstanceMetadata) refresh(ctx context.Context, instance *federatedinstance.Instance) {
	defer r.metadataDone(instance.Host)

	host := instance.Host
	info := r.fetchNodeinfo(ctx, host)
	dom := r.fetchDom(ctx, host)
	manifest := r.fetchManifest(ctx, host)

	updates := map[string]any{
		"infoUpdatedAt": time.Now().UTC(),
	}

	// The upstream backend names the software of the instance with a question
	// mark when the nodeinfo of it names no name, because an instance that
	// names no software is an instance the row of which still says so.
	if info != nil {
		software := nestedOf(*info, "software")
		if name := textOf(software, "name"); name != "" {
			updates["softwareName"] = strings.ToLower(name)
		} else {
			updates["softwareName"] = "?"
		}
		if version := textOf(software, "version"); version != "" {
			updates["softwareVersion"] = version
		}
		if open, ok := (*info)["openRegistrations"].(bool); ok {
			updates["openRegistrations"] = open
		}
		metadata := nestedOf(*info, "metadata")
		maintainer := nestedOf(metadata, "maintainer")
		updates["maintainerName"] = nullableText(textOf(maintainer, "name"))
		updates["maintainerEmail"] = nullableText(textOf(maintainer, "email"))
	}

	name := siteNameOf(info, dom, manifest)
	if name != "" {
		updates["name"] = name
	}
	if description := descriptionOf(info, dom, manifest); description != "" {
		updates["description"] = description
	}

	favicon := r.faviconOf(ctx, host, dom)
	icon := iconAddressOf(host, dom, manifest)
	if icon != "" || favicon != "" {
		if icon != "" && !strings.Contains(icon, "data:image/png;base64") {
			updates["iconUrl"] = icon
		} else {
			updates["iconUrl"] = nullableText(favicon)
		}
	}
	if favicon != "" {
		updates["faviconUrl"] = favicon
	}
	if themeColor := themeColorOf(info, dom, manifest); themeColor != "" {
		updates["themeColor"] = themeColor
	}

	if err := federatedinstance.NewService(r.Pool, r.Queries).Update(ctx, instance.ID, updates); err != nil {
		r.Logger.Warn("ap: write the metadata of the instance down", "host", host, "error", err)
	}
}

// fetchNodeinfo reads the document of the nodeinfo of an instance.
//
// The well-known document of it names the addresses of the nodeinfo of the
// three kinds that exist, and the reader prefers the newest of them.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:141
func (r *SQLInstanceMetadata) fetchNodeinfo(ctx context.Context, host string) *nodeinfoDocument {
	wellknown, err := r.getJSON(ctx, "https://"+host+"/.well-known/nodeinfo")
	if err != nil {
		return nil
	}

	links, ok := wellknown["links"].([]any)
	if !ok {
		return nil
	}
	for _, candidate := range []string{nodeinfoRelation2_1, nodeinfoRelation2_0, nodeinfoRelation1_0} {
		for _, item := range links {
			link, ok := item.(map[string]any)
			if !ok || textOf(link, "rel") != candidate {
				continue
			}
			if href := textOf(link, "href"); href != "" {
				return r.readNodeinfo(ctx, href)
			}
		}
	}
	return nil
}

// readNodeinfo reads the document of the nodeinfo that the well-known
// document of an instance named.
func (r *SQLInstanceMetadata) readNodeinfo(ctx context.Context, href string) *nodeinfoDocument {
	document, err := r.getJSON(ctx, href)
	if err != nil {
		return nil
	}
	result := nodeinfoDocument(document)
	return &result
}

// fetchDom reads the page of an instance and reads the tree of the document
// of it out of the text of it.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:176
func (r *SQLInstanceMetadata) fetchDom(ctx context.Context, host string) *html.Node {
	raw, err := r.get(ctx, "https://"+host+"/")
	if err != nil {
		return nil
	}
	document, err := html.Parse(strings.NewReader(string(raw)))
	if err != nil {
		return nil
	}
	return document
}

// fetchManifest reads the manifest of an instance, which names the pictures
// of it and the name of it.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:194
func (r *SQLInstanceMetadata) fetchManifest(ctx context.Context, host string) map[string]any {
	manifest, err := r.getJSON(ctx, "https://"+host+"/manifest.json")
	if err != nil {
		return nil
	}
	return manifest
}

// faviconOf answers the address of the small picture of an instance.
//
// The page of the instance names it in the last of the links that hold the
// mark of the icon, and an instance whose page names none is asked for the
// picture that lies in the usual place of it.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:206
func (r *SQLInstanceMetadata) faviconOf(ctx context.Context, host string, dom *html.Node) string {
	base := "https://" + host
	if dom != nil {
		for _, link := range reversedLinksOf(dom) {
			if attributeOf(link, "rel") == "icon" {
				return resolveOf(base, attributeOf(link, "href"))
			}
		}
	}

	favicon := base + "/favicon.ico"
	if r.reaches(ctx, favicon) {
		return favicon
	}
	return ""
}

// iconOf answers the address of the picture of an instance that the pages of
// the accounts of it show.
//
// The manifest of the instance names it first, and the page of it names it in
// the links of the pictures of the apple and the icons of it after that.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:231
func iconAddressOf(host string, dom *html.Node, manifest map[string]any) string {
	base := "https://" + host
	icons, ok := manifest["icons"].([]any)
	if ok && len(icons) > 0 {
		if first, ok := icons[0].(map[string]any); ok {
			if src := textOf(first, "src"); src != "" {
				return resolveOf(base, src)
			}
		}
	}

	if dom != nil {
		for _, mark := range []string{"apple-touch-icon-precomposed", "apple-touch-icon", "icon"} {
			for _, link := range reversedLinksOf(dom) {
				for _, word := range strings.Fields(attributeOf(link, "rel")) {
					if word == mark {
						return resolveOf(base, attributeOf(link, "href"))
					}
				}
			}
		}
	}
	return ""
}

// themeColorOf answers the color of the theme of an instance.
//
// The nodeinfo of the instance names it first, the page of it names it in the
// meta of the theme after that, and the manifest of it names it last. The
// port reads the colors that the settings of the themes of the federation
// name - the ones of the six and the three digits of the hexadecimal and the
// ones of the three numbers of the light - and a color that is none of them
// is a color that the row of the instance holds nothing of.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:265
func themeColorOf(info *nodeinfoDocument, dom *html.Node, manifest map[string]any) string {
	var raw string
	if info != nil {
		raw = textOf(nestedOf(*info, "metadata"), "themeColor")
	}
	if raw == "" && dom != nil {
		raw = contentOfMeta(dom, "name", "theme-color")
	}
	if raw == "" && manifest != nil {
		raw = textOf(manifest, "theme_color")
	}
	return hexColorOf(raw)
}

// siteNameOf answers the name of an instance.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:282
func siteNameOf(info *nodeinfoDocument, dom *html.Node, manifest map[string]any) string {
	if info != nil {
		metadata := nestedOf(*info, "metadata")
		if name := textOf(metadata, "nodeName"); name != "" {
			return name
		}
		if name := textOf(metadata, "name"); name != "" {
			return name
		}
	}
	if dom != nil {
		if title := contentOfMeta(dom, "property", "og:title"); title != "" {
			return title
		}
	}
	if manifest != nil {
		if name := textOf(manifest, "name"); name != "" {
			return name
		}
		return textOf(manifest, "short_name")
	}
	return ""
}

// descriptionOf answers the description of an instance.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:305
func descriptionOf(info *nodeinfoDocument, dom *html.Node, manifest map[string]any) string {
	if info != nil {
		metadata := nestedOf(*info, "metadata")
		if description := textOf(metadata, "nodeDescription"); description != "" {
			return description
		}
		if description := textOf(metadata, "description"); description != "" {
			return description
		}
	}
	if dom != nil {
		if description := contentOfMeta(dom, "name", "description"); description != "" {
			return description
		}
		if description := contentOfMeta(dom, "property", "og:description"); description != "" {
			return description
		}
	}
	if manifest != nil {
		if name := textOf(manifest, "name"); name != "" {
			return name
		}
		return textOf(manifest, "short_name")
	}
	return ""
}

// getJSON reads a document of the JSON out of another instance.
func (r *SQLInstanceMetadata) getJSON(ctx context.Context, target string) (map[string]any, error) {
	raw, err := r.get(ctx, target)
	if err != nil {
		return nil, err
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("the answer of %s holds no document of the JSON: %w", target, err)
	}
	return document, nil
}

// get reads the body of an answer of another instance.
func (r *SQLInstanceMetadata) get(ctx context.Context, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", appinfo.UserAgent(r.InstanceURL))

	res, err := r.Client.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, &StatusError{
			StatusCode: res.StatusCode,
			Message:    fmt.Sprintf("the request to %s answered with the status %d", target, res.StatusCode),
		}
	}

	return io.ReadAll(io.LimitReader(res.Body, metadataBodyLimit))
}

// reaches tells whether the usual place of the small picture of an instance
// holds one.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:219
func (r *SQLInstanceMetadata) reaches(ctx context.Context, target string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", appinfo.UserAgent(r.InstanceURL))

	res, err := r.Client.Do(ctx, req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, metadataBodyLimit))

	return res.StatusCode >= 200 && res.StatusCode < 300
}

// textOf answers the text that a document names at a key, and it answers with
// nothing when the document names the key in a kind that is not a text.
func textOf(document map[string]any, key string) string {
	if document == nil {
		return ""
	}
	value, _ := document[key].(string)
	return value
}

// nestedOf answers the document that a document holds at a key, and it answers
// with nothing when the document holds something else there.
func nestedOf(document map[string]any, key string) map[string]any {
	if document == nil {
		return nil
	}
	nested, _ := document[key].(map[string]any)
	return nested
}

// nullableText answers a text for the row of an instance, and it answers with
// nothing when the text is empty, because a row that holds an empty text and
// a row that holds no text are the same thing to the ones who read it.
func nullableText(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// reversedLinksOf answers the links of a document, from the last one to the
// first one, because the last link of the pictures of an instance is the one
// that the upstream backend holds.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:213
func reversedLinksOf(dom *html.Node) []*html.Node {
	links := allElementsOf(dom, "link")
	for i, j := 0, len(links)-1; i < j; i, j = i+1, j-1 {
		links[i], links[j] = links[j], links[i]
	}
	return links
}

// allElementsOf answers the elements of a kind that a document holds, in the
// order of the document.
func allElementsOf(dom *html.Node, kind string) []*html.Node {
	elements := []*html.Node{}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == kind {
			elements = append(elements, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(dom)
	return elements
}

// attributeOf answers the value that an element names for an attribute.
func attributeOf(node *html.Node, name string) string {
	for _, attribute := range node.Attr {
		if attribute.Key == name {
			return attribute.Val
		}
	}
	return ""
}

// contentOfMeta answers the content of the first meta of a document that the
// kind and the mark of it name.
func contentOfMeta(dom *html.Node, kind, mark string) string {
	for _, node := range allElementsOf(dom, "meta") {
		if attributeOf(node, kind) == mark {
			return attributeOf(node, "content")
		}
	}
	return ""
}

// resolveOf answers the address that a page of an instance names for a
// picture of it, and an address that is whole already is kept as it is.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:216
func resolveOf(base, href string) string {
	if href == "" {
		return ""
	}
	parsed, err := url.Parse(href)
	if err != nil {
		return ""
	}
	origin, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return origin.ResolveReference(parsed).String()
}

// hexColorOf answers a color in the form of the six digits of the hexadecimal,
// and it answers with nothing when the color is one the reader of the colors
// cannot read.
//
// The upstream backend reads the colors with the package tinycolor, which
// reads the colors of the words of the language as well, and the port reads
// the forms that the settings of the themes of the federation name - the ones
// of the digits of the hexadecimal and the ones of the three numbers of the
// light.
//
// Source: packages/backend/src/core/FetchInstanceMetadataService.ts:273
func hexColorOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if numbers, ok := rgbColorOf(raw); ok {
		return fmt.Sprintf("#%02x%02x%02x", numbers[0], numbers[1], numbers[2])
	}
	if !strings.HasPrefix(raw, "#") {
		return ""
	}
	digits := raw[1:]
	switch len(digits) {
	case 3:
		for index := 0; index < len(digits); index++ {
			if !isHexDigit(digits[index]) {
				return ""
			}
		}
		return "#" + hexDigitPair(digits[0]) + hexDigitPair(digits[1]) + hexDigitPair(digits[2])
	case 6:
		for index := 0; index < len(digits); index++ {
			if !isHexDigit(digits[index]) {
				return ""
			}
		}
		return "#" + strings.ToLower(digits)
	}
	return ""
}

// rgbColorOf reads the color that the three numbers of the light name.
func rgbColorOf(raw string) ([3]int, bool) {
	var numbers [3]int
	if !strings.HasPrefix(raw, "rgb(") || !strings.HasSuffix(raw, ")") {
		return numbers, false
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(raw, "rgb("), ")"), ",")
	if len(parts) != 3 {
		return numbers, false
	}
	for i, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || value < 0 || value > 255 {
			return numbers, false
		}
		numbers[i] = value
	}
	return numbers, true
}

func isHexDigit(digit byte) bool {
	return digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f' || digit >= 'A' && digit <= 'F'
}

// hexDigitPair answers the two digits of the hexadecimal that a digit of the
// short form of a color holds twice.
func hexDigitPair(digit byte) string {
	return strings.ToLower(strings.Repeat(string(digit), 2))
}
