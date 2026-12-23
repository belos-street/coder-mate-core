//go:build js && wasm

package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"syscall/js"

	codematecore "github.com/belos-street/coder-mate-core"
	"github.com/belos-street/coder-mate-core/core"
	"github.com/belos-street/coder-mate-core/language"
	"github.com/belos-street/coder-mate-core/theme"
)

var (
	mu           sync.Mutex
	nextID       int
	highlighters = map[int]codematecore.Highlighter{}
	defaultHL    codematecore.Highlighter
)

func main() {
	language.RegisterBuiltins()
	theme.RegisterBuiltInThemes()

	defaultHL = codematecore.NewHighlighter(codematecore.HighlighterOptions{})

	js.Global().Set("coderMateHighlight", js.FuncOf(jsCoderMateHighlight))

	coderMate := map[string]interface{}{
		"createHighlighter": js.FuncOf(jsCreateHighlighter),
		"highlight":         js.FuncOf(jsHighlight),
		"codeToTokens":      js.FuncOf(jsCodeToTokens),
		"updateTheme":       js.FuncOf(jsUpdateTheme),
		"dispose":           js.FuncOf(jsDispose),
		"getThemes":         js.FuncOf(jsGetThemes),
		"getLanguages":      js.FuncOf(jsGetLanguages),
	}
	js.Global().Set("coderMate", js.ValueOf(coderMate))

	select {}
}

// maxHighlighterID 是合法高亮器 id 的上界：wasm 的 int 为 32 位，id 为自增正整数。
const maxHighlighterID = 1<<31 - 1

// parseID 校验并解析高亮器 id：必须是 [1, maxHighlighterID] 内的整数。
// syscall/js 的 Int() 对非 number 会 panic，因此必须先检查 Type 再用 Float 校验范围。
func parseID(v js.Value) (int, bool) {
	if v.Type() != js.TypeNumber {
		return 0, false
	}
	f := v.Float()
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 1 || f > float64(maxHighlighterID) {
		return 0, false
	}
	return int(f), true
}

func stringArg(v js.Value) (string, bool) {
	if v.Type() != js.TypeString {
		return "", false
	}
	return v.String(), true
}

func jsCoderMateHighlight(this js.Value, args []js.Value) interface{} {
	if len(args) < 2 {
		return errorResult("expected 2 arguments: code, lang")
	}
	code, ok := stringArg(args[0])
	if !ok {
		return errorResult(`argument "code" must be a string`)
	}
	lang, ok := stringArg(args[1])
	if !ok {
		return errorResult(`argument "lang" must be a string`)
	}

	result, err := defaultHL.CodeToHtml(code, lang)
	if err != nil {
		return errorResult(err.Error())
	}
	return successResult(result)
}

func jsCreateHighlighter(this js.Value, args []js.Value) interface{} {
	opts := codematecore.HighlighterOptions{}
	if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
		obj := args[0]
		if obj.Type() != js.TypeObject {
			return errorResult("options must be an object")
		}
		if v := obj.Get("theme"); !v.IsUndefined() && !v.IsNull() {
			s, ok := stringArg(v)
			if !ok {
				return errorResult(`option "theme" must be a string`)
			}
			opts.Theme = s
		}
		if v := obj.Get("preStyle"); !v.IsUndefined() && !v.IsNull() {
			s, ok := stringArg(v)
			if !ok {
				return errorResult(`option "preStyle" must be a string`)
			}
			opts.PreStyle = s
		}
		if v := obj.Get("lineClassPrefix"); !v.IsUndefined() && !v.IsNull() {
			s, ok := stringArg(v)
			if !ok {
				return errorResult(`option "lineClassPrefix" must be a string`)
			}
			opts.LineClassPrefix = s
		}
	}

	hl := codematecore.NewHighlighter(opts)

	mu.Lock()
	nextID++
	id := nextID
	highlighters[id] = hl
	mu.Unlock()

	return id
}

func jsHighlight(this js.Value, args []js.Value) interface{} {
	if len(args) < 3 {
		return errorResult("expected 3 arguments: id, code, lang")
	}
	id, ok := parseID(args[0])
	if !ok {
		return errorResult(`argument "id" must be a positive integer`)
	}
	code, ok := stringArg(args[1])
	if !ok {
		return errorResult(`argument "code" must be a string`)
	}
	lang, ok := stringArg(args[2])
	if !ok {
		return errorResult(`argument "lang" must be a string`)
	}

	mu.Lock()
	hl, ok := highlighters[id]
	mu.Unlock()

	if !ok {
		return errorResult("highlighter not found")
	}

	result, err := hl.CodeToHtml(code, lang)
	if err != nil {
		return errorResult(err.Error())
	}
	return successResult(result)
}

// jsCodeToTokens 用默认实例把整段代码分词为按行分组的原始 token 流。
// 返回的 token 只含 text/scope/line/col，不带主题内联 Style（主题无关，供前端映射类名）。
func jsCodeToTokens(this js.Value, args []js.Value) interface{} {
	if len(args) < 2 {
		return errorResult("expected 2 arguments: code, lang")
	}
	code, ok := stringArg(args[0])
	if !ok {
		return errorResult(`argument "code" must be a string`)
	}
	lang, ok := stringArg(args[1])
	if !ok {
		return errorResult(`argument "lang" must be a string`)
	}

	rows, err := defaultHL.CodeToTokens(code, lang)
	if err != nil {
		return errorResult(err.Error())
	}
	return tokensResult(rows)
}

func writeJSONString(b *strings.Builder, s string) {
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(fmt.Sprintf(`\u%04x`, r))
			} else {
				b.WriteRune(r)
			}
		}
	}
}

// tokensResult 手写 JSON 后经 JSON.parse 转为 JS 对象：
// 逐个 map[string]interface{} 经 syscall/js 反射转换开销大，而 encoding/json 会显著增大 WASM 体积。
func tokensResult(rows core.TokenStream) interface{} {
	var b strings.Builder
	b.WriteString(`{"tokens":[`)
	for i, row := range rows {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('[')
		for j, token := range row {
			if j > 0 {
				b.WriteByte(',')
			}
			b.WriteString(`{"text":"`)
			writeJSONString(&b, token.Text)
			b.WriteString(`","scope":"`)
			writeJSONString(&b, token.Scope)
			b.WriteString(`","line":`)
			b.WriteString(strconv.Itoa(token.Line))
			b.WriteString(`,"col":[`)
			b.WriteString(strconv.Itoa(token.Col[0]))
			b.WriteByte(',')
			b.WriteString(strconv.Itoa(token.Col[1]))
			b.WriteString(`]}`)
		}
		b.WriteByte(']')
	}
	b.WriteString(`]}`)
	return js.Global().Get("JSON").Call("parse", b.String())
}

func jsUpdateTheme(this js.Value, args []js.Value) interface{} {
	if len(args) < 2 {
		return errorResult("expected 2 arguments: id, theme")
	}
	id, ok := parseID(args[0])
	if !ok {
		return errorResult(`argument "id" must be a positive integer`)
	}
	themeName, ok := stringArg(args[1])
	if !ok {
		return errorResult(`argument "theme" must be a string`)
	}

	mu.Lock()
	hl, ok := highlighters[id]
	mu.Unlock()

	if !ok {
		return errorResult("highlighter not found")
	}

	err := hl.UpdateTheme(themeName)
	if err != nil {
		return errorResult(err.Error())
	}
	return nil
}

func jsDispose(this js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return errorResult("expected 1 argument: id")
	}
	id, ok := parseID(args[0])
	if !ok {
		return errorResult(`argument "id" must be a positive integer`)
	}

	mu.Lock()
	delete(highlighters, id)
	mu.Unlock()

	return nil
}

func jsGetThemes(this js.Value, args []js.Value) interface{} {
	themes := theme.ListThemes()
	result := make([]interface{}, len(themes))
	for i, t := range themes {
		result[i] = map[string]interface{}{
			"id":          t.ID,
			"displayName": t.DisplayName,
		}
	}
	return js.ValueOf(result)
}

func jsGetLanguages(this js.Value, args []js.Value) interface{} {
	langs := language.ListLanguages()
	result := make([]interface{}, len(langs))
	for i, l := range langs {
		aliases := l.Aliases()
		jsAliases := make([]interface{}, len(aliases))
		for j, a := range aliases {
			jsAliases[j] = a
		}
		result[i] = map[string]interface{}{
			"id":      l.ID(),
			"aliases": jsAliases,
		}
	}
	return js.ValueOf(result)
}

func successResult(html string) interface{} {
	return js.ValueOf(map[string]interface{}{
		"html": html,
	})
}

func errorResult(msg string) interface{} {
	return js.ValueOf(map[string]interface{}{
		"error": msg,
	})
}
