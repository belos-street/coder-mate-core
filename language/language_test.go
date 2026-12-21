package language

import (
	"sync"
	"testing"

	"github.com/belos-street/coder-mate-core/core"
)

func init() {
	core.ClearRegistry()
	ResetBuiltins()
	RegisterBuiltins()
}

func TestGetLanguage_Found(t *testing.T) {
	EnsureBuiltinsRegistered()
	lang, ok := GetLanguage("javascript")
	if !ok {
		t.Fatal("expected to find 'javascript'")
	}
	if lang.ID() != "javascript" {
		t.Errorf("expected ID 'javascript', got %q", lang.ID())
	}
}

func TestGetLanguage_ByAlias(t *testing.T) {
	EnsureBuiltinsRegistered()
	lang, ok := GetLanguage("js")
	if !ok {
		t.Fatal("expected to find 'js' alias")
	}
	if lang.ID() != "javascript" {
		t.Errorf("expected ID 'javascript' via alias, got %q", lang.ID())
	}
}

func TestGetLanguage_NotFound(t *testing.T) {
	EnsureBuiltinsRegistered()
	_, ok := GetLanguage("nonexistent")
	if ok {
		t.Fatal("expected not found for nonexistent language")
	}
}

func TestGetLanguage_CaseInsensitive(t *testing.T) {
	EnsureBuiltinsRegistered()
	_, ok := GetLanguage("PYTHON")
	if !ok {
		t.Fatal("expected case-insensitive lookup to succeed")
	}
	_, ok = GetLanguage("  python  ")
	if !ok {
		t.Fatal("expected trimmed lookup to succeed")
	}
}

func TestListLanguages_ContainsBuiltins(t *testing.T) {
	EnsureBuiltinsRegistered()
	list := ListLanguages()
	expectedIDs := []string{
		"javascript", "typescript", "python", "bash", "c",
		"cpp", "csharp", "css", "go", "html", "java", "json",
		"markdown", "php", "rust", "sql", "yaml",
	}
	foundIDs := make(map[string]bool)
	for _, lang := range list {
		foundIDs[lang.ID()] = true
	}
	for _, id := range expectedIDs {
		if !foundIDs[id] {
			t.Errorf("expected language %q not found in list", id)
		}
	}
}

func TestListLanguages_NoDuplicates(t *testing.T) {
	EnsureBuiltinsRegistered()
	list := ListLanguages()
	seen := make(map[string]bool)
	for _, lang := range list {
		id := lang.ID()
		if seen[id] {
			t.Errorf("duplicate language ID: %q", id)
		}
		seen[id] = true
	}
}

func TestTokenize_Success(t *testing.T) {
	EnsureBuiltinsRegistered()
	rows, err := Tokenize("const x = 1;", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("expected at least 1 row")
	}
	if len(rows[0]) == 0 {
		t.Fatal("expected at least 1 token")
	}
}

func TestTokenize_UnknownLanguage(t *testing.T) {
	EnsureBuiltinsRegistered()
	_, err := Tokenize("hello", "unknown")
	if err == nil {
		t.Fatal("expected error for unknown language")
	}
}

func TestTokenize_EmptyCode(t *testing.T) {
	EnsureBuiltinsRegistered()
	rows, err := Tokenize("", "javascript")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("expected 0 rows for empty code, got %d", len(rows))
	}
}

func TestRegisteredAliases(t *testing.T) {
	EnsureBuiltinsRegistered()
	tests := []struct {
		alias string
		want  string
	}{
		{"js", "javascript"},
		{"ts", "typescript"},
		{"py", "python"},
		{"sh", "bash"},
		{"shell", "bash"},
		{"h", "c"},
		{"golang", "go"},
		{"rs", "rust"},
		{"md", "markdown"},
		{"yml", "yaml"},
		{"htm", "html"},
		{"cs", "csharp"},
		{"phtml", "php"},
		{"jav", "java"},
		{"c++", "cpp"},
	}
	for _, tt := range tests {
		lang, ok := GetLanguage(tt.alias)
		if !ok {
			t.Errorf("alias %q should resolve to a language", tt.alias)
			continue
		}
		if lang.ID() != tt.want {
			t.Errorf("alias %q resolved to %q, want %q", tt.alias, lang.ID(), tt.want)
		}
	}
}

// TestRegisterBuiltins_Idempotent 直接重复调用 RegisterBuiltins 不应 panic（H1）。
func TestRegisterBuiltins_Idempotent(t *testing.T) {
	core.ClearRegistry()
	RegisterBuiltins()
	RegisterBuiltins()
	for _, lang := range builtinLanguages {
		if _, ok := core.GetLanguage(lang.ID()); !ok {
			t.Errorf("language %q missing after double RegisterBuiltins", lang.ID())
		}
	}
}

// TestEnsureBuiltinsRegistered_PartialInit 仅注册首项后 Ensure 须补齐其余语言（H4）。
func TestEnsureBuiltinsRegistered_PartialInit(t *testing.T) {
	core.ClearRegistry()
	if err := core.RegisterLanguage(builtinLanguages[0]); err != nil {
		t.Fatalf("register first builtin: %v", err)
	}
	EnsureBuiltinsRegistered()
	for _, lang := range builtinLanguages {
		if _, ok := core.GetLanguage(lang.ID()); !ok {
			t.Errorf("language %q not backfilled after Ensure", lang.ID())
		}
	}
}

// TestEnsureBuiltinsRegistered_ConcurrentFirst 清空后并发首次 Ensure 不应 panic 且全部注册（H1）。
func TestEnsureBuiltinsRegistered_ConcurrentFirst(t *testing.T) {
	core.ClearRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("EnsureBuiltinsRegistered panicked: %v", r)
				}
			}()
			EnsureBuiltinsRegistered()
		}()
	}
	wg.Wait()
	for _, lang := range builtinLanguages {
		if _, ok := core.GetLanguage(lang.ID()); !ok {
			t.Errorf("language %q missing after concurrent Ensure", lang.ID())
		}
	}
}

// TestEnsureBuiltinsRegistered_ConcurrentRead 并发注册期间读取各语言不应见半初始化（H4）。
func TestEnsureBuiltinsRegistered_ConcurrentRead(t *testing.T) {
	core.ClearRegistry()
	langs := []string{"javascript", "python", "rust", "yaml", "cpp"}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("panic during concurrent read: %v", r)
				}
			}()
			EnsureBuiltinsRegistered()
			if _, err := Tokenize("const x = 1;", langs[n%len(langs)]); err != nil {
				t.Errorf("tokenize %s: %v", langs[n%len(langs)], err)
			}
		}(i)
	}
	wg.Wait()
}

// TestEnsureBuiltinsRegistered_PartialCustomPreemption 仅预注册占用 javascript 的自定义适配器后，
// Ensure 不覆盖自定义、不 panic，且补齐其余空闲内置（I1）。
func TestEnsureBuiltinsRegistered_PartialCustomPreemption(t *testing.T) {
	core.ClearRegistry()
	t.Cleanup(func() { core.ClearRegistry(); RegisterBuiltins() })
	custom := core.NewSimpleAdapter("javascript", nil, func(code string) core.TokenStream { return nil })
	if err := core.RegisterLanguage(custom); err != nil {
		t.Fatalf("register custom: %v", err)
	}
	EnsureBuiltinsRegistered()
	got, ok := core.GetLanguage("javascript")
	if !ok || got != custom {
		t.Error("custom javascript should be preserved, not overwritten by builtin")
	}
	if _, ok := core.GetLanguage("python"); !ok {
		t.Error("python should be backfilled despite javascript preemption")
	}
	// 自定义未定义别名，js 不可用属尊重自定义的预期结果
	if _, ok := core.GetLanguage("js"); ok {
		t.Error("js alias should not be fabricated for a custom adapter without aliases")
	}
}

// TestEnsureBuiltinsRegistered_AllIDsCustomNoAliases 全部内置 ID 被无别名自定义适配器占用时，
// Ensure 不 panic、不覆盖，别名保持缺失（I1 边界，文档化预期行为）。
func TestEnsureBuiltinsRegistered_AllIDsCustomNoAliases(t *testing.T) {
	core.ClearRegistry()
	t.Cleanup(func() { core.ClearRegistry(); RegisterBuiltins() })
	customs := make(map[string]core.LanguageAdapter)
	for _, lang := range builtinLanguages {
		c := core.NewSimpleAdapter(lang.ID(), nil, func(code string) core.TokenStream { return nil })
		if err := core.RegisterLanguage(c); err != nil {
			t.Fatalf("register custom %s: %v", lang.ID(), err)
		}
		customs[lang.ID()] = c
	}
	EnsureBuiltinsRegistered()
	for _, lang := range builtinLanguages {
		got, ok := core.GetLanguage(lang.ID())
		if !ok || got != customs[lang.ID()] {
			t.Errorf("custom %s should be preserved", lang.ID())
		}
	}
	if _, ok := core.GetLanguage("js"); ok {
		t.Error("js alias should remain absent (custom adapters define no aliases)")
	}
}
