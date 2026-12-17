/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import Prism from 'prismjs';
import 'prismjs/components/prism-bash.min.js';
import 'prismjs/components/prism-c.min.js';
import 'prismjs/components/prism-cpp.min.js';
import 'prismjs/components/prism-csharp.min.js';
import 'prismjs/components/prism-dart.min.js';
import 'prismjs/components/prism-diff.min.js';
import 'prismjs/components/prism-docker.min.js';
import 'prismjs/components/prism-go.min.js';
import 'prismjs/components/prism-graphql.min.js';
import 'prismjs/components/prism-haskell.min.js';
import 'prismjs/components/prism-ini.min.js';
import 'prismjs/components/prism-java.min.js';
import 'prismjs/components/prism-json.min.js';
import 'prismjs/components/prism-jsx.min.js';
import 'prismjs/components/prism-kotlin.min.js';
import 'prismjs/components/prism-latex.min.js';
import 'prismjs/components/prism-lua.min.js';
import 'prismjs/components/prism-makefile.min.js';
import 'prismjs/components/prism-markdown.min.js';
import 'prismjs/components/prism-markup-templating.min.js';
import 'prismjs/components/prism-matlab.min.js';
import 'prismjs/components/prism-mermaid.min.js';
import 'prismjs/components/prism-nginx.min.js';
import 'prismjs/components/prism-objectivec.min.js';
import 'prismjs/components/prism-perl.min.js';
import 'prismjs/components/prism-php.min.js';
import 'prismjs/components/prism-powershell.min.js';
import 'prismjs/components/prism-protobuf.min.js';
import 'prismjs/components/prism-python.min.js';
import 'prismjs/components/prism-r.min.js';
import 'prismjs/components/prism-ruby.min.js';
import 'prismjs/components/prism-rust.min.js';
import 'prismjs/components/prism-scala.min.js';
import 'prismjs/components/prism-scss.min.js';
import 'prismjs/components/prism-sql.min.js';
import 'prismjs/components/prism-swift.min.js';
import 'prismjs/components/prism-toml.min.js';
import 'prismjs/components/prism-tsx.min.js';
import 'prismjs/components/prism-typescript.min.js';
import 'prismjs/components/prism-yaml.min.js';

type Loader = () => Promise<unknown>;

/** 语言包随模块一并注册到全局 Prism，保持按需加载的调用接口。 */
const loaded: Loader = () => Promise.resolve();

const loaders: Record<string, Loader> = {
	markup: loaded,
	css: loaded,
	clike: loaded,
	javascript: loaded,
	bash: loaded,
	c: loaded,
	cpp: loaded,
	csharp: loaded,
	dart: loaded,
	diff: loaded,
	docker: loaded,
	go: loaded,
	graphql: loaded,
	haskell: loaded,
	ini: loaded,
	java: loaded,
	json: loaded,
	jsx: loaded,
	kotlin: loaded,
	latex: loaded,
	lua: loaded,
	makefile: loaded,
	markdown: loaded,
	matlab: loaded,
	mermaid: loaded,
	nginx: loaded,
	objectivec: loaded,
	perl: loaded,
	php: loaded,
	powershell: loaded,
	protobuf: loaded,
	python: loaded,
	r: loaded,
	ruby: loaded,
	rust: loaded,
	scala: loaded,
	scss: loaded,
	sql: loaded,
	swift: loaded,
	toml: loaded,
	tsx: loaded,
	typescript: loaded,
	yaml: loaded,
};

/** 代码块语言名 → Prism 语言名 */
const aliases: Record<string, string> = {
	html: 'markup',
	xml: 'markup',
	vue: 'markup',
	js: 'javascript',
	ts: 'typescript',
	shell: 'bash',
	sh: 'bash',
	zsh: 'bash',
	'c++': 'cpp',
	cc: 'cpp',
	cplusplus: 'cpp',
	cs: 'csharp',
	'c#': 'csharp',
	dockerfile: 'docker',
	golang: 'go',
	hs: 'haskell',
	kt: 'kotlin',
	tex: 'latex',
	mk: 'makefile',
	md: 'markdown',
	objc: 'objectivec',
	py: 'python',
	rb: 'ruby',
	rs: 'rust',
	yml: 'yaml',
};

/** 支持高亮时返回 Prism 语言名，否则返回 null */
export function getHighlightLang(infostring: string): string | null {
	const lang = Object.hasOwn(aliases, infostring) ? aliases[infostring] : infostring;
	return Object.hasOwn(loaders, lang) ? lang : null;
}

export function isHighlightLoaded(lang: string): boolean {
	return Object.hasOwn(Prism.languages, lang);
}

export function loadHighlight(lang: string): Promise<unknown> {
	return loaders[lang]();
}
