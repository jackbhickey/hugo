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
	"bytes"
	"sort"
	"strings"
	"sync"

	"github.com/gohugoio/hugo/common/herrors"
	"github.com/gohugoio/hugo/common/text"
	"github.com/gohugoio/hugo/common/types/hstring"
	"github.com/gohugoio/hugo/markup/converter"
	"github.com/gohugoio/hugo/markup/converter/hooks"
	"github.com/gohugoio/hugo/markup/internal/attributes"

	djotgo "github.com/danielledeleo/djot-go"
	"github.com/yuin/goldmark/ast"
)

// renderState holds the mutable state for a single Render call. A fresh one is
// created per call so parse-once/render-many is safe: the shared *Doc is only
// read, and ordinals/first-error live here.
type renderState struct {
	c    *djotConverter
	rctx converter.RenderContext
	buf  *bytes.Buffer

	codeFences bool
	unsafe     bool

	ordinals map[djotgo.NodeKind]int
	firstErr error
}

func (rs *renderState) options() []djotgo.RenderOption {
	opts := []djotgo.RenderOption{
		djotgo.WithNodeRenderer(djotgo.CodeBlock, rs.renderCodeBlock),
		djotgo.WithNodeRenderer(djotgo.Div, func(n *djotgo.Node, r djotgo.NodeRenderer) {
			rs.renderContainer(n, r, djotgo.Div, hooks.DivRendererType)
		}),
		djotgo.WithNodeRenderer(djotgo.Span, func(n *djotgo.Node, r djotgo.NodeRenderer) {
			rs.renderContainer(n, r, djotgo.Span, hooks.SpanRendererType)
		}),
		djotgo.WithNodeRenderer(djotgo.Symbol, rs.renderSymbol),
	}

	if !rs.unsafe {
		omit := func(n *djotgo.Node, r djotgo.NodeRenderer) {
			if n.Format == "html" {
				r.Write("<!-- raw HTML omitted -->")
				return
			}
			r.Default()
		}
		opts = append(opts,
			djotgo.WithNodeRenderer(djotgo.RawBlock, omit),
			djotgo.WithNodeRenderer(djotgo.RawInline, omit),
		)
	}

	return opts
}

func (rs *renderState) renderContainer(n *djotgo.Node, r djotgo.NodeRenderer, kind djotgo.NodeKind, tp hooks.RendererType) {
	ordinal := rs.ordinal(kind)
	class := firstClass(n)

	renderer := rs.getRenderer(tp, class)
	cr, ok := renderer.(hooks.ContainerRenderer)
	if !ok {
		r.Default()
		return
	}

	cctx := containerContext{
		BaseContext:      rs.baseContext(renderer, n, ordinal),
		typ:              class,
		text:             hstring.HTML(rs.captureInner(r)),
		plain:            plainText(n),
		AttributesHolder: attributes.New(astAttrs(n), attributes.AttributesOwnerGeneral),
	}

	if err := cr.RenderContainer(rs.rctx.Ctx, rs.buf, cctx); err != nil {
		rs.setErr(herrors.NewFileErrorFromPos(err, cctx.Position()))
	}
}

func (rs *renderState) renderSymbol(n *djotgo.Node, r djotgo.NodeRenderer) {
	ordinal := rs.ordinal(djotgo.Symbol)

	renderer := rs.getRenderer(hooks.SymbolRendererType, n.Name)
	sr, ok := renderer.(hooks.SymbolRenderer)
	if !ok {
		r.Default()
		return
	}

	sctx := symbolContext{
		BaseContext:      rs.baseContext(renderer, n, ordinal),
		name:             n.Name,
		AttributesHolder: attributes.New(astAttrs(n), attributes.AttributesOwnerGeneral),
	}

	if err := sr.RenderSymbol(rs.rctx.Ctx, rs.buf, sctx); err != nil {
		rs.setErr(herrors.NewFileErrorFromPos(err, sctx.Position()))
	}
}

func (rs *renderState) renderCodeBlock(n *djotgo.Node, r djotgo.NodeRenderer) {
	if !rs.codeFences {
		r.Default()
		return
	}

	ordinal := rs.ordinal(djotgo.CodeBlock)
	lang := n.Lang

	renderer := rs.getRenderer(hooks.CodeBlockRendererType, lang)
	cr, ok := renderer.(hooks.CodeBlockRenderer)
	if !ok {
		// No hook renderer (e.g. GetRenderer is nil outside hugolib):
		// highlight directly, falling back to the default rendering.
		rs.highlightFallback(n, r, lang)
		return
	}

	cbctx := codeBlockContext{
		BaseContext:      rs.baseContext(renderer, n, ordinal),
		lang:             lang,
		code:             n.Text,
		AttributesHolder: attributes.New(astAttrs(n), attributes.AttributesOwnerCodeBlockChroma),
	}

	if err := cr.RenderCodeblock(rs.rctx.Ctx, rs.buf, cbctx); err != nil {
		rs.setErr(herrors.NewFileErrorFromPos(err, cbctx.Position()))
	}
}

func (rs *renderState) highlightFallback(n *djotgo.Node, r djotgo.NodeRenderer, lang string) {
	if lang == "" {
		r.Default()
		return
	}
	highlighted, err := rs.c.cfg.Highlight(n.Text, lang, "")
	if err != nil {
		rs.c.cfg.Logger.Errorf("Could not highlight source as lang %s. Falling back to unhighlighted rendering.", lang)
		r.Default()
		return
	}
	r.Write(highlighted)
}

func (rs *renderState) getRenderer(tp hooks.RendererType, id any) any {
	if rs.rctx.GetRenderer == nil {
		return nil
	}
	return rs.rctx.GetRenderer(tp, id)
}

// captureInner renders the node's children into the buffer, then slices and
// truncates them back off so the caller can hand the rendered HTML to a hook
// template. Mirrors the goldmark capture idiom.
func (rs *renderState) captureInner(r djotgo.NodeRenderer) string {
	start := rs.buf.Len()
	r.Children()
	inner := string(rs.buf.Bytes()[start:])
	rs.buf.Truncate(start)
	return inner
}

func (rs *renderState) ordinal(kind djotgo.NodeKind) int {
	if rs.ordinals == nil {
		rs.ordinals = make(map[djotgo.NodeKind]int)
	}
	i := rs.ordinals[kind]
	rs.ordinals[kind]++
	return i
}

func (rs *renderState) setErr(err error) {
	if rs.firstErr == nil {
		rs.firstErr = err
	}
}

func (rs *renderState) baseContext(renderer any, n *djotgo.Node, ordinal int) hooks.BaseContext {
	page := rs.c.ctx.Document
	b := &hookBase{page: page, pageInner: page, ordinal: ordinal}
	b.createPos = func() text.Position {
		if resolver, ok := renderer.(hooks.ElementPositionResolver); ok {
			return resolver.ResolvePosition(rs.rctx, n.Start.Offset)
		}
		return text.Position{Filename: rs.c.ctx.Filename, LineNumber: 1, ColumnNumber: 1}
	}
	return b
}

type hookBase struct {
	page      any
	pageInner any
	ordinal   int

	pos       text.Position
	posInit   sync.Once
	createPos func() text.Position
}

func (c *hookBase) Page() any      { return c.page }
func (c *hookBase) PageInner() any { return c.pageInner }
func (c *hookBase) Ordinal() int   { return c.ordinal }

func (c *hookBase) Position() text.Position {
	c.posInit.Do(func() {
		c.pos = c.createPos()
	})
	return c.pos
}

type containerContext struct {
	hooks.BaseContext
	typ   string
	text  hstring.HTML
	plain string
	*attributes.AttributesHolder
}

func (c containerContext) Type() string       { return c.typ }
func (c containerContext) Text() hstring.HTML { return c.text }
func (c containerContext) PlainText() string  { return c.plain }

type symbolContext struct {
	hooks.BaseContext
	name string
	*attributes.AttributesHolder
}

func (c symbolContext) Name() string { return c.name }

type codeBlockContext struct {
	hooks.BaseContext
	lang string
	code string
	*attributes.AttributesHolder
}

func (c codeBlockContext) Type() string  { return c.lang }
func (c codeBlockContext) Inner() string { return c.code }

// firstClass returns the first class of the node, which djot uses as the fenced
// div name (e.g. "note" for ::: note). It's the dispatch key for the hook.
func firstClass(n *djotgo.Node) string {
	class := n.Attr("class")
	if i := strings.IndexByte(class, ' '); i >= 0 {
		return class[:i]
	}
	return class
}

// astAttrs converts a djot node's attributes to goldmark ast.Attributes for the
// shared attributes package. Keys are sorted for deterministic output since
// djot's insertion order is unexported.
func astAttrs(n *djotgo.Node) []ast.Attribute {
	if len(n.Attrs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(n.Attrs))
	for k := range n.Attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	attrs := make([]ast.Attribute, 0, len(keys))
	for _, k := range keys {
		attrs = append(attrs, ast.Attribute{Name: []byte(k), Value: []byte(n.Attrs[k])})
	}
	return attrs
}

func plainText(n *djotgo.Node) string {
	var b strings.Builder
	var walk func(*djotgo.Node)
	walk = func(n *djotgo.Node) {
		switch n.Kind {
		case djotgo.Text, djotgo.Verbatim:
			b.WriteString(n.Text)
			return
		case djotgo.SoftBreak, djotgo.HardBreak, djotgo.NonBreakingSpace:
			b.WriteByte(' ')
			return
		}
		for i, c := range n.Children {
			if i > 0 && isBlockKind(c.Kind) {
				b.WriteByte(' ')
			}
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func isBlockKind(k djotgo.NodeKind) bool {
	switch k {
	case djotgo.Section, djotgo.Paragraph, djotgo.Heading, djotgo.ThematicBreak,
		djotgo.CodeBlock, djotgo.RawBlock, djotgo.BlockQuote, djotgo.Div,
		djotgo.BulletList, djotgo.OrderedList, djotgo.TaskList, djotgo.ListItem,
		djotgo.TaskListItem, djotgo.DefinitionList, djotgo.Term, djotgo.Definition,
		djotgo.Table, djotgo.TableRow, djotgo.TableCell, djotgo.Caption:
		return true
	}
	return false
}
