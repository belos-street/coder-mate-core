package language

import (
	"sync"

	"github.com/belos-street/coder-mate-core/core"
)

// builtinsMu 串行化「完整性检查 + 补齐注册」，保证并发首次调用时其他 Ensure 调用方
// 不会看到半初始化状态，也不会因 check-then-act 竞态重复触发注册。
var builtinsMu sync.Mutex

// EnsureBuiltinsRegistered 幂等补齐内置语言：按实例身份与别名核对完整性（而非仅 canonical ID），
// 仅注册尚未被占用的内置，尊重调用方预注册的自定义适配器（不覆盖、不 panic）；注册表被
// ClearRegistry 清空（如测试场景）后再次调用会自动重建。检查与注册在同一临界区内完成，并发调用安全。
// 若某内置 ID 已被不同实现的自定义适配器占用，该内置（含其别名）不会被补齐——此为尊重自定义的预期行为。
func EnsureBuiltinsRegistered() {
	builtinsMu.Lock()
	defer builtinsMu.Unlock()
	if builtinsComplete() {
		return
	}
	core.RegisterLanguagesAbsent(builtinLanguages)
}

// builtinsComplete 报告全部内置语言是否均已按实例身份与别名注册（须在 builtinsMu 临界区内调用）。
func builtinsComplete() bool {
	for _, lang := range builtinLanguages {
		if !core.IsLanguageRegistered(lang) {
			return false
		}
	}
	return true
}

func GetLanguage(id string) (core.LanguageAdapter, bool) {
	EnsureBuiltinsRegistered()
	return core.GetLanguage(id)
}

func ListLanguages() []core.LanguageAdapter {
	EnsureBuiltinsRegistered()
	return core.ListLanguages()
}

func Tokenize(code, langID string) (core.TokenStream, error) {
	EnsureBuiltinsRegistered()
	return core.Tokenize(code, langID)
}

// ResetBuiltins 清空语言注册表，供测试重建场景使用。
func ResetBuiltins() {
	core.ClearRegistry()
}
