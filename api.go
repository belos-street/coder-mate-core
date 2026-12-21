// Package codematecore provides a deterministic, concurrency-safe syntax
// highlighting engine for Go. It tokenizes source code with an FSM-based
// tokenizer across 17 built-in languages and renders inline-styled HTML with
// 10 built-in themes. Built-in languages and themes register automatically on
// first use; the same package can be compiled to WebAssembly via ./cmd/wasm.
package codematecore

import (
	"container/list"

	"github.com/belos-street/coder-mate-core/core"
	"github.com/belos-street/coder-mate-core/language"
	"github.com/belos-street/coder-mate-core/theme"
)

const DefaultPreStyle = `background: #1E1E1E; padding: 16px; border-radius: 8px; font-family: 'Consolas', 'Monaco', monospace; font-size: 14px; line-height: 1.5; white-space: pre;`

const DefaultLineClassPrefix = "line-"

type Highlighter interface {
	CodeToTokens(code, lang string) (core.TokenStream, error)
	CodeToHtml(code, lang string, opts ...HtmlOption) (string, error)
	UpdateTheme(t any) error
}

type HighlighterOptions struct {
	Theme           any
	PreStyle        string
	LineClassPrefix string
}

type HtmlOption func(*htmlOptions)

type htmlOptions struct {
	PreStyle        string
	LineClassPrefix string
}

func WithPreStyle(style string) HtmlOption {
	return func(o *htmlOptions) {
		o.PreStyle = style
	}
}

func WithLineClassPrefix(prefix string) HtmlOption {
	return func(o *htmlOptions) {
		o.LineClassPrefix = prefix
	}
}

func NewHighlighter(opts HighlighterOptions) Highlighter {
	return newHighlighter(opts)
}

func newHighlighter(opts HighlighterOptions) *highlighter {
	language.EnsureBuiltinsRegistered()
	theme.EnsureBuiltinsRegistered()

	// 未知主题名 / 无效类型回退默认主题（文档化行为，见 ResolveThemeOrDefault）
	currentTheme := theme.ResolveThemeOrDefault(opts.Theme)

	return &highlighter{
		current:         newThemeState(currentTheme),
		defaultPreStyle: opts.PreStyle,
		lineClassPrefix: opts.LineClassPrefix,
		cache:           make(map[string]*cachedEntry),
		lru:             list.New(),
	}
}
