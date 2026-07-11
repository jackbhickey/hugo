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
	"fmt"

	"github.com/gohugoio/hugo/identity"
	"github.com/gohugoio/hugo/markup/converter"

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

type djotConverter struct {
	ctx converter.DocumentContext
	cfg converter.ProviderConfig
}

func (c *djotConverter) Convert(ctx converter.RenderContext) (result converter.ResultRender, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("djot: failed to convert %q: %v", c.ctx.DocumentName, r)
		}
	}()

	opts := []djotgo.RenderOption{
		djotgo.WithRenderFunc(djotgo.CodeBlock, func(n *djotgo.Node) string {
			if n.Lang == "" {
				return ""
			}
			highlighted, err := c.cfg.Highlight(n.Text, n.Lang, "")
			if err != nil {
				c.cfg.Logger.Errorf("Could not highlight source as lang %s. Falling back to unhighlighted rendering.", n.Lang)
				return ""
			}
			return highlighted
		}),
	}

	if !c.cfg.MarkupConfig().Djot.Unsafe {
		omitRawHTML := func(n *djotgo.Node) string {
			if n.Format == "html" {
				return "<!-- raw HTML omitted -->"
			}
			return ""
		}
		opts = append(opts,
			djotgo.WithRenderFunc(djotgo.RawBlock, omitRawHTML),
			djotgo.WithRenderFunc(djotgo.RawInline, omitRawHTML),
		)
	}

	doc := djotgo.Parse(string(ctx.Src))
	return converter.Bytes([]byte(djotgo.RenderHTML(doc, opts...))), nil
}

func (c *djotConverter) Supports(feature identity.Identity) bool {
	return false
}
