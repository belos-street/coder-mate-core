package core

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
)

type LanguageAdapter interface {
	ID() string
	Aliases() []string
	Parse(code string) TokenStream
}

// StatefulLanguageAdapter 是可选接口：支持从给定解析上下文继续分词，
// 供分块/按需分词跨段保留 FSM 状态（多行注释、字符串等）。
type StatefulLanguageAdapter interface {
	ParseFromState(code string, ctx ParserContext) (TokenStream, ParserContext)
}

var (
	registryMu       sync.RWMutex
	languageRegistry = make(map[string]LanguageAdapter)
)

func normalizeID(id string) string {
	return strings.TrimSpace(strings.ToLower(id))
}

func ensureValidID(id string) (string, error) {
	normalized := normalizeID(id)
	if normalized == "" {
		return "", fmt.Errorf("language id cannot be empty")
	}
	return normalized, nil
}

func RegisterLanguage(lang LanguageAdapter) error {
	return RegisterLanguages([]LanguageAdapter{lang})
}

// RegisterLanguages 原子注册一组语言适配器：全部校验通过才整体写入，任一冲突则全部不写入，
// 调用方不会看到半初始化状态。同一适配器实例重复注册幂等放行；同 ID/别名的不同实现仍拒绝
// （不会静默覆盖）。
func RegisterLanguages(langs []LanguageAdapter) error {
	type entry struct {
		lang LanguageAdapter
		keys []string
	}
	entries := make([]entry, 0, len(langs))
	for _, lang := range langs {
		if isNilAdapter(lang) {
			return fmt.Errorf("language cannot be nil")
		}
		canonicalID, err := ensureValidID(lang.ID())
		if err != nil {
			return err
		}
		keys := []string{canonicalID}
		for _, alias := range lang.Aliases() {
			aliasID, err := ensureValidID(alias)
			if err != nil {
				return err
			}
			keys = append(keys, aliasID)
		}
		entries = append(entries, entry{lang: lang, keys: keys})
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	// 冲突检查同时对照已注册表与批内彼此，避免批内同 ID 不同实现互相覆盖
	seen := make(map[string]LanguageAdapter)
	for _, e := range entries {
		for _, key := range e.keys {
			if existing, ok := languageRegistry[key]; ok && !sameAdapter(existing, e.lang) {
				return fmt.Errorf("language id or alias %q is already registered", key)
			}
			if prev, ok := seen[key]; ok && !sameAdapter(prev, e.lang) {
				return fmt.Errorf("language id or alias %q is already registered", key)
			}
			seen[key] = e.lang
		}
	}

	for _, e := range entries {
		for _, key := range e.keys {
			languageRegistry[key] = e.lang
		}
	}

	return nil
}

// isNilAdapter 报告适配器是否为 nil 接口或 typed-nil（指针/接口等 nil 值）：
// 直接调用其方法会 panic，公共 API 边界须先拦截并返回错误（M2）。
func isNilAdapter(lang LanguageAdapter) bool {
	if lang == nil {
		return true
	}
	v := reflect.ValueOf(lang)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return v.IsNil()
	default:
		return false
	}
}

// sameAdapter 判断两个适配器是否为同一实例：可比较类型（如指针适配器）按接口相等性
// （指针同一性）判断；含 func/slice 等不可比较字段的值类型无法证明同一，保守视为不同。
// 不用 reflect.DeepEqual——其对非 nil func 字段恒为 false，会误拒同一适配器的幂等重注册。
func sameAdapter(a, b LanguageAdapter) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta := reflect.TypeOf(a)
	if ta != reflect.TypeOf(b) || !ta.Comparable() {
		return false
	}
	return a == b
}

// IsLanguageRegistered 报告指定适配器实例是否已按其 canonical ID 与全部别名注册
// （按实例同一性判断，而非仅 ID 存在）。用于内置完整性检查：同 ID 但不同实现或缺别名
// 的自定义适配器不算「内置已就绪」。
func IsLanguageRegistered(lang LanguageAdapter) bool {
	canonicalID, err := ensureValidID(lang.ID())
	if err != nil {
		return false
	}
	registryMu.RLock()
	defer registryMu.RUnlock()
	if existing, ok := languageRegistry[canonicalID]; !ok || !sameAdapter(existing, lang) {
		return false
	}
	for _, alias := range lang.Aliases() {
		aliasID, err := ensureValidID(alias)
		if err != nil {
			return false
		}
		if existing, ok := languageRegistry[aliasID]; !ok || !sameAdapter(existing, lang) {
			return false
		}
	}
	return true
}

// RegisterLanguagesAbsent 尽力注册一组适配器，尊重既有注册：canonical ID 或别名已被
// 不同实现占用的适配器整体跳过（不覆盖、不报错），其余适配器在同一临界区内原子写入；
// 同一实例已注册时幂等。用于内置自动注册等需容忍调用方预注册自定义适配器的场景。
func RegisterLanguagesAbsent(langs []LanguageAdapter) {
	type entry struct {
		lang LanguageAdapter
		keys []string
	}
	entries := make([]entry, 0, len(langs))
	for _, lang := range langs {
		if isNilAdapter(lang) {
			continue
		}
		canonicalID, err := ensureValidID(lang.ID())
		if err != nil {
			continue
		}
		keys := []string{canonicalID}
		valid := true
		for _, alias := range lang.Aliases() {
			aliasID, err := ensureValidID(alias)
			if err != nil {
				valid = false
				break
			}
			keys = append(keys, aliasID)
		}
		if valid {
			entries = append(entries, entry{lang: lang, keys: keys})
		}
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	seen := make(map[string]LanguageAdapter)
	accepted := make([]entry, 0, len(entries))
	for _, e := range entries {
		conflict := false
		for _, key := range e.keys {
			if existing, ok := languageRegistry[key]; ok && !sameAdapter(existing, e.lang) {
				conflict = true
				break
			}
			if prev, ok := seen[key]; ok && !sameAdapter(prev, e.lang) {
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		for _, key := range e.keys {
			seen[key] = e.lang
		}
		accepted = append(accepted, e)
	}

	for _, e := range accepted {
		for _, key := range e.keys {
			languageRegistry[key] = e.lang
		}
	}
}

func GetLanguage(id string) (LanguageAdapter, bool) {
	normalized, err := ensureValidID(id)
	if err != nil {
		return nil, false
	}

	registryMu.RLock()
	defer registryMu.RUnlock()
	lang, ok := languageRegistry[normalized]
	return lang, ok
}

func ListLanguages() []LanguageAdapter {
	registryMu.RLock()
	defer registryMu.RUnlock()

	seen := make(map[string]bool)
	var languages []LanguageAdapter

	for _, lang := range languageRegistry {
		key := normalizeID(lang.ID())
		if seen[key] {
			continue
		}
		seen[key] = true
		languages = append(languages, lang)
	}

	// 按 ID 排序，保证返回顺序确定（Go map 遍历顺序随机）
	sort.Slice(languages, func(i, j int) bool {
		return languages[i].ID() < languages[j].ID()
	})

	return languages
}

func Tokenize(code, langID string) (TokenStream, error) {
	if langID == "" {
		return nil, fmt.Errorf("language id cannot be empty")
	}
	lang, ok := GetLanguage(langID)
	if !ok {
		return nil, fmt.Errorf("language %q is not registered", normalizeID(langID))
	}
	return lang.Parse(code), nil
}

// TokenizeFromState 从给定解析上下文继续分词，返回 token 流与结束上下文。
// 语言适配器需实现 StatefulLanguageAdapter（内置语言均通过 NewSpecAdapter 支持）。
func TokenizeFromState(code, langID string, ctx ParserContext) (TokenStream, ParserContext, error) {
	if langID == "" {
		return nil, ParserContext{}, fmt.Errorf("language id cannot be empty")
	}
	lang, ok := GetLanguage(langID)
	if !ok {
		return nil, ParserContext{}, fmt.Errorf("language %q is not registered", normalizeID(langID))
	}
	stateful, ok := lang.(StatefulLanguageAdapter)
	if !ok {
		return nil, ParserContext{}, fmt.Errorf("language %q does not support stateful tokenization", normalizeID(langID))
	}
	rows, next := stateful.ParseFromState(code, ctx)
	return rows, next, nil
}

func ClearRegistry() {
	registryMu.Lock()
	defer registryMu.Unlock()
	languageRegistry = make(map[string]LanguageAdapter)
}

// simpleAdapter 由构造函数注入解析逻辑的默认适配器实现
type simpleAdapter struct {
	id      string
	aliases []string
	parse   func(code string) TokenStream
}

func (a simpleAdapter) ID() string                    { return a.id }
func (a simpleAdapter) Aliases() []string             { return a.aliases }
func (a simpleAdapter) Parse(code string) TokenStream { return a.parse(code) }

// NewSimpleAdapter 构造仅由 id/别名/解析函数构成的语言适配器，
// 供各语言包复用，消除同骨架 adapter 样板。返回指针以便注册表按实例同一性幂等去重
// （值类型含 func 字段不可比较，无法可靠判重）。
func NewSimpleAdapter(id string, aliases []string, parse func(code string) TokenStream) LanguageAdapter {
	return &simpleAdapter{id: id, aliases: aliases, parse: parse}
}

// specAdapter 由 TokenizerSpec 驱动的适配器，同时支持整段与跨段状态分词。
type specAdapter struct {
	id      string
	aliases []string
	spec    *TokenizerSpec
}

func (a *specAdapter) ID() string                    { return a.id }
func (a *specAdapter) Aliases() []string             { return a.aliases }
func (a *specAdapter) Parse(code string) TokenStream { return Parse(code, a.spec) }
func (a *specAdapter) ParseFromState(code string, ctx ParserContext) (TokenStream, ParserContext) {
	return ParseFromState(code, a.spec, ctx)
}

// NewSpecAdapter 构造由 TokenizerSpec 驱动的内置语言适配器：
// 除 LanguageAdapter 外还实现 StatefulLanguageAdapter，供分块分词跨段保留 FSM 状态。
// 返回指针以便注册表按实例同一性幂等去重。
func NewSpecAdapter(id string, aliases []string, spec *TokenizerSpec) LanguageAdapter {
	return &specAdapter{id: id, aliases: aliases, spec: spec}
}
