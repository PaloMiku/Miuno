/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"bytes"
	"github.com/PaloMiku/miuno/internal/appinfo"
	"html/template"
	"strings"
)

// The comment that the upstream backend writes into every document of it.
//
// The rules are the ones of the upstream comment of the views of the web.
//
// Source: packages/backend/src/server/web/views/_.ts
const comment = `<!--
  _____ _         _
 |     |_|___ ___| |_ ___ _ _
 | | | | |_ -|_ -| '_| -_| | |
 |_|_|_|_|___|___|_,_|___|_  |
                         |___|
 Thank you for using Miuno!
 Miuno is a Go rewrite of the Misskey backend.
 https://github.com/PaloMiku/miuno

-->`

// The name of the software that the upstream backend writes into the
// document.
//
// The upstream backend writes "Misskey" into the document, and the frontend
// of the upstream backend reads the name of the instance out of the settings
// of it and not out of this field.
//
// Source: packages/backend/src/server/web/views/base.tsx
const applicationName = appinfo.Name

// The templates of the pages of the instance.
//
// The upstream backend writes them in JSX and lets the library of it render
// them. The port writes them as the templates of the library of Go, because
// the port has no build step for the templates and because the library of Go
// escapes the values that go into the document, which the JSX of the upstream
// backend does by hand.
//
// The blocks of the meta and of the open graph are not part of the templates,
// because the upstream backend writes them apart for every kind of page.
//
// The splash screen is the port's own reading mark, so its style and its
// progress footer travel with the template that renders them. The upstream
// loader CSS has no rule for them. The progress bar is driven by the stages
// of the boot of the client through window.__miunoSplashProgress.
var templates = template.Must(template.New("web").Parse(`
{{define "splash"}}<style>
#splashBar {
	position: absolute;
	top: 0;
	right: 0;
	bottom: 0;
	left: 0;
	margin: auto;
	width: 160px;
	height: 4px;
	transform: translateY(70px);
	overflow: hidden;
	border-radius: 999px;
	background-color: color-mix(in srgb, var(--MI_THEME-accent) 16%, transparent);
}
#splashBarInner {
	height: 100%;
	width: 0%;
	border-radius: inherit;
	background-color: var(--MI_THEME-accent);
	transition: width 0.35s ease;
}
#splash.captcha #splashIcon {
	transform: translateY(-110px);
}
#splash.captcha #splashBar {
	opacity: 0;
	visibility: hidden;
}
@media (prefers-reduced-motion: reduce) {
	#splashBarInner { transition: none; }
}
#splashFooter {
	position: absolute;
	left: max(20px, env(safe-area-inset-left));
	right: max(20px, env(safe-area-inset-right));
	bottom: max(16px, env(safe-area-inset-bottom));
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	color: var(--MI_THEME-fg);
	font-size: 12px;
	line-height: 1.4;
	opacity: 0.72;
	pointer-events: none;
	user-select: none;
}
#splashBrand {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	white-space: nowrap;
}
#splashBrand svg {
	width: 16px;
	height: 16px;
	flex-shrink: 0;
}
#splashBrand strong {
	font-weight: 700;
}
#splashStatus {
	min-width: 0;
	overflow: hidden;
	text-align: right;
	text-overflow: ellipsis;
	white-space: nowrap;
}
</style><div id="splash">
<img id="splashIcon" src="{{if .IconURL}}{{.IconURL}}{{else}}/static-assets/favicon.png{{end}}" />
<div id="splashBar" role="progressbar" aria-label="Loading" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0" aria-valuetext="Starting"><div id="splashBarInner"></div></div>
<div id="splashFooter">
<span id="splashBrand"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" aria-hidden="true"><defs><linearGradient id="splashViolet" x1="0" y1="0" x2="1" y2="1"><stop stop-color="#a78bfa"/><stop offset=".52" stop-color="#7b5cff"/><stop offset="1" stop-color="#5135b5"/></linearGradient><linearGradient id="splashPink" x1="0" y1="1" x2="1" y2="0"><stop stop-color="#a88cff"/><stop offset="1" stop-color="#ff8fcf"/></linearGradient><linearGradient id="splashSky" x1="0" y1="1" x2="1" y2="0"><stop stop-color="#7ed3ff"/><stop offset="1" stop-color="#a47bff"/></linearGradient></defs><path fill="url(#splashViolet)" d="M27 192 75 54Q82 39 94 50l39 37 47 38-42 33-43-49-31 71z"/><path fill="url(#splashPink)" d="m95 50 37 37 55-40q23-16 22 9l-4 53-25 16-47-38z"/><path fill="url(#splashSky)" d="m142 185 52-55q7-6 15-7l-17 58-51 24q-10 4 1-20z"/><path fill="#4a329e" d="M143 151q31-27 65-36l-14 57-23 13z"/><path fill="url(#splashViolet)" d="M82 137C39 151 10 175 12 190c3 20 52 16 97-2 38-15 73-39 93-54-31 27-62 46-94 59-56 23-102 21-105 0-3-19 33-45 79-56z"/><path fill="#fff" d="M125 127c3 24 9 30 29 33-20 3-26 9-29 30-3-21-9-27-29-30 20-3 26-9 29-33z"/><path fill="#6347cf" d="M125 140c2 14 5 17 17 20-12 2-15 5-17 18-2-13-5-16-17-18 12-3 15-6 17-20z"/><path fill="#9b78f5" d="m213 129 14-5-3 13-14 5zm15-17 12-4-3 12-12 4zm-5 31 12-4-3 12-12 4z"/></svg><span>Powered by <strong>Miuno</strong></span></span>
<div id="splashStatus" role="status" aria-live="polite">Starting</div>
</div>
</div>{{end}}

{{define "base"}}<!DOCTYPE html>{{.Comment}}
<html>
<head>
<meta charset="UTF-8" />
<meta name="application-name" content="{{.ApplicationName}}" />
<meta name="referer" content="origin" />
<meta name="theme-color" content="{{if .Data.ThemeColor}}{{.Data.ThemeColor}}{{else}}#7B5CFF{{end}}" />
<meta name="theme-color-orig" content="{{if .Data.ThemeColor}}{{.Data.ThemeColor}}{{else}}#7B5CFF{{end}}" />
<meta property="og:site_name" content="{{if .Data.InstanceName}}{{.Data.InstanceName}}{{else}}{{.ApplicationName}}{{end}}" />
<meta property="instance_url" content="{{.Data.InstanceURL}}" />
<meta name="viewport" content="width=device-width, initial-scale=1, minimum-scale=1, maximum-scale=1, user-scalable=no, viewport-fit=cover" />
<meta name="format-detection" content="telephone=no,date=no,address=no,email=no,url=no" />
<link rel="icon" href="{{if .Data.IconURL}}{{.Data.IconURL}}{{else}}/favicon.ico{{end}}" />
<link rel="apple-touch-icon" href="{{if .Data.AppleTouchIconURL}}{{.Data.AppleTouchIconURL}}{{else}}/apple-touch-icon.png{{end}}" />
<link rel="manifest" href="/manifest.json" />
<link rel="search" type="application/opensearchdescription+xml" title="{{if .Title}}{{.Title}}{{else}}{{.ApplicationName}}{{end}}" href="{{.Data.InstanceURL}}/opensearch.xml" />
{{if .Data.ServerErrorImageURL}}<link rel="prefetch" as="image" href="{{.Data.ServerErrorImageURL}}" />
{{end}}{{if .Data.InfoImageURL}}<link rel="prefetch" as="image" href="{{.Data.InfoImageURL}}" />
{{end}}{{if .Data.NotFoundImageURL}}<link rel="prefetch" as="image" href="{{.Data.NotFoundImageURL}}" />
{{end}}
{{if not .Data.FrontendViteFiles}}<script type="module" src="/vite/@vite/client"></script>
{{end}}
{{range .Data.FrontendCSS}}<link rel="stylesheet" href="/vite/{{.}}" />
{{end}}
<title>{{if .Title}}{{.Title}}{{else}}{{.ApplicationName}}{{end}}</title>
{{if .Noindex}}<meta name="robots" content="noindex" />
{{end}}
{{if .HasDesc}}<meta name="description" content="{{if .Desc}}{{.Desc}}{{else}}{{template "defaultDescription"}}{{end}}" />
{{end}}
{{.MetaBlock}}
{{.OGBlock}}
{{if .Data.FrontendBootloaderCSS}}<style>{{.Data.FrontendBootloaderCSS}}</style>
{{else}}<link rel="stylesheet" href="/vite/loader/style.css" />{{end}}
<script>
const VERSION = '{{.Data.Version}}';
const CLIENT_ENTRY = {{.ClientEntry}};
const CLIENT_MODULE_PRELOADS = {{.ClientModulePreloads}};
const LANGS = {{.Langs}};
</script>
{{if .Data.MetaJSON}}<script type="application/json" id="misskey_meta" data-generated-at="{{.GeneratedAt}}">{{.Data.MetaJSON}}</script>
{{end}}{{if .ClientCtxJSON}}<script type="application/json" id="misskey_clientCtx" data-generated-at="{{.GeneratedAt}}">{{.ClientCtxJSON}}</script>
{{end}}
{{if .Data.FrontendBootloaderJS}}<script>{{.Data.FrontendBootloaderJS}}</script>
{{else}}<script src="/vite/loader/boot.js"></script>{{end}}
</head>
<body>
<noscript>
<p>
JavaScriptを有効にしてください<br />
Please turn on your JavaScript
</p>
</noscript>
{{template "splash" .Data}}
</body>
</html>{{end}}

{{define "baseEmbed"}}<!DOCTYPE html>{{.Comment}}
<html>
<head>
<meta charset="UTF-8" />
<meta name="application-name" content="{{.ApplicationName}}" />
<meta name="referer" content="origin" />
<meta name="theme-color" content="{{if .Data.ThemeColor}}{{.Data.ThemeColor}}{{else}}#7B5CFF{{end}}" />
<meta name="theme-color-orig" content="{{if .Data.ThemeColor}}{{.Data.ThemeColor}}{{else}}#7B5CFF{{end}}" />
<meta property="og:site_name" content="{{if .Data.InstanceName}}{{.Data.InstanceName}}{{else}}{{.ApplicationName}}{{end}}" />
<meta property="instance_url" content="{{.Data.InstanceURL}}" />
<meta name="viewport" content="width=device-width, initial-scale=1, minimum-scale=1, maximum-scale=1, user-scalable=no, viewport-fit=cover" />
<meta name="format-detection" content="telephone=no,date=no,address=no,email=no,url=no" />
<link rel="icon" href="{{if .Data.IconURL}}{{.Data.IconURL}}{{else}}/favicon.ico{{end}}" />
<link rel="apple-touch-icon" href="{{if .Data.AppleTouchIconURL}}{{.Data.AppleTouchIconURL}}{{else}}/apple-touch-icon.png{{end}}" />
{{if not .Data.FrontendEmbedViteFiles}}<script type="module" src="/embed_vite/@vite/client"></script>
{{end}}
{{range .Data.FrontendEmbedCSS}}<link rel="stylesheet" href="/embed_vite/{{.}}" />
{{end}}
<title>{{if .Title}}{{.Title}}{{else}}{{.ApplicationName}}{{end}}</title>
{{.MetaBlock}}
<meta name="robots" content="noindex" />
{{if .Data.FrontendEmbedBootloaderCSS}}<style>{{.Data.FrontendEmbedBootloaderCSS}}</style>
{{else}}<link rel="stylesheet" href="/embed_vite/loader/style.css" />{{end}}
<script>
const VERSION = '{{.Data.Version}}';
const CLIENT_ENTRY = {{.EmbedEntry}};
const LANGS = {{.Langs}};
</script>
{{if .Data.MetaJSON}}<script type="application/json" id="misskey_meta" data-generated-at="{{.GeneratedAt}}">{{.Data.MetaJSON}}</script>
{{end}}{{if .EmbedCtxJSON}}<script type="application/json" id="misskey_embedCtx" data-generated-at="{{.GeneratedAt}}">{{.EmbedCtxJSON}}</script>
{{end}}
{{if .Data.FrontendEmbedBootloaderJS}}<script>{{.Data.FrontendEmbedBootloaderJS}}</script>
{{else}}<script src="/embed_vite/loader/boot.js"></script>{{end}}
</head>
<body>
<noscript>
<p>
JavaScriptを有効にしてください<br />
Please turn on your JavaScript
</p>
</noscript>
{{template "splash" .Data}}
</body>
</html>{{end}}

{{define "defaultDescription"}}✨🌎✨ A interplanetary communication platform ✨🚀✨{{end}}
`))

// Page is the data of a page of the instance.
//
// The rules are the ones of the upstream CommonProps of the views of the
// web.
//
// Source: packages/backend/src/server/web/views/_.ts
type Page struct {
	// ApplicationName is the name of the software of the instance.
	//
	// The upstream backend writes "Misskey" into the document, because the
	// document is the document of the upstream frontend.
	ApplicationName string
	// Comment is the comment that the upstream backend writes into every
	// document of it.
	Comment template.HTML
	// Data holds the values that every page of the instance carries.
	Data CommonData
	// Title is the title of the page.
	Title string
	// Desc describes the page.
	Desc string
	// HasDesc tells whether the page describes itself.
	//
	// The upstream backend writes the description of a page only when the
	// page names one, and the empty text is a description as well.
	HasDesc bool
	// Img is the picture of the page.
	Img string
	// Noindex tells the crawlers to leave the page alone.
	Noindex bool
	// MetaBlock holds the meta tags of the page.
	MetaBlock template.HTML
	// OGBlock holds the tags of the open graph of the page.
	OGBlock template.HTML
	// ClientCtxJSON holds the object of the page.
	ClientCtxJSON template.JS
	// EmbedCtxJSON holds the object of the embedded page.
	EmbedCtxJSON template.JS
	// ClientEntry names the entry point of the build of the frontend.
	ClientEntry template.JS
	// ClientModulePreloads names the files that the build of the frontend
	// preloads before the entry point.
	ClientModulePreloads template.JS
	// EmbedEntry names the entry point of the build of the embedded
	// frontend.
	EmbedEntry template.JS
	// Langs lists the languages of the interface.
	Langs template.JS
	// GeneratedAt is the moment the document was written at, in
	// milliseconds.
	GeneratedAt int64
}

// render renders the given page with the given template.
//
// The upstream backend renders the page with the library of it and answers
// with the result of it.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func render(name string, page Page) (string, error) {
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, name, page); err != nil {
		return "", err
	}
	return out.String(), nil
}

// scriptValue renders a value of the document as the JavaScript of it.
//
// The upstream backend puts the result of JSON.stringify into a script of the
// document, and the result of JSON.stringify of a string is quoted. The port
// writes the same, so that the browser reads the same script.
//
// Source: packages/backend/src/server/web/views/base.tsx
func scriptValue(value any) (template.JS, error) {
	raw, err := jsonString(value)
	if err != nil {
		return "", err
	}
	return template.JS(raw), nil
}

// scriptValueOrNull renders a value of the document as the JavaScript of it,
// and it writes null when the value is missing.
//
// The upstream backend writes the entry point of the build of the frontend as
// the result of JSON.stringify of the entry point or of null.
//
// Source: packages/backend/src/server/web/views/base.tsx
func scriptValueOrNull(value any) (template.JS, error) {
	if value == nil {
		return scriptValue(nil)
	}
	if text, ok := value.(string); ok && text == "" {
		return scriptValue(nil)
	}
	return scriptValue(value)
}

// titleOfUser returns the title of the page of an account.
//
// The rules are the ones of the upstream UserPage, which names the account
// with its name and with its address.
//
// Source: packages/backend/src/server/web/views/user.tsx
func titleOfUser(name, username, host string) string {
	address := "@" + username
	if host != "" {
		address += "@" + host
	}
	if name != "" {
		return name + " (" + address + ")"
	}
	return address
}

// trimSuffixSlash takes the slash at the end of an address away.
//
// The upstream backend writes the address of the instance into the document
// without the slash at the end of it, because it builds the addresses of the
// documents out of it.
func trimSuffixSlash(value string) string {
	return strings.TrimSuffix(value, "/")
}
