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

	"github.com/gohugoio/hugo/common/loggers"
	"github.com/gohugoio/hugo/config"
	"github.com/gohugoio/hugo/config/testconfig"

	"github.com/gohugoio/hugo/markup/converter"
	"github.com/gohugoio/hugo/markup/djot"

	qt "github.com/frankban/quicktest"
)

func convert(c *qt.C, conf config.AllProvider, content string) string {
	p, err := djot.Provider.New(converter.ProviderConfig{
		Logger: loggers.NewDefault(),
		Conf:   conf,
	})
	c.Assert(err, qt.IsNil)
	conv, err := p.New(converter.DocumentContext{})
	c.Assert(err, qt.IsNil)
	b, err := conv.Convert(converter.RenderContext{Src: []byte(content)})
	c.Assert(err, qt.IsNil)
	return string(b.Bytes())
}

func TestConvert(t *testing.T) {
	c := qt.New(t)
	got := convert(c, testconfig.GetTestConfig(nil, nil), "Hello _world_.")
	c.Assert(got, qt.Equals, "<p>Hello <em>world</em>.</p>\n")
}

const rawHTMLContent = "inline `<b>bold</b>`{=html} end\n\n``` =html\n<div>block</div>\n```\n"

func TestConvertRawHTMLOmittedByDefault(t *testing.T) {
	c := qt.New(t)
	got := convert(c, testconfig.GetTestConfig(nil, nil), rawHTMLContent)
	c.Assert(got, qt.Equals, "<p>inline <!-- raw HTML omitted --> end</p>\n<!-- raw HTML omitted -->")
}

func TestConvertRawHTMLUnsafe(t *testing.T) {
	c := qt.New(t)
	cfg := config.FromTOMLConfigString(`
[markup.djot]
unsafe = true
`)
	got := convert(c, testconfig.GetTestConfig(nil, cfg), rawHTMLContent)
	c.Assert(got, qt.Equals, "<p>inline <b>bold</b> end</p>\n<div>block</div>\n")
}
