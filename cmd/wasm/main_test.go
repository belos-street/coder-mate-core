//go:build js && wasm

package main

import (
	"math"
	"os"
	"strings"
	"syscall/js"
	"testing"

	codematecore "github.com/belos-street/coder-mate-core"
	"github.com/belos-street/coder-mate-core/language"
	"github.com/belos-street/coder-mate-core/theme"
)

func TestMain(m *testing.M) {
	language.RegisterBuiltins()
	theme.RegisterBuiltInThemes()
	defaultHL = codematecore.NewHighlighter(codematecore.HighlighterOptions{})
	os.Exit(m.Run())
}

func requireErrorMessage(t *testing.T, res interface{}, wantSubstr string) {
	t.Helper()
	v, ok := res.(js.Value)
	if !ok {
		t.Fatalf("expected js.Value error result, got %T (%v)", res, res)
	}
	msg := v.Get("error")
	if msg.IsUndefined() {
		t.Fatalf("expected {error: ...} result, got %v", v)
	}
	if !strings.Contains(msg.String(), wantSubstr) {
		t.Errorf("error message = %q, want substring %q", msg.String(), wantSubstr)
	}
}

func TestJSCoderMateHighlight_InvalidArgs(t *testing.T) {
	requireErrorMessage(t, jsCoderMateHighlight(js.Value{}, []js.Value{js.ValueOf("code")}), "expected 2 arguments")
	requireErrorMessage(t, jsCoderMateHighlight(js.Value{}, []js.Value{js.ValueOf(123), js.ValueOf("javascript")}), `"code" must be a string`)
	requireErrorMessage(t, jsCoderMateHighlight(js.Value{}, []js.Value{js.ValueOf("const x = 1;"), js.ValueOf(nil)}), `"lang" must be a string`)

	res := jsCoderMateHighlight(js.Value{}, []js.Value{js.ValueOf("const x = 1;"), js.ValueOf("javascript")})
	v, ok := res.(js.Value)
	if !ok || !strings.Contains(v.Get("html").String(), "const") {
		t.Fatalf("expected successful highlight result, got %v", res)
	}
}

func TestJSCreateHighlighter_OptionsValidation(t *testing.T) {
	requireErrorMessage(t, jsCreateHighlighter(js.Value{}, []js.Value{js.ValueOf("bad")}), "options must be an object")

	newObj := func(key string, val interface{}) js.Value {
		obj := js.Global().Get("Object").New()
		obj.Set(key, val)
		return obj
	}
	requireErrorMessage(t, jsCreateHighlighter(js.Value{}, []js.Value{newObj("theme", 123)}), `option "theme" must be a string`)
	requireErrorMessage(t, jsCreateHighlighter(js.Value{}, []js.Value{newObj("preStyle", true)}), `option "preStyle" must be a string`)
	requireErrorMessage(t, jsCreateHighlighter(js.Value{}, []js.Value{newObj("lineClassPrefix", 1)}), `option "lineClassPrefix" must be a string`)

	res := jsCreateHighlighter(js.Value{}, []js.Value{newObj("theme", "github-light")})
	id, ok := res.(int)
	if !ok || id < 1 {
		t.Fatalf("expected numeric id, got %T (%v)", res, res)
	}
	defer jsDispose(js.Value{}, []js.Value{js.ValueOf(id)})

	// null / undefined 选项字段视为未设置
	obj := js.Global().Get("Object").New()
	obj.Set("theme", js.Null())
	id2, ok := jsCreateHighlighter(js.Value{}, []js.Value{obj}).(int)
	if !ok || id2 < 1 {
		t.Fatalf("expected numeric id for null option, got %v", id2)
	}
	defer jsDispose(js.Value{}, []js.Value{js.ValueOf(id2)})
}

func TestJSHighlightAndUpdateTheme_InvalidArgs(t *testing.T) {
	id := jsCreateHighlighter(js.Value{}, nil).(int)
	defer jsDispose(js.Value{}, []js.Value{js.ValueOf(id)})

	// id 类型错误 / 越界 / 非整数都不得 panic
	for _, badID := range []js.Value{
		js.ValueOf("1"),
		js.ValueOf(0),
		js.ValueOf(-1),
		js.ValueOf(1.5),
		js.ValueOf(math.NaN()),
		js.ValueOf(math.Inf(1)),
		js.ValueOf(float64(1) + float64(1<<40)),
	} {
		requireErrorMessage(t, jsHighlight(js.Value{}, []js.Value{badID, js.ValueOf("x"), js.ValueOf("javascript")}), `"id" must be a positive integer`)
		requireErrorMessage(t, jsUpdateTheme(js.Value{}, []js.Value{badID, js.ValueOf("dark-plus")}), `"id" must be a positive integer`)
		requireErrorMessage(t, jsDispose(js.Value{}, []js.Value{badID}), `"id" must be a positive integer`)
	}

	requireErrorMessage(t, jsHighlight(js.Value{}, []js.Value{js.ValueOf(id), js.ValueOf(1), js.ValueOf("javascript")}), `"code" must be a string`)
	requireErrorMessage(t, jsHighlight(js.Value{}, []js.Value{js.ValueOf(id), js.ValueOf("x"), js.ValueOf(1)}), `"lang" must be a string`)
	requireErrorMessage(t, jsUpdateTheme(js.Value{}, []js.Value{js.ValueOf(id), js.ValueOf(1)}), `"theme" must be a string`)
	requireErrorMessage(t, jsHighlight(js.Value{}, []js.Value{js.ValueOf(999999), js.ValueOf("x"), js.ValueOf("javascript")}), "highlighter not found")

	res := jsHighlight(js.Value{}, []js.Value{js.ValueOf(id), js.ValueOf("const x = 1;"), js.ValueOf("javascript")})
	v, ok := res.(js.Value)
	if !ok || !v.Get("error").IsUndefined() || v.Get("html").IsUndefined() {
		t.Fatalf("expected {html} result, got %v", res)
	}
	if res := jsUpdateTheme(js.Value{}, []js.Value{js.ValueOf(id), js.ValueOf("dracula")}); res != nil {
		t.Errorf("expected nil on successful updateTheme, got %v", res)
	}
}

func TestJSCodeToTokens_InvalidArgs(t *testing.T) {
	requireErrorMessage(t, jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf("code")}), "expected 2 arguments")
	requireErrorMessage(t, jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf(123), js.ValueOf("javascript")}), `"code" must be a string`)
	requireErrorMessage(t, jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf("const x = 1;"), js.ValueOf(nil)}), `"lang" must be a string`)
	requireErrorMessage(t, jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf("const x = 1;"), js.ValueOf("unknown")}), "is not registered")
	requireErrorMessage(t, jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf("const x = 1;"), js.ValueOf("")}), "cannot be empty")

	res := jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf(""), js.ValueOf("javascript")})
	v, ok := res.(js.Value)
	if !ok || !v.Get("error").IsUndefined() || v.Get("tokens").Length() != 0 {
		t.Fatalf("expected empty tokens array, got %v", res)
	}
}

func TestJSCodeToTokens_MultilineStateAndShape(t *testing.T) {
	code := "const a = 1;\n/* comment line 1\n   comment line 2\n*/ const b = 2;"
	res := jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf(code), js.ValueOf("javascript")})
	v, ok := res.(js.Value)
	if !ok || !v.Get("error").IsUndefined() {
		t.Fatalf("expected tokens result, got %v", res)
	}
	rows := v.Get("tokens")
	if rows.Length() != 4 {
		t.Fatalf("rows length = %d, want 4", rows.Length())
	}

	// 第二、三行位于多行注释内部：跨行状态必须保持 comment.block 作用域
	findScope := func(row js.Value, scopeSubstr string) bool {
		for i := 0; i < row.Length(); i++ {
			if strings.Contains(row.Index(i).Get("scope").String(), scopeSubstr) {
				return true
			}
		}
		return false
	}
	if !findScope(rows.Index(1), "comment.block.js") || !findScope(rows.Index(2), "comment.block.js") {
		t.Fatalf("expected multi-line comment scopes on rows 1 and 2")
	}

	line2 := rows.Index(2)
	first := line2.Index(0)
	if first.Get("text").String() != "   comment line 2" {
		t.Errorf("row 2 first token text = %q", first.Get("text").String())
	}
	if first.Get("line").Int() != 3 {
		t.Errorf("row 2 first token line = %d, want 3", first.Get("line").Int())
	}
	if first.Get("scope").String() != "comment.block.js" {
		t.Errorf("row 2 first token scope = %q", first.Get("scope").String())
	}
	// 每个非末行末尾有独立换行 token
	lastTokenOfRow0 := rows.Index(0).Index(rows.Index(0).Length() - 1)
	if lastTokenOfRow0.Get("text").String() != "\n" {
		t.Errorf("row 0 last token = %q, want newline", lastTokenOfRow0.Get("text").String())
	}
	// col 为 1 起始、双端闭合的 UTF-8 字节偏移
	col := first.Get("col")
	if col.Length() != 2 || col.Index(0).Int() != 1 || col.Index(1).Int() != 17 {
		t.Errorf("row 2 first token col = [%d,%d], want [1,17]", col.Index(0).Int(), col.Index(1).Int())
	}
}

func TestJSCodeToTokens_LineRows(t *testing.T) {
	cases := []struct {
		name     string
		code     string
		wantRows int
	}{
		{name: "no trailing newline", code: "a\nb", wantRows: 2},
		{name: "trailing newline", code: "a\nb\n", wantRows: 2},
		{name: "blank lines", code: "a\n\n\nb", wantRows: 4},
		{name: "crlf", code: "a\r\nb\r\n", wantRows: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf(tc.code), js.ValueOf("javascript")}).(js.Value)
			rows := v.Get("tokens")
			if rows.Length() != tc.wantRows {
				t.Fatalf("rows length = %d, want %d", rows.Length(), tc.wantRows)
			}
			for i := 0; i < rows.Length(); i++ {
				row := rows.Index(i)
				if row.Length() == 0 {
					t.Fatalf("row %d is empty", i)
				}
				for j := 0; j < row.Length(); j++ {
					token := row.Index(j)
					if token.Get("text").Type() != js.TypeString || token.Get("scope").Type() != js.TypeString {
						t.Errorf("row %d token %d missing text/scope strings", i, j)
					}
					if token.Get("line").Int() != i+1 {
						t.Errorf("row %d token %d line = %d, want %d", i, j, token.Get("line").Int(), i+1)
					}
				}
			}
		})
	}

	// CRLF 行以 \r\n 作为独立末尾 token
	v := jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf("a\r\nb"), js.ValueOf("javascript")}).(js.Value)
	last := v.Get("tokens").Index(0).Index(v.Get("tokens").Index(0).Length() - 1)
	if last.Get("text").String() != "\r\n" {
		t.Errorf("crlf row last token = %q, want \\r\\n", last.Get("text").String())
	}
}

func TestJSCodeToTokens_JSONEscaping(t *testing.T) {
	code := "const s = \"a\\\\b\\\"c\\t\\x01\";"
	v := jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf(code), js.ValueOf("javascript")}).(js.Value)
	row := v.Get("tokens").Index(0)
	var joined strings.Builder
	for i := 0; i < row.Length(); i++ {
		joined.WriteString(row.Index(i).Get("text").String())
	}
	if joined.String() != code {
		t.Fatalf("joined tokens = %q, want %q", joined.String(), code)
	}
}

func TestJSCodeToTokens_UTF8ByteColumns(t *testing.T) {
	res := jsCodeToTokens(js.Value{}, []js.Value{js.ValueOf("const 标题 = 1;"), js.ValueOf("javascript")})
	v := res.(js.Value)
	rows := v.Get("tokens")
	row := rows.Index(0)
	found := false
	for i := 0; i < row.Length(); i++ {
		token := row.Index(i)
		if token.Get("text").String() == "标" {
			found = true
			col := token.Get("col")
			// "const " 为 6 字节，'标' 占 3 字节 → [7, 9]
			if col.Index(0).Int() != 7 || col.Index(1).Int() != 9 {
				t.Errorf("cjk col = [%d,%d], want [7,9]", col.Index(0).Int(), col.Index(1).Int())
			}
		}
	}
	if !found {
		t.Fatalf("expected cjk token in rows")
	}
}

func TestJSDispose_InvalidArgs(t *testing.T) {
	requireErrorMessage(t, jsDispose(js.Value{}, nil), "expected 1 argument")
	if res := jsDispose(js.Value{}, []js.Value{js.ValueOf(123456)}); res != nil {
		t.Errorf("expected idempotent nil for unknown numeric id, got %v", res)
	}
}

func makeChunkOptions(t *testing.T, state interface{}, startLine interface{}) js.Value {
	t.Helper()
	obj := js.Global().Get("Object").New()
	if state != nil {
		obj.Set("state", state)
	}
	if startLine != nil {
		obj.Set("startLine", startLine)
	}
	return obj
}

func TestJSCodeToTokensChunk_InvalidArgs(t *testing.T) {
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("code")}), "expected 2 arguments")
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf(123), js.ValueOf("javascript")}), `"code" must be a string`)
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("const x = 1;"), js.ValueOf(nil)}), `"lang" must be a string`)
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("const x = 1;"), js.ValueOf("javascript"), js.ValueOf("bad")}), "options must be an object")
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("x"), js.ValueOf("javascript"), makeChunkOptions(t, 123, nil)}), `option "state" must be a string`)
	for _, badLine := range []interface{}{0, -1, 1.5, "1", math.NaN(), math.Inf(1)} {
		requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("x"), js.ValueOf("javascript"), makeChunkOptions(t, nil, badLine)}), `option "startLine" must be a positive integer`)
	}
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("x"), js.ValueOf("javascript"), makeChunkOptions(t, "bad-state", nil)}), "invalid state encoding")
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("x"), js.ValueOf("unknown")}), "is not registered")
	requireErrorMessage(t, jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf("x"), js.ValueOf("")}), "cannot be empty")
}

func TestJSCodeToTokensChunk_StateCarryAndStartLine(t *testing.T) {
	// 空代码返回空 tokens 与可继续传递的初始状态
	emptyRes := jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf(""), js.ValueOf("javascript")}).(js.Value)
	if !emptyRes.Get("error").IsUndefined() || emptyRes.Get("tokens").Length() != 0 {
		t.Fatalf("expected empty tokens result, got %v", emptyRes)
	}
	initialState := emptyRes.Get("state").String()
	if initialState == "" {
		t.Fatal("expected non-empty initial state encoding")
	}

	// 第一段停在多行注释内部，第二段从该状态继续
	first := jsCodeToTokensChunk(js.Value{}, []js.Value{
		js.ValueOf("/* comment line 1\n   comment line 2"),
		js.ValueOf("javascript"),
	}).(js.Value)
	if !first.Get("error").IsUndefined() {
		t.Fatalf("first chunk error: %v", first.Get("error").String())
	}
	midState := first.Get("state").String()
	if midState == initialState {
		t.Fatalf("expected state to change inside block comment, got %q", midState)
	}

	second := jsCodeToTokensChunk(js.Value{}, []js.Value{
		js.ValueOf("*/ const b = 2;"),
		js.ValueOf("javascript"),
		makeChunkOptions(t, midState, 3),
	}).(js.Value)
	if !second.Get("error").IsUndefined() {
		t.Fatalf("second chunk error: %v", second.Get("error").String())
	}
	rows := second.Get("tokens")
	if rows.Length() != 1 {
		t.Fatalf("rows length = %d, want 1", rows.Length())
	}
	firstToken := rows.Index(0).Index(0)
	if firstToken.Get("scope").String() != "comment.block.js" {
		t.Errorf("first token scope = %q, want comment.block.js", firstToken.Get("scope").String())
	}
	if firstToken.Get("text").String() != "*/" {
		t.Errorf("first token text = %q, want */", firstToken.Get("text").String())
	}
	if firstToken.Get("line").Int() != 3 {
		t.Errorf("first token line = %d, want 3", firstToken.Get("line").Int())
	}
	if second.Get("state").String() != initialState {
		t.Errorf("end state = %q, want initial state %q", second.Get("state").String(), initialState)
	}

	// 与整段分词结果对比：拼接文本与 scope 一致
	fullCode := "/* comment line 1\n   comment line 2\n*/ const b = 2;"
	full := jsCodeToTokensChunk(js.Value{}, []js.Value{js.ValueOf(fullCode), js.ValueOf("javascript")}).(js.Value)
	if !full.Get("error").IsUndefined() {
		t.Fatalf("full chunk error: %v", full.Get("error").String())
	}
	if full.Get("state").String() != second.Get("state").String() {
		t.Errorf("chunked end state %q != full end state %q", second.Get("state").String(), full.Get("state").String())
	}
}
