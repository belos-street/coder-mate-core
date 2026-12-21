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

func TestJSDispose_InvalidArgs(t *testing.T) {
	requireErrorMessage(t, jsDispose(js.Value{}, nil), "expected 1 argument")
	if res := jsDispose(js.Value{}, []js.Value{js.ValueOf(123456)}); res != nil {
		t.Errorf("expected idempotent nil for unknown numeric id, got %v", res)
	}
}
