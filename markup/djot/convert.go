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

// Package djot converts djot markup to HTML.
package djot

import (
	"bytes"
	"fmt"

	"github.com/gohugoio/hugo/markup/converter"
	"github.com/gohugoio/hugo/markup/tableofcontents"

	djotgo "github.com/danielledeleo/djot-go"
)

// Provider is the package entry point.
var Provider converter.ProviderProvider = provide{}

type provide struct{}

func (p provide) New(cfg converter.ProviderConfig) (converter.Provider, error) {
	return converter.NewProvider("djot", func(ctx converter.DocumentContext) (converter.Converter, error) {
		return &djotConverter{
			ctx: ctx,
			cfg: cfg,
		}, nil
	}), nil
}

var _ converter.ParseRenderer = (*djotConverter)(nil)

type djotConverter struct {
	ctx converter.DocumentContext
	cfg converter.ProviderConfig
}

func (c *djotConverter) Parse(ctx converter.RenderContext) (result converter.ResultParse, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("djot: failed to parse %q: %v", c.ctx.DocumentName, r)
		}
	}()

	doc := djotgo.Parse(string(ctx.Src))
	toc := tableofcontents.Empty
	if ctx.RenderTOC {
		toc = buildTOC(doc)
	}
	return parserResult{doc: doc, toc: toc}, nil
}

func (c *djotConverter) Render(ctx converter.RenderContext, doc any) (result converter.ResultRender, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("djot: failed to render %q: %v", c.ctx.DocumentName, r)
		}
	}()

	d, ok := doc.(*djotgo.Doc)
	if !ok {
		return nil, fmt.Errorf("djot: unexpected doc type %T", doc)
	}

	rs := &renderState{
		c:          c,
		rctx:       ctx,
		buf:        &bytes.Buffer{},
		codeFences: c.cfg.MarkupConfig().Highlight.CodeFences,
		unsafe:     c.cfg.MarkupConfig().Djot.Unsafe,
	}

	if err := djotgo.RenderHTMLTo(rs.buf, d, rs.options()...); err != nil {
		return nil, err
	}
	if rs.firstErr != nil {
		return nil, rs.firstErr
	}

	return converter.Bytes(rs.buf.Bytes()), nil
}

func (c *djotConverter) Convert(ctx converter.RenderContext) (converter.ResultRender, error) {
	pr, err := c.Parse(ctx)
	if err != nil {
		return nil, err
	}
	rr, err := c.Render(ctx, pr.Doc())
	if err != nil {
		return nil, err
	}
	return converterResult{ResultRender: rr, toc: pr.TableOfContents()}, nil
}

type parserResult struct {
	doc *djotgo.Doc
	toc *tableofcontents.Fragments
}

func (r parserResult) Doc() any                                    { return r.doc }
func (r parserResult) TableOfContents() *tableofcontents.Fragments { return r.toc }

type converterResult struct {
	converter.ResultRender
	toc *tableofcontents.Fragments
}

func (r converterResult) TableOfContents() *tableofcontents.Fragments { return r.toc }
