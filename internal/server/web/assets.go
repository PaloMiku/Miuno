/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"context"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/frontend"
)

// The languages of the interface that the instance offers.
//
// Miuno ships the interface in English, Japanese, Simplified Chinese and
// Traditional Chinese, which are the locales of web/locales. The browser reads
// the list out of the document, and it refuses a language that is not in it.
var langs = []string{
	"en-US", "ja-JP", "zh-CN", "zh-TW",
}

// The pictures that the upstream backend names when the administration names
// none.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
const (
	defaultThemeColor          = "#7B5CFF"
	defaultServerErrorImageURL = "/static-assets/miuno/illustrations/server-error.webp"
	defaultNotFoundImageURL    = "/static-assets/miuno/illustrations/not-found.webp"
)

// CommonData holds the values that every page of the instance carries.
//
// The rules are the ones of the upstream CommonData.
//
// Source: packages/backend/src/server/web/views/_.ts
type CommonData struct {
	// Version is the version of the software of the instance.
	Version string
	// InstanceURL is the address of the instance.
	InstanceURL string
	// InstanceName is the name of the instance.
	InstanceName string
	// IconURL is the icon of the instance.
	IconURL string
	// AppleTouchIconURL is the picture of the icon of the application of the
	// instance.
	AppleTouchIconURL string
	// ThemeColor is the colour of the theme of the instance.
	ThemeColor string
	// ServerErrorImageURL is the picture of the page of the error.
	ServerErrorImageURL string
	// InfoImageURL is the picture of the page of the information.
	InfoImageURL string
	// NotFoundImageURL is the picture of the page that is not found.
	NotFoundImageURL string
	// Langs lists the languages of the interface.
	Langs []string
	// FederationEnabled tells whether the instance federates.
	FederationEnabled bool
	// Now is the moment the document was written at.
	Now time.Time
	// FrontendViteFiles names the files of the build of the frontend.
	//
	// It is nil when the build of the frontend is not there, and the document
	// asks the server of the development for the client of it then.
	FrontendViteFiles *ViteFiles
	// FrontendCSS lists the style sheets of the build of the frontend.
	//
	// The style sheets are kept apart from the files of the build, because
	// the build of the frontend may be not there at all, and the document of
	// the instance has to be rendered without it.
	FrontendCSS []string
	// FrontendBootloaderJS is the script that starts the frontend.
	//
	// It is carried as a script of the template, because the library of Go
	// escapes a text that goes into a script when it is a plain string.
	FrontendBootloaderJS template.JS
	// FrontendBootloaderCSS is the style of the screen of the start.
	//
	// It is carried as a style of the template, because the library of Go
	// escapes a text that goes into a style when it is a plain string.
	FrontendBootloaderCSS template.CSS
	// FrontendEmbedViteFiles names the files of the build of the embedded
	// frontend.
	FrontendEmbedViteFiles *ViteFiles
	// FrontendEmbedCSS lists the style sheets of the build of the embedded
	// frontend.
	FrontendEmbedCSS []string
	// FrontendEmbedBootloaderJS is the script that starts the embedded
	// frontend.
	//
	// It is carried as a script of the template, because the library of Go
	// escapes a text that goes into a script when it is a plain string.
	FrontendEmbedBootloaderJS template.JS
	// FrontendEmbedBootloaderCSS is the style of the screen of the start of
	// the embedded frontend.
	//
	// It is carried as a style of the template, because the library of Go
	// escapes a text that goes into a style when it is a plain string.
	FrontendEmbedBootloaderCSS template.CSS
	// MetaJSON holds the settings of the instance.
	//
	// The upstream backend writes the settings of the instance into a script
	// of the document as the JSON of them, and the browser reads that script
	// and parses it.
	MetaJSON template.JS
}

// ViteFiles names the files of the build of the frontend that the document
// has to load.
//
// The rules are the ones of the upstream HtmlTemplateService.collectViteAssetFiles.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
type ViteFiles struct {
	// EntryJS is the file of the entry point of the frontend.
	EntryJS string
	// CSS lists the style sheets of the entry point.
	CSS []string
	// ModulePreloads lists the files that the entry point loads.
	ModulePreloads []string
}

// assetsLoader reads the files of the build of the frontend.
//
// The upstream backend reads them out of the build of the frontend when it
// serves the first page, and it keeps them for the rest of the life of the
// process. The port keeps them as well, but it reads them again when the
// files of the build change on disk, because the build of the frontend is
// replaced without a restart of the backend.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
type assetsLoader struct {
	mu     sync.Mutex
	assets *frontend.Assets
	// embed holds the files of the build of the embedded frontend.
	embed *frontend.Files
	// cfg is the configuration of the instance.
	cfg *config.Config

	// assetsStamp names the state of the build that assets was read out of.
	assetsStamp buildStamp
	// embedStamp names the state of the build of the embedded frontend that
	// embed was read out of.
	embedStamp buildStamp
}

// buildStamp names the state of the files of a build.
//
// The manifest and the bootloader of a build name the files of it, so the
// state of the three of them tells one build from the next one.
type buildStamp struct {
	manifest      fileStamp
	bootloaderJS  fileStamp
	bootloaderCSS fileStamp
}

// fileStamp tells what is known about a file of a build.
type fileStamp struct {
	exists  bool
	size    int64
	modTime int64
}

// stampOf tells the state of a file of a build.
func stampOf(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{exists: true, size: info.Size(), modTime: info.ModTime().UnixNano()}
}

// stampOfBuild tells the state of the files of the build under dir.
func stampOfBuild(dir string) buildStamp {
	return buildStamp{
		manifest:      stampOf(filepath.Join(dir, "manifest.json")),
		bootloaderJS:  stampOf(filepath.Join(dir, "loader/boot.js")),
		bootloaderCSS: stampOf(filepath.Join(dir, "loader/style.css")),
	}
}

// load reads the files of the build of the frontend.
//
// The rules are the ones of the upstream HtmlTemplateService.prepareFrontendAssets.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (l *assetsLoader) load() *frontend.Assets {
	dir := filepath.Join(l.cfg.Frontend.Dir, frontend.ViteDir)

	l.mu.Lock()
	defer l.mu.Unlock()

	stamp := stampOfBuild(dir)
	if l.assets == nil || stamp != l.assetsStamp {
		assets := frontend.Prepare(l.cfg.Frontend.Dir, l.cfg.Frontend.EmojiDir)
		l.assets = &assets
		l.assetsStamp = stamp
	}

	return l.assets
}

// loadEmbed reads the files of the build of the embedded frontend.
func (l *assetsLoader) loadEmbed() *frontend.Files {
	dir := filepath.Join(l.cfg.Frontend.Dir, frontend.EmbedViteDir)

	l.mu.Lock()
	defer l.mu.Unlock()

	stamp := stampOfBuild(dir)
	if l.embed == nil || stamp != l.embedStamp {
		l.embed = l.readEmbed()
		l.embedStamp = stamp
	}

	return l.embed
}

// readEmbed reads the files of the build of the embedded frontend.
//
// The upstream backend reads the manifest of the build of the embedded
// frontend and the bootloader of it apart from the ones of the build of the
// frontend, because the two builds are two trees of their own.
//
// The port reads the manifest of the build of the embedded frontend out of
// the tree of it, because the package of the frontend reads the manifest of
// the build of the frontend only.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (l *assetsLoader) readEmbed() *frontend.Files {
	dir := filepath.Join(l.cfg.Frontend.Dir, frontend.EmbedViteDir)

	files := &frontend.Files{
		BootloaderJS:  readFile(filepath.Join(dir, "loader/boot.js")),
		BootloaderCSS: readFile(filepath.Join(dir, "loader/style.css")),
	}

	entries, err := readManifest(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return files
	}

	files.EntryJS, files.CSS, files.ModulePreloads = collectViteAssetFiles(entries)
	return files
}

// readFile reads a file of the build of the frontend.
//
// The upstream backend reads the file of the start of the frontend and the
// style of it, and it carries on without them when they are not there.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func readFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}

// commonData collects the values that every page of the instance carries.
//
// The rules are the ones of the upstream HtmlTemplateService.getCommonData.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (s *Service) commonData(ctx context.Context) (CommonData, error) {
	assets := s.assets.load()
	embed := s.assets.loadEmbed()

	metaJSON, err := s.metaJSON(ctx)
	if err != nil {
		return CommonData{}, err
	}

	settings, err := s.settings(ctx)
	if err != nil {
		return CommonData{}, err
	}

	data := CommonData{
		Version:                    appinfo.Version,
		InstanceURL:                strings.TrimSuffix(s.cfg.URL, "/"),
		InstanceName:               s.instanceName(settings),
		IconURL:                    s.iconURL(settings),
		AppleTouchIconURL:          s.appleTouchIconURL(settings),
		ThemeColor:                 s.themeColor(settings),
		ServerErrorImageURL:        s.serverErrorImageURL(settings),
		InfoImageURL:               s.infoImageURL(settings),
		NotFoundImageURL:           s.notFoundImageURL(settings),
		Langs:                      langs,
		FederationEnabled:          settings.Federation != "none",
		Now:                        time.Now(),
		FrontendBootloaderJS:       template.JS(assets.Files.BootloaderJS),
		FrontendBootloaderCSS:      template.CSS(assets.Files.BootloaderCSS),
		FrontendEmbedBootloaderJS:  template.JS(embed.BootloaderJS),
		FrontendEmbedBootloaderCSS: template.CSS(embed.BootloaderCSS),
		MetaJSON:                   metaJSON,
	}

	if assets.Status.Manifest {
		data.FrontendViteFiles = &ViteFiles{
			EntryJS:        assets.Files.EntryJS,
			CSS:            assets.Files.CSS,
			ModulePreloads: assets.Files.ModulePreloads,
		}
		data.FrontendCSS = assets.Files.CSS
	}

	if assets.Status.EmbedManifest {
		data.FrontendEmbedViteFiles = &ViteFiles{
			EntryJS:        embed.EntryJS,
			CSS:            embed.CSS,
			ModulePreloads: embed.ModulePreloads,
		}
		data.FrontendEmbedCSS = embed.CSS
	}

	return data, nil
}
