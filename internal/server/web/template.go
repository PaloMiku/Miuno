/*
 * SPDX-FileCopyrightText: misskey-go contributors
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
// The splash bar is the port's own reading mark, so its style travels with the
// template that renders it. The upstream loader CSS has no rule for it.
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
	position: absolute;
	top: 0;
	left: 0;
	height: 100%;
	width: 40%;
	border-radius: inherit;
	background-color: var(--MI_THEME-accent);
	animation: splashBar 1.4s cubic-bezier(0.4, 0, 0.2, 1) infinite;
}
@keyframes splashBar {
	0% { left: -40%; width: 40%; }
	50% { left: 30%; width: 55%; }
	100% { left: 100%; width: 30%; }
}
@media (prefers-reduced-motion: reduce) {
	#splashBarInner { animation-duration: 3s; }
}
</style><div id="splash">
<img id="splashIcon" src="{{if .IconURL}}{{.IconURL}}{{else}}/static-assets/favicon.png{{end}}" />
<div id="splashBar" role="progressbar" aria-valuetext="Loading"><div id="splashBarInner"></div></div>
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
{{if .StructuredData}}<script type="application/ld+json">{{.StructuredData}}</script>
{{end}}
{{if .Data.FrontendBootloaderCSS}}<style>{{.Data.FrontendBootloaderCSS}}</style>
{{else}}<link rel="stylesheet" href="/vite/loader/style.css" />{{end}}
<script>
const VERSION = '{{.Data.Version}}';
const CLIENT_ENTRY = {{.ClientEntry}};
const LANGS = {{.Langs}};
</script>
{{if .Data.MetaJSON}}<script type="application/json" id="misskey_meta" data-generated-at="{{.GeneratedAt}}">{{.Data.MetaJSON}}</script>
{{end}}{{if .ClientCtxJSON}}<script type="application/json" id="misskey_clientCtx" data-generated-at="{{.GeneratedAt}}">{{.ClientCtxJSON}}</script>
{{end}}
{{if .Data.FrontendBootloaderJS}}<script>{{.Data.FrontendBootloaderJS}}</script>
{{else}}<script src="/vite/loader/boot.js"></script>{{end}}
</head>
<body>
{{if .NoScriptSummary}}<noscript><p>{{.NoScriptSummary}}</p></noscript>
{{end}}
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
	// StructuredData describes the page for consumers of JSON-LD.
	StructuredData template.JS
	// NoScriptSummary describes the content when JavaScript is disabled.
	NoScriptSummary string
	// ClientCtxJSON holds the object of the page.
	ClientCtxJSON template.JS
	// EmbedCtxJSON holds the object of the embedded page.
	EmbedCtxJSON template.JS
	// ClientEntry names the entry point of the build of the frontend.
	ClientEntry template.JS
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
