// Copyright 2026 The Hugo Authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package djot_test

import (
	"testing"

	qt "github.com/frankban/quicktest"
	"github.com/gohugoio/hugo/hugolib"
)

func TestDjotTableOfContents(t *testing.T) {
	t.Parallel()

	files := `
-- hugo.toml --
baseURL = "https://example.com/"
disableKinds = ['taxonomy','term','rss','sitemap']
[markup.tableOfContents]
startLevel = 1
endLevel = 4
-- layouts/page.html --
{{ .TableOfContents }}
IDS:{{ range .Fragments.Identifiers }}[{{ . }}]{{ end }}
-- content/p1.dj --
---
title: "P1"
---
# Top

## Alpha

### Beta

## Gamma

## Gamma

{#custom-id}
## Explicit

## With _em_

::: aside
### In Div
:::

## MixedCase Heading

## Notes[^fn]

[^fn]: Footnote body that must not leak into the ToC.
`
	b := hugolib.Test(t, files)

	b.AssertFileContentExact("public/p1/index.html",
		`<a href="#Top">Top</a>`,
		`<a href="#Alpha">Alpha</a>`,
		`<a href="#Beta">Beta</a>`,
		`<a href="#Gamma">Gamma</a>`,
		`<a href="#Gamma-1">Gamma</a>`,
		`<a href="#custom-id">Explicit</a>`,
		`<a href="#With-em">With <em>em</em></a>`,
		`<a href="#In-Div">In Div</a>`,
		`<a href="#MixedCase-Heading">MixedCase Heading</a>`,
		// A footnote reference in a heading is dropped from the title.
		`<a href="#Notes">Notes</a>`,
		// Fragments.Identifiers, sorted, including duplicates, explicit, in-div.
		"IDS:[Alpha][Beta][Gamma][Gamma-1][In-Div][MixedCase-Heading][Notes][Top][With-em][custom-id]",
	)

	b.AssertFileContent("public/p1/index.html",
		"! ↩",
		"! doc-backlink",
	)
}

func TestDjotDivRenderHook(t *testing.T) {
	t.Parallel()

	files := `
-- hugo.toml --
baseURL = "https://example.com/"
disableKinds = ['taxonomy','term','rss','sitemap']
-- layouts/_markup/render-div-note.html --
[note type={{ .Type }} ordinal={{ .Ordinal }} page={{ .Page.Title }} pageinner={{ .PageInner.Title }} plain={{ .PlainText }} attrs={{ .Attributes }} pos={{ .Position | safeHTML }}]{{ .Text }}[/note]
-- layouts/_markup/render-div.html --
[div type={{ .Type }}]{{ .Text }}[/div]
-- layouts/page.html --
{{ .Content }}
-- content/p1.dj --
---
title: "P1"
---
::: note
Body with _emphasis_.
:::

::: warning
A warning.
:::

:::
Classless.
:::

:::: note
Outer.

::: note
Inner.
:::
::::
`
	b := hugolib.Test(t, files)

	b.AssertFileContentExact("public/p1/index.html",
		// Specific template, all context fields.
		"[note type=note ordinal=0 page=P1 pageinner=P1 plain=Body with emphasis. attrs=map[class:note]",
		"<p>Body with <em>emphasis</em>.</p>",
		"[/note]",
		// Generic fallback for an un-templated class.
		"[div type=warning]",
		"<p>A warning.</p>",
		// Classless div uses the generic template with empty type.
		"[div type=]",
		"<p>Classless.</p>",
		// Nested: outer note (ordinal 3) whose Text contains the inner note (ordinal 4).
		// PlainText separates block boundaries with a space.
		"[note type=note ordinal=3 page=P1 pageinner=P1 plain=Outer. Inner. attrs=",
		"[note type=note ordinal=4",
		// Position resolves to the source file.
		`pos="/content/p1.dj:`,
	)
}

func TestDjotSpanRenderHook(t *testing.T) {
	t.Parallel()

	files := `
-- hugo.toml --
baseURL = "https://example.com/"
disableKinds = ['taxonomy','term','rss','sitemap']
-- layouts/_markup/render-span-hl.html --
[hl type={{ .Type }} text={{ .Text }} plain={{ .PlainText }} ord={{ .Ordinal }}]
-- layouts/_markup/render-span.html --
[span type={{ .Type }} text={{ .Text }}]
-- layouts/page.html --
{{ .Content }}
-- content/p1.dj --
---
title: "P1"
---
A [important]{.hl} and a [plain]{.other} word.
`
	b := hugolib.Test(t, files)

	b.AssertFileContentExact("public/p1/index.html",
		"[hl type=hl text=important plain=important ord=0]",
		"[span type=other text=plain]",
	)
}

func TestDjotSymbolRenderHook(t *testing.T) {
	t.Parallel()

	files := `
-- hugo.toml --
baseURL = "https://example.com/"
disableKinds = ['taxonomy','term','rss','sitemap']
-- layouts/_markup/render-symbol-star.html --
[star name={{ .Name }} ord={{ .Ordinal }}]
-- layouts/page.html --
{{ .Content }}
-- content/p1.dj --
---
title: "P1"
---
A :star: and a :heart: symbol.
`
	b := hugolib.Test(t, files)

	b.AssertFileContentExact("public/p1/index.html",
		"[star name=star ord=0]",
		// No template for :heart:, so it falls back to djot's literal default.
		":heart:",
	)
}

func TestDjotCodeBlockRenderHook(t *testing.T) {
	t.Parallel()

	files := `
-- hugo.toml --
baseURL = "https://example.com/"
disableKinds = ['taxonomy','term','rss','sitemap']
[markup.highlight]
noClasses = false
-- layouts/_markup/render-codeblock-python.html --
[py|{{ .Inner }}|]
-- layouts/page.html --
{{ .Content }}
-- content/p1.dj --
---
title: "P1"
---
` + "```" + ` python
print(1)
` + "```" + `

{linenos=true}
` + "```" + ` go
fmt.Println("hi")
` + "```" + `

` + "```" + ` goat
.-.
'-'
` + "```" + `
`
	b := hugolib.Test(t, files)

	b.AssertFileContentExact("public/p1/index.html",
		// By-lang user template.
		"[py|print(1)",
		// No user template for go: native chroma highlighter, with line numbers.
		`class="lntable"`,
		`class="language-go"`,
		// Embedded goat template.
		`class="goat svg-container`,
		"<svg",
	)
}

func TestDjotRenderHooksMultipleOutputFormats(t *testing.T) {
	t.Parallel()

	files := `
-- hugo.toml --
baseURL = "https://example.com/"
disableKinds = ['taxonomy','term','rss','sitemap']
[outputs]
page = ['html','json']
-- layouts/_markup/render-div-note.html --
[note ord={{ .Ordinal }}]{{ .Text }}[/note]
-- layouts/page.html --
{{ .Content }}
-- layouts/page.json --
{{ .Content }}
-- content/p1.dj --
---
title: "P1"
outputs: ['html','json']
---
::: note
one
:::

::: note
two
:::

A ref.[^a]

[^a]: The note body.
`
	b := hugolib.Test(t, files)

	// Parse-once/render-twice: ordinals reset per output format, footnotes intact.
	for _, f := range []string{"public/p1/index.html", "public/p1/index.json"} {
		b.AssertFileContentExact(f,
			"[note ord=0]",
			"[note ord=1]",
			`role="doc-noteref"`,
			`<li id="fn1">`,
			"The note body.",
		)
	}
}

func TestDjotHookTemplateErrorSurfacesPosition(t *testing.T) {
	t.Parallel()

	files := `
-- hugo.toml --
baseURL = "https://example.com/"
disableKinds = ['taxonomy','term','rss','sitemap']
-- layouts/_markup/render-div-note.html --
{{ .DoesNotExist.Nope }}
-- layouts/page.html --
{{ .Content }}
-- content/p1.dj --
---
title: "P1"
---
Intro.

::: note
Boom.
:::
`
	_, err := hugolib.TestE(t, files)
	c := qt.New(t)
	c.Assert(err, qt.IsNotNil)
	c.Assert(err.Error(), qt.Contains, "render-div-note.html")
	c.Assert(err.Error(), qt.Contains, "/content/p1.dj:6:1")
}
