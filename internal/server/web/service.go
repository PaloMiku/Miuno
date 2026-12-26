/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/httpgzip"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// Service serves the pages of the instance.
//
// The upstream backend serves the pages of the browser on the same address as
// the rest of the routes of the instance, and the port does the same.
type Service struct {
	// cfg is the configuration of the instance.
	cfg *config.Config

	// logger writes the notices of the backend.
	logger *slog.Logger

	// pool returns the database connection pool, and it returns nothing when
	// the instance holds no database yet.
	//
	// The routes of the pages of the instance are registered when the server
	// of the port is built, and the pool of the instance is handed to it
	// afterwards.
	pool func() *db.Pool

	// assets reads the files of the build of the frontend.
	assets *assetsLoader

	// tickets holds the tickets of the sign ins through a service, which the
	// page that finishes one spends for the token of the account.
	tickets *ticketStore

	// deps holds the services of the instance, which the server hands over
	// after the routes are registered.
	//
	// The pages read the accounts, the notes and the pages of the instance,
	// and they ask the services of the composition root rather than building
	// their own: a service built here is a second object, and the state it
	// keeps is the state of that call.
	deps *api.Deps
}

// Options are the settings of the pages of the instance.
type Options struct {
	// Pool returns the database connection pool of the instance.
	Pool func() *db.Pool
	// Config is the configuration of the instance.
	Config *config.Config
	// Logger writes the notices of the backend.
	Logger *slog.Logger
}

// New returns the service that serves the pages of the instance.
func New(opts Options) *Service {
	return &Service{
		cfg:     opts.Config,
		logger:  opts.Logger,
		pool:    opts.Pool,
		assets:  &assetsLoader{cfg: opts.Config},
		tickets: newTicketStore(),
	}
}

// SetLogger replaces the logger of the service.
func (s *Service) SetLogger(l *slog.Logger) { s.logger = l }

// SetDeps hands the services of the instance to the pages.
func (s *Service) SetDeps(deps *api.Deps) { s.deps = deps }

// AssetsReady tells whether the files of the build of the frontend the pages
// read are on the disk, for the readiness of the instance.
//
// The readiness of an instance whose frontend is missing or half copied is a
// readiness that must fail: the pages would serve a document that asks the
// browser for files that answer 404. A configuration that names no frontend
// fails as well, because an instance that promises pages and holds no build
// of them is an instance that is not ready to serve the traffic.
func (s *Service) AssetsReady() error {
	if s.cfg == nil || s.cfg.Frontend.Dir == "" {
		return errors.New("frontend.dir is not configured")
	}
	for _, name := range []string{"vite/manifest.json", "vite/loader/boot.js"} {
		if _, err := os.Stat(filepath.Join(s.cfg.Frontend.Dir, filepath.FromSlash(name))); err != nil {
			return fmt.Errorf("frontend/%s: %w", name, err)
		}
	}
	return nil
}

// settings reads the settings of the instance.
//
// The upstream backend reads the settings of the instance out of the table of
// them, and it reads them for every page that it serves.
func (s *Service) settings(ctx context.Context) (*meta.Meta, error) {
	pool := s.pool()
	if pool == nil {
		return nil, errNoDatabase
	}
	return meta.Load(ctx, pool)
}

// metaJSON renders the settings of the instance for the document.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData,
// which writes the detailed settings of the instance into the document.
//
// The JSON goes into a script of the document as the JSON of it, so that the
// browser reads that script and parses it. The upstream backend escapes the
// characters that would end the script, and the port does the same.
func (s *Service) metaJSON(ctx context.Context) (template.JS, error) {
	pool := s.pool()
	if pool == nil {
		return "", nil
	}

	packed, err := s.deps.Meta.PackDetailed(ctx)
	if err != nil {
		return "", err
	}

	raw, err := htmlSafeJSON(packed)
	if err != nil {
		return "", err
	}

	return template.JS(raw), nil
}

// instanceName returns the name of the instance.
//
// The upstream backend names the instance with the name of it and with the
// name of the machine of it when the administration names none.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) instanceName(settings *meta.Meta) string {
	if settings.Name != nil && *settings.Name != "" {
		return *settings.Name
	}
	return appinfo.Name
}

// iconURL returns the icon of the instance.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) iconURL(settings *meta.Meta) string {
	if settings.IconURL != nil && *settings.IconURL != "" {
		return *settings.IconURL
	}
	return ""
}

// appleTouchIconURL returns the picture of the icon of the application of the
// instance.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) appleTouchIconURL(settings *meta.Meta) string {
	if settings.App512IconURL != nil && *settings.App512IconURL != "" {
		return *settings.App512IconURL
	}
	return ""
}

// themeColor returns the colour of the theme of the instance.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) themeColor(settings *meta.Meta) string {
	if settings.ThemeColor != nil && *settings.ThemeColor != "" {
		return *settings.ThemeColor
	}
	return defaultThemeColor
}

// serverErrorImageURL returns the picture of the page of the error.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) serverErrorImageURL(settings *meta.Meta) string {
	if settings.ServerErrorImageURL != nil && *settings.ServerErrorImageURL != "" {
		return *settings.ServerErrorImageURL
	}
	return defaultServerErrorImageURL
}

// infoImageURL returns the picture of the page of the information.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
// The instance ships no picture of its empty results, so it names none unless
// the administrator sets one; the clients keep their own then.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) infoImageURL(settings *meta.Meta) string {
	if settings.InfoImageURL != nil && *settings.InfoImageURL != "" {
		return *settings.InfoImageURL
	}
	return ""
}

// notFoundImageURL returns the picture of the page that is not found.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) notFoundImageURL(settings *meta.Meta) string {
	if settings.NotFoundImageURL != nil && *settings.NotFoundImageURL != "" {
		return *settings.NotFoundImageURL
	}
	return defaultNotFoundImageURL
}

// page builds the data of a page of the instance.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
func (s *Service) page(ctx context.Context) (Page, error) {
	data, err := s.commonData(ctx)
	if err != nil {
		return Page{}, err
	}

	clientEntry, err := scriptValueOrNull(entryOf(data.FrontendViteFiles))
	if err != nil {
		return Page{}, err
	}
	clientPreloads, err := scriptValue(modulePreloadsOf(data.FrontendViteFiles))
	if err != nil {
		return Page{}, err
	}
	embedEntry, err := scriptValueOrNull(entryOf(data.FrontendEmbedViteFiles))
	if err != nil {
		return Page{}, err
	}
	langsValue, err := scriptValue(data.Langs)
	if err != nil {
		return Page{}, err
	}

	return Page{
		ApplicationName:      applicationName,
		Comment:              template.HTML(comment),
		Data:                 data,
		ClientEntry:          clientEntry,
		ClientModulePreloads: clientPreloads,
		EmbedEntry:           embedEntry,
		Langs:                langsValue,
		GeneratedAt:          data.Now.UnixMilli(),
	}, nil
}

// entryOf returns the entry point of the given build of the frontend.
//
// The upstream backend writes the entry point of the build of the frontend
// into the document, and it writes nothing when the build of the frontend is
// not there.
func entryOf(files *ViteFiles) any {
	if files == nil {
		return nil
	}
	return files.EntryJS
}

// modulePreloadsOf returns the files that the page preloads before the entry
// point of the build of the frontend.
//
// The upstream backend writes an empty list when the build of the frontend is
// not there.
func modulePreloadsOf(files *ViteFiles) []string {
	if files == nil || files.ModulePreloads == nil {
		return []string{}
	}
	return files.ModulePreloads
}

// writeBaseHTML answers with a document that boots the client.
//
// The document names the files of the build of the frontend that it boots, so
// it has to reach the browser whenever that build changes on disk. The
// browser keeps the document but asks the instance whether the copy of it is
// still current before it uses that copy.
func (s *Service) writeBaseHTML(w http.ResponseWriter, r *http.Request, body string) {
	if s.hasFrontendBuild() {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		// Without a build of the frontend the document boots the server of
		// the development, which a deployment may turn off at any moment.
		w.Header().Set("Cache-Control", "no-store")
	}

	etag := documentETag(body)
	w.Header().Set("ETag", etag)
	if requestMatchesETag(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	s.writeHTML(w, r, body)
}

// hasFrontendBuild reports whether the instance serves a build of the
// frontend.
func (s *Service) hasFrontendBuild() bool {
	if s == nil || s.assets == nil {
		return false
	}
	return s.assets.load().Status.Manifest
}

// generatedAtAttribute is the attribute that the document carries the moment
// that it was written at in.
//
// The moment changes with every request, and the document is the same
// document for as long as the values of it are the same, so the moment is
// left out of the sign that names the document.
var generatedAtAttribute = regexp.MustCompile(` data-generated-at="[0-9]+"`)

// documentETag returns the sign that names a document of the instance.
func documentETag(body string) string {
	normalized := generatedAtAttribute.ReplaceAllString(body, "")
	sum := sha256.Sum256([]byte(normalized))
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// requestMatchesETag reports whether the request carries the sign of the
// document that the instance would answer with.
func requestMatchesETag(r *http.Request, etag string) bool {
	if r == nil {
		return false
	}

	for _, candidate := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || candidate == etag || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}

	return false
}

// writeHTML answers with a page of the instance.
//
// The upstream backend answers the pages of it with the content type of the
// HTML.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) writeHTML(w http.ResponseWriter, r *http.Request, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Add("Vary", "Accept-Encoding")
	if len(body) >= httpgzip.MinSize && httpgzip.Accepts(r.Header.Get("Accept-Encoding")) {
		gw := httpgzip.NewWriter(w, r.Method != http.MethodHead)
		gw.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			if _, err := gw.Write([]byte(body)); err != nil {
				s.logger.Error("write the page of the instance", "error", err)
			}
		}
		if err := gw.Close(); err != nil {
			s.logger.Error("close the compressed page of the instance", "error", err)
		}
		return
	}
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(body)); err != nil {
		s.logger.Error("write the page of the instance", "error", err)
	}
}

// renderBase answers with the base page of the instance.
//
// The rules are the ones of the upstream renderBase of the
// ClientServerService: the page carries the banner, the name and the
// description of the instance. The port answers the page with the cache of
// the document of the instance instead of the half a minute of the upstream
// backend, so that a build of the frontend that is replaced on disk reaches
// the browser on the next refresh.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) renderBase(w http.ResponseWriter, r *http.Request, noindex bool) {
	ctx := r.Context()

	page, err := s.page(ctx)
	if err != nil {
		s.logger.Error("read the settings of the instance", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	settings, err := s.settings(ctx)
	if err != nil {
		s.logger.Error("read the settings of the instance", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	page.Title = s.instanceName(settings)
	if settings.Description != nil {
		page.Desc = plainText(*settings.Description)
		page.HasDesc = true
	}
	if settings.BannerURL != nil {
		page.Img = *settings.BannerURL
	}
	page.Noindex = noindex

	body, err := render("base", page)
	if err != nil {
		s.logger.Error("render the page of the instance", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeBaseHTML(w, r, body)
}

// plainText turns the description of the instance into text.
//
// The rules are the ones of the upstream misc/html-to-plain-text, which keeps
// the words of the description and drops the tags of it.
//
// Source: packages/backend/src/misc/html-to-plain-text.ts
func plainText(html string) string {
	var out strings.Builder
	depth := 0

	for i := 0; i < len(html); i++ {
		switch html[i] {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				out.WriteByte(html[i])
			}
		}
	}

	return strings.Join(strings.Fields(out.String()), " ")
}

// clientContext renders the object of a page for the document.
//
// The rules are the ones of the upstream htmlSafeJsonStringify.
func clientContext(value any) (template.JS, error) {
	raw, err := htmlSafeJSON(value)
	if err != nil {
		return "", err
	}
	return template.JS(raw), nil
}

// decodeJSON reads a JSON document of the browser.
//
// The frontend of the upstream backend reads the object of the page out of a
// script of the document, and the port writes the same object there.
func decodeJSON(raw []byte, out any) error {
	return json.Unmarshal(raw, out)
}

// stringOf reads a string out of a packed object.
func stringOf(value map[string]any, name string) string {
	text, _ := value[name].(string)
	return text
}

// objectOf reads an object out of a packed object.
func objectOf(value map[string]any, name string) map[string]any {
	object, _ := value[name].(map[string]any)
	return object
}

// describeError writes the notice of a failure of the page of the instance.
func (s *Service) describeError(what string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	s.logger.Error("the page of the instance failed", "what", what, "error", err)
}

// instanceURL returns the address of the instance.
//
// The upstream backend writes the address of the instance into the document
// without the slash at the end of it.
func (s *Service) instanceURL() string {
	if s.cfg == nil {
		return ""
	}
	return trimSuffixSlash(s.cfg.URL)
}
