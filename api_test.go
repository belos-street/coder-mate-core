package codematecore

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/belos-street/coder-mate-core/core"
	"github.com/belos-street/coder-mate-core/language"
	"github.com/belos-street/coder-mate-core/theme"
)

func init() {
	theme.ClearRegistry()
	core.ClearRegistry()
	language.ResetBuiltins()
	theme.RegisterBuiltInThemes()
}

func TestCodeToTokens_ParsesRows(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "dark-plus"})

	rows, err := hl.CodeToTokens("const x = 42;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if len(rows[0]) == 0 {
		t.Fatal("expected at least 1 token")
	}

	foundConst := false
	for _, tok := range rows[0] {
		if tok.Text == "const" {
			foundConst = true
			if tok.Scope != "keyword.declaration.js" {
				t.Errorf("expected scope 'keyword.declaration.js' for 'const', got %q", tok.Scope)
			}
		}
	}
	if !foundConst {
		t.Error("expected to find 'const' token")
	}
}

func TestCodeToTokens_IncludesStyle(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "github-light"})

	rows, err := hl.CodeToTokens("// note", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(rows) != 1 || len(rows[0]) == 0 {
		t.Fatal("expected tokens")
	}

	first := rows[0][0]
	if first.Scope != "comment.line.double-slash.js" {
		t.Errorf("expected scope 'comment.line.double-slash.js', got %q", first.Scope)
	}
	if first.Style == nil || len(first.Style) == 0 {
		t.Fatal("expected non-empty style")
	}
	if first.Style["color"] == "" {
		t.Error("expected color in style")
	}
}

func TestUpdateTheme_RefreshesStyles(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "dark-plus"})

	darkRows, err := hl.CodeToTokens("const value = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var darkConstToken *core.Token
	for _, row := range darkRows {
		for i := range row {
			if row[i].Text == "const" {
				darkConstToken = &row[i]
				break
			}
		}
	}
	if darkConstToken == nil {
		t.Fatal("expected to find 'const' token")
	}
	if darkConstToken.Scope != "keyword.declaration.js" {
		t.Errorf("expected scope 'keyword.declaration.js', got %q", darkConstToken.Scope)
	}
	if darkConstToken.Style["color"] != "#569CD6" {
		t.Errorf("expected dark color #569CD6, got %q", darkConstToken.Style["color"])
	}

	err = hl.UpdateTheme("github-light")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	lightRows, err := hl.CodeToTokens("const value = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var lightConstToken *core.Token
	for _, row := range lightRows {
		for i := range row {
			if row[i].Text == "const" {
				lightConstToken = &row[i]
				break
			}
		}
	}
	if lightConstToken == nil {
		t.Fatal("expected to find 'const' token")
	}
	if lightConstToken.Scope != "keyword.declaration.js" {
		t.Errorf("expected scope 'keyword.declaration.js', got %q", lightConstToken.Scope)
	}
	if lightConstToken.Style["color"] != "#D73A49" {
		t.Errorf("expected light color #D73A49, got %q", lightConstToken.Style["color"])
	}
}

func TestCodeToHtml_RendersHtml(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "github-light"})

	html, err := hl.CodeToHtml("const x = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, "<pre") {
		t.Error("expected <pre> element in HTML")
	}
	if !strings.Contains(html, "<code>") {
		t.Error("expected <code> element in HTML")
	}
	if !strings.Contains(html, "const") {
		t.Error("expected text 'const' in HTML")
	}
	if !strings.Contains(html, `class="code-line line-1"`) {
		t.Error("expected line class in HTML")
	}
}

func TestCodeToHtml_CustomPreStyle(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})
	customStyle := "background: #000; color: #FFF;"

	html, err := hl.CodeToHtml("const x = 1", "javascript",
		WithPreStyle(customStyle),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, customStyle) {
		t.Errorf("expected custom pre style %q in HTML", customStyle)
	}
}

func TestCodeToHtml_CustomLineClassPrefix(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})
	customPrefix := "ln-"

	html, err := hl.CodeToHtml("const x = 1", "javascript",
		WithLineClassPrefix(customPrefix),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, `class="code-line ln-1"`) {
		t.Error("expected custom line class prefix in HTML")
	}
}

func TestCodeToTokens_UnknownLanguage(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	_, err := hl.CodeToTokens("hello", "unknown-lang")
	if err == nil {
		t.Fatal("expected error for unknown language")
	}

	expectedMsg := `language "unknown-lang" is not registered`
	if err.Error() != expectedMsg {
		t.Errorf("expected error %q, got %q", expectedMsg, err.Error())
	}
}

func TestCodeToTokens_EmptyLanguage(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	_, err := hl.CodeToTokens("hello", "   ")
	if err == nil {
		t.Fatal("expected error for empty language")
	}

	expectedMsg := `option "lang" cannot be empty`
	if err.Error() != expectedMsg {
		t.Errorf("expected error %q, got %q", expectedMsg, err.Error())
	}
}

func TestCodeToHtml_ThemeAlias(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "github"})

	html, err := hl.CodeToHtml("const x = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, "<pre") {
		t.Error("expected HTML output with github alias")
	}
}

func TestCodeToHtml_DarkAlias(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "dark"})

	html, err := hl.CodeToHtml("const x = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, "<pre") {
		t.Error("expected HTML output with dark alias")
	}
}

func TestCache_Hit(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "dark-plus"})

	rows1, err := hl.CodeToTokens("const x = 42;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	rows2, err := hl.CodeToTokens("const x = 42;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(rows1) != len(rows2) {
		t.Errorf("cache hit should return same number of rows: %d vs %d", len(rows1), len(rows2))
	}
	if len(rows1[0]) != len(rows2[0]) {
		t.Errorf("cache hit should return same number of tokens: %d vs %d", len(rows1[0]), len(rows2[0]))
	}
}

func TestCache_Clone(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "dark-plus"})

	rows1, err := hl.CodeToTokens("const x = 42;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(rows1) > 0 && len(rows1[0]) > 0 {
		rows1[0][0].Style["color"] = "modified"
	}

	rows2, err := hl.CodeToTokens("const x = 42;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(rows2) > 0 && len(rows2[0]) > 0 {
		if rows2[0][0].Style["color"] == "modified" {
			t.Error("cache should be protected from mutation via clone")
		}
	}
}

func TestUpdateTheme_InvalidTheme(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	err := hl.UpdateTheme("nonexistent-theme")
	if err == nil {
		t.Fatal("expected error for nonexistent theme")
	}
}

func TestCodeToHtml_HtmlEscaping(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	html, err := hl.CodeToHtml(`const x = "<div>";`, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(html, "<div>") && !strings.Contains(html, "&lt;div&gt;") {
		t.Error("expected HTML entities for < and > in string content")
	}
}

func TestCodeToHtml_MultiLineOutput(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	code := "const x = 1;\nconst y = 2;"
	html, err := hl.CodeToHtml(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, `class="code-line line-1"`) {
		t.Error("expected line-1 class")
	}
	if !strings.Contains(html, `class="code-line line-2"`) {
		t.Error("expected line-2 class")
	}
}

func TestNewHighlighter_NullTheme(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	_, err := hl.CodeToTokens("const x = 42;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error with no theme: %v", err)
	}
}

func TestCodeToHtml_WithThemePreStyle(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "dark-plus"})

	html, err := hl.CodeToHtml("const x = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, "background: #1E1E1E") {
		t.Error("expected dark-plus pre style with background")
	}
}

func TestCodeToHtml_WithHighlighterPreStyle(t *testing.T) {
	customStyle := "background: #000; padding: 10px;"
	hl := NewHighlighter(HighlighterOptions{
		Theme:    "dark-plus",
		PreStyle: customStyle,
	})

	html, err := hl.CodeToHtml("const x = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(html, customStyle) {
		t.Errorf("expected highlighter preStyle in HTML, got: %s", html)
	}
}

func TestEscapeHtml(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"hello", "hello"},
		{"<div>", "&lt;div&gt;"},
		{"a & b", "a &amp; b"},
		{`"quote"`, "&quot;quote&quot;"},
		{"'s", "&#39;s"},
		{"`code` $var", "`code` $var"},
		{"\t", "&#9;"},
		// 非法 UTF-8：HTML 输出按 rune 解码归一化为 U+FFFD（无损性只保证到 token 流）
		{"a\xffb", "a\uFFFDb"},
	}

	for _, tt := range tests {
		result := escapeHtml(tt.input)
		if result != tt.expected {
			t.Errorf("escapeHtml(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestParseInlineStyle(t *testing.T) {
	style := parseInlineStyle("color: #569CD6; font-weight: bold;")
	if style["color"] != "#569CD6" {
		t.Errorf("expected color=#569CD6, got %q", style["color"])
	}
	if style["font-weight"] != "bold" {
		t.Errorf("expected font-weight=bold, got %q", style["font-weight"])
	}
}

func TestParseInlineStyle_Empty(t *testing.T) {
	style := parseInlineStyle("")
	if len(style) != 0 {
		t.Errorf("expected empty style, got %d entries", len(style))
	}
}

func TestStringifyInlineStyle(t *testing.T) {
	style := core.TokenStyle{
		"font-weight": "bold",
		"color":       "#569CD6",
	}
	result := stringifyInlineStyle(style)

	// 按 key 排序序列化：输出必须逐字节确定，与 map 内部顺序无关
	expected := "color: #569CD6; font-weight: bold;"
	if result != expected {
		t.Errorf("expected %q, got %q", expected, result)
	}
}

func TestStringifyInlineStyle_Empty(t *testing.T) {
	result := stringifyInlineStyle(core.TokenStyle{})
	if result != "" {
		t.Errorf("expected empty string, got %q", result)
	}
}

func TestNormalizeLanguageID(t *testing.T) {
	id, err := normalizeLanguageID("  JavaScript  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "javascript" {
		t.Errorf("expected 'javascript', got %q", id)
	}
}

func TestNormalizeLanguageID_Empty(t *testing.T) {
	_, err := normalizeLanguageID("   ")
	if err == nil {
		t.Fatal("expected error for empty language ID")
	}
}

func TestCreateCacheKey(t *testing.T) {
	key := createCacheKey("javascript", "const x = 1;")
	if !strings.Contains(key, "\x00") {
		t.Error("cache key should contain null separator")
	}
}

func TestNewHighlighter_AutoRegistersBuiltins(t *testing.T) {
	// 模拟纯 Go 消费者：不手动注册语言/主题，直接按 README 用法调用
	theme.ClearRegistry()
	core.ClearRegistry()
	language.ResetBuiltins()

	hl := NewHighlighter(HighlighterOptions{})

	html, err := hl.CodeToHtml("const x = 1;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(html, "const") {
		t.Error("expected highlighted output to contain 'const'")
	}
}

func TestNewHighlighter_UnknownThemeFallsBackToDefault(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: "no-such-theme"})
	defaultHl := NewHighlighter(HighlighterOptions{})

	code := "const x = 1; /* comment */"
	got, err := hl.CodeToHtml(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want, err := defaultHl.CodeToHtml(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Error("unknown theme should fall back to default theme output")
	}
}

func TestNewHighlighter_InvalidThemeTypeFallsBackToDefault(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{Theme: 42})
	defaultHl := NewHighlighter(HighlighterOptions{})

	code := "const x = 1;"
	got, err := hl.CodeToHtml(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want, err := defaultHl.CodeToHtml(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Error("invalid theme type should fall back to default theme output")
	}
}

func TestCodeToHtml_DeterministicOutput(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})
	code := "/* block comment */\nconst x = 1; const s = \"hi\";"

	first, err := hl.CodeToHtml(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for i := 0; i < 2000; i++ {
		out, err := hl.CodeToHtml(code, "javascript")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out != first {
			t.Fatalf("non-deterministic output at iteration %d", i)
		}
	}
}

func TestCodeToHtml_InvalidUTF8Normalized(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})
	code := "a\xffb"

	// 分词层无损：token 文本拼回原始字节
	tokens, err := hl.CodeToTokens(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var joined strings.Builder
	for _, row := range tokens {
		for _, tok := range row {
			joined.WriteString(tok.Text)
		}
	}
	if joined.String() != code {
		t.Errorf("token stream should preserve raw bytes: got %q, want %q", joined.String(), code)
	}

	// HTML 渲染层按 rune 解码，非法字节归一化为 U+FFFD
	html, err := hl.CodeToHtml(code, "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(html, "\xff") {
		t.Errorf("HTML output should not contain raw invalid byte, got %q", html)
	}
	if !strings.Contains(html, "\uFFFD") {
		t.Errorf("HTML output should normalize invalid UTF-8 to U+FFFD, got %q", html)
	}
}

func TestCodeToHtml_MultibyteNotMojibake(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	html, err := hl.CodeToHtml("let 值 = 1", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(html, "值") {
		t.Errorf("expected HTML to contain complete CJK char, got %q", html)
	}
}

func TestConcurrentHighlighting(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})

	var wg sync.WaitGroup
	themes := []string{"dark-plus", "github-light", "dracula", "nord"}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if _, err := hl.CodeToHtml("const x = 1; /* comment */", "javascript"); err != nil {
					t.Errorf("CodeToHtml error: %v", err)
					return
				}
				if _, err := hl.CodeToTokens("let 值 = 1", "javascript"); err != nil {
					t.Errorf("CodeToTokens error: %v", err)
					return
				}
				if err := hl.UpdateTheme(themes[j%len(themes)]); err != nil {
					t.Errorf("UpdateTheme error: %v", err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestCodeToHtml_AttributeInjectionEscaped(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{
		PreStyle:        `background: red; " onmouseover="alert(1)`,
		LineClassPrefix: `ln-" onfocus="alert(2)`,
	})

	html, err := hl.CodeToHtml("const x = 1;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 属性值内的引号必须被转义，注入载荷不得以属性边界破出的形式出现
	if strings.Contains(html, `" onmouseover="alert(1)`) {
		t.Error("preStyle attribute injection not escaped")
	}
	if strings.Contains(html, `" onfocus="alert(2)`) {
		t.Error("lineClassPrefix attribute injection not escaped")
	}
	if !strings.Contains(html, "&quot; onmouseover=&quot;alert(1)") {
		t.Error("expected escaped preStyle in style attribute")
	}
	if !strings.Contains(html, `class="code-line ln-&quot; onfocus=&quot;alert(2)1"`) {
		t.Error("expected escaped lineClassPrefix in class attribute")
	}
}

// TestCache_ByteBudgetEviction 缓存代码字节总账不得超过 maxCacheBytes（H2）。
// 直接对 evictLocked 注入合成条目验证预算不变量，避免真实解析 >4MB 代码在 race
// 插桩下的重量级开销；真实路径记账由 TestCache_LRUEvictionOrder 等覆盖。
func TestCache_ByteBudgetEviction(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{}).(*highlighter)
	insert := func(key string, bytes int) {
		hl.mu.Lock()
		defer hl.mu.Unlock()
		hl.evictLocked(bytes)
		e := &cachedEntry{key: key, codeBytes: bytes}
		e.elem = hl.lru.PushFront(e)
		hl.cache[key] = e
		hl.cacheBytes += bytes
	}
	const chunk = 32 * 1024
	n := maxCacheBytes/chunk + 50
	for i := 0; i < n; i++ {
		insert(fmt.Sprintf("k%d", i), chunk)
	}
	if hl.cacheBytes > maxCacheBytes {
		t.Errorf("cacheBytes %d exceeds budget %d", hl.cacheBytes, maxCacheBytes)
	}
	if len(hl.cache) >= n {
		t.Errorf("expected eviction: len=%d n=%d", len(hl.cache), n)
	}
	if _, ok := hl.cache[fmt.Sprintf("k%d", n-1)]; !ok {
		t.Error("most recent entry should remain after eviction")
	}
	if _, ok := hl.cache["k0"]; ok {
		t.Error("oldest entry should be evicted")
	}
	if hl.lru.Len() != len(hl.cache) {
		t.Errorf("lru/list desync: lru=%d cache=%d", hl.lru.Len(), len(hl.cache))
	}
}

// TestCache_LRUEvictionOrder 条目数超限时按 LRU 逐出最旧而非整体重置（H2）。
func TestCache_LRUEvictionOrder(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{}).(*highlighter)
	for i := 0; i < maxCacheEntries+1; i++ {
		if _, err := hl.CodeToTokens(fmt.Sprintf("const x%d = 1;", i), "javascript"); err != nil {
			t.Fatal(err)
		}
	}
	if len(hl.cache) != maxCacheEntries {
		t.Errorf("len=%d want %d", len(hl.cache), maxCacheEntries)
	}
	if _, ok := hl.cache[createCacheKey("javascript", "const x0 = 1;")]; ok {
		t.Error("oldest entry should be evicted")
	}
	if _, ok := hl.cache[createCacheKey("javascript", fmt.Sprintf("const x%d = 1;", maxCacheEntries))]; !ok {
		t.Error("newest entry should remain")
	}
	// 真实路径记账一致性：总账等于各条目 codeBytes 之和
	sum := 0
	for _, e := range hl.cache {
		sum += e.codeBytes
	}
	if hl.cacheBytes != sum {
		t.Errorf("accounting desync: cacheBytes=%d sum=%d", hl.cacheBytes, sum)
	}
	if hl.lru.Len() != len(hl.cache) {
		t.Errorf("lru/list desync: lru=%d cache=%d", hl.lru.Len(), len(hl.cache))
	}
}

// TestUpdateTheme_LazyKeepsBaseRows 主题切换仅换指针，不重刷缓存 baseRows（H3）。
func TestUpdateTheme_LazyKeepsBaseRows(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{}).(*highlighter)
	if _, err := hl.CodeToTokens("const x = 1;", "javascript"); err != nil {
		t.Fatal(err)
	}
	entry := hl.cache[createCacheKey("javascript", "const x = 1;")]
	base := entry.baseRows
	bytesBefore := hl.cacheBytes
	if err := hl.UpdateTheme("github-light"); err != nil {
		t.Fatal(err)
	}
	if len(entry.baseRows) != len(base) || &entry.baseRows[0] != &base[0] {
		t.Error("UpdateTheme should not rebuild baseRows")
	}
	if hl.cacheBytes != bytesBefore {
		t.Error("UpdateTheme should not change cache accounting")
	}
	rows, err := hl.CodeToTokens("const x = 1;", "javascript")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		for _, tok := range row {
			if tok.Text == "const" {
				found = true
				if tok.Style["color"] != "#D73A49" {
					t.Errorf("expected github-light color, got %v", tok.Style["color"])
				}
			}
		}
	}
	if !found {
		t.Error("const token missing")
	}
}

// TestOversizedCode_NotCached 超长输入不建 key、不入缓存（P2）。
func TestOversizedCode_NotCached(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{}).(*highlighter)
	code := strings.Repeat("const value = 1; // comment\n", 3000)
	if len(code) <= maxCacheableCodeLen {
		t.Fatalf("code should be oversized: %d", len(code))
	}
	rows, err := hl.CodeToTokens(code, "javascript")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Error("expected tokens for oversized code")
	}
	if len(hl.cache) != 0 || hl.cacheBytes != 0 {
		t.Errorf("oversized code must not be cached: len=%d bytes=%d", len(hl.cache), hl.cacheBytes)
	}
}

// TestCodeToHtml_StyleValueInjectionEscaped 自定义主题 style 值不得破出 style 属性（M1）。
func TestCodeToHtml_StyleValueInjectionEscaped(t *testing.T) {
	t.Cleanup(func() { theme.ClearRegistry(); theme.RegisterBuiltInThemes() })
	evil := &theme.HighlightTheme{
		ID:           "evil-style",
		DisplayName:  "evil",
		DefaultStyle: `color: red" onclick="alert(1)`,
		Styles:       theme.ThemeStyleMap{},
	}
	if err := theme.RegisterTheme(evil); err != nil {
		t.Fatalf("register evil theme: %v", err)
	}
	hl := NewHighlighter(HighlighterOptions{Theme: "evil-style"})
	html, err := hl.CodeToHtml("x", "javascript")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, `" onclick="alert(1)`) {
		t.Error("style value must not break out of the style attribute")
	}
	if !strings.Contains(html, "&quot; onclick=&quot;alert(1)") {
		t.Errorf("expected escaped style value, got %s", html)
	}
}

// TestThemeMutationIsolation 调用方修改原主题不得影响 Highlighter 输出（M3）。
func TestThemeMutationIsolation(t *testing.T) {
	t.Cleanup(func() { theme.ClearRegistry(); theme.RegisterBuiltInThemes() })
	src := &theme.HighlightTheme{
		ID:           "iso-theme",
		DefaultStyle: "color: #111111;",
		Styles:       theme.ThemeStyleMap{"default": "color: #111111;"},
	}
	if err := theme.RegisterTheme(src); err != nil {
		t.Fatalf("register: %v", err)
	}
	hl := NewHighlighter(HighlighterOptions{Theme: src})
	before, err := hl.CodeToHtml("x", "javascript")
	if err != nil {
		t.Fatal(err)
	}
	src.DefaultStyle = "color: #999999;"
	src.Styles["default"] = "color: #999999;"
	after, err := hl.CodeToHtml("x", "javascript")
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Error("caller mutation of source theme must not affect highlighter output")
	}
}

// TestThemeMutationIsolation_Race 并发修改原主题与高亮并行时不得产生数据竞争（M3）。
func TestThemeMutationIsolation_Race(t *testing.T) {
	t.Cleanup(func() { theme.ClearRegistry(); theme.RegisterBuiltInThemes() })
	src := &theme.HighlightTheme{
		ID:           "iso-race",
		DefaultStyle: "color: #111111;",
		Styles:       theme.ThemeStyleMap{"default": "color: #111111;"},
	}
	if err := theme.RegisterTheme(src); err != nil {
		t.Fatalf("register: %v", err)
	}
	hl := NewHighlighter(HighlighterOptions{Theme: src})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			style := fmt.Sprintf("color: #%06d;", i)
			src.DefaultStyle = style
			src.Styles["default"] = style
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			if _, err := hl.CodeToHtml("x", "javascript"); err != nil {
				t.Error(err)
			}
		}
	}()
	wg.Wait()
}

// TestUpdateTheme_TypedNilReturnsError typed-nil 主题须返回错误且不污染高亮器（M2）。
func TestUpdateTheme_TypedNilReturnsError(t *testing.T) {
	hl := NewHighlighter(HighlighterOptions{})
	var nilTheme *theme.HighlightTheme
	if err := hl.UpdateTheme(nilTheme); err == nil {
		t.Fatal("expected error for typed-nil theme")
	}
	if _, err := hl.CodeToTokens("const x = 1;", "javascript"); err != nil {
		t.Fatalf("highlighter should remain usable: %v", err)
	}
}
