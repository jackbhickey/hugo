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

package djot

import (
	"github.com/gohugoio/hugo/markup/internal/tocsanitize"
	"github.com/gohugoio/hugo/markup/tableofcontents"

	djotgo "github.com/danielledeleo/djot-go"
)

// buildTOC walks the parsed document and builds the table of contents.
//
// djot wraps top-level headings in <section> elements and puts the auto/explicit
// id on the section, not the heading. Headings inside block containers (divs,
// blockquotes, list items) keep their own id. We track the enclosing section id
// so both cases resolve to the correct anchor.
func buildTOC(doc *djotgo.Doc) *tableofcontents.Fragments {
	var (
		b             tableofcontents.Builder
		row           = -1
		lastSectionID string
		ids           []string
	)

	djotgo.Walk(doc.Root, func(n *djotgo.Node) any {
		if id := n.Attr("id"); id != "" {
			ids = append(ids, id)
		}
		switch n.Kind {
		case djotgo.Section:
			lastSectionID = n.Attr("id")
		case djotgo.Heading:
			id := n.Attr("id")
			if id == "" {
				id = lastSectionID
			}
			level := n.Level
			if level == 1 || row == -1 {
				row++
			}
			b.AddAt(&tableofcontents.Heading{
				ID:    id,
				Level: level,
				Title: tocsanitize.Title(djotgo.RenderHTML(&djotgo.Doc{Root: stripFootnoteRefs(n)})),
			}, row, level-1)
		}
		return djotgo.Continue
	})

	if len(ids) > 0 {
		b.SetIdentifiers(ids)
	}

	return b.Build()
}

// stripFootnoteRefs returns n with any footnote references removed, copying
// only when needed. Rendering a synthetic doc appends an endnotes section for
// any reference in it, which would leak into the ToC title.
func stripFootnoteRefs(n *djotgo.Node) *djotgo.Node {
	if !hasFootnoteRef(n) {
		return n
	}
	nn := *n
	nn.Children = make([]*djotgo.Node, 0, len(n.Children))
	for _, c := range n.Children {
		if c.Kind == djotgo.FootnoteReference {
			continue
		}
		nn.Children = append(nn.Children, stripFootnoteRefs(c))
	}
	return &nn
}

func hasFootnoteRef(n *djotgo.Node) bool {
	if n.Kind == djotgo.FootnoteReference {
		return true
	}
	for _, c := range n.Children {
		if hasFootnoteRef(c) {
			return true
		}
	}
	return false
}
