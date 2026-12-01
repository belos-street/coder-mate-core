package theme

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

var DefaultThemeID = "dark-plus"

var themeAliasMap = map[string]string{
	"dark":   "dark-plus",
	"github": "github-light",
}

var (
	registryMu    sync.RWMutex
	themeRegistry = make(map[string]*HighlightTheme)
)

func normalizeThemeID(id string) string {
	return strings.TrimSpace(strings.ToLower(id))
}

func RegisterTheme(theme *HighlightTheme) error {
	return RegisterThemes([]*HighlightTheme{theme})
}

// RegisterThemes 原子注册一组主题：全部校验通过才整体写入，任一冲突则全部不写入，
// 调用方不会看到半初始化状态。同一主题指针重复注册幂等放行；同 ID 的不同主题实例仍拒绝。
func RegisterThemes(themes []*HighlightTheme) error {
	ids := make([]string, len(themes))
	for i, theme := range themes {
		normalizedID := normalizeThemeID(theme.ID)
		if normalizedID == "" {
			return fmt.Errorf("theme id cannot be empty")
		}
		ids[i] = normalizedID
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	seen := make(map[string]*HighlightTheme)
	for i, theme := range themes {
		id := ids[i]
		if existing, ok := themeRegistry[id]; ok && existing != theme {
			return fmt.Errorf("theme %q is already registered", theme.ID)
		}
		if prev, ok := seen[id]; ok && prev != theme {
			return fmt.Errorf("theme %q is already registered", theme.ID)
		}
		seen[id] = theme
	}

	for i, theme := range themes {
		themeRegistry[ids[i]] = theme
	}
	return nil
}

// isThemeRegistered 报告指定主题指针是否已按其 ID 注册（指针同一性，而非仅 ID 存在）。
func isThemeRegistered(t *HighlightTheme) bool {
	registryMu.RLock()
	defer registryMu.RUnlock()
	existing, ok := themeRegistry[normalizeThemeID(t.ID)]
	return ok && existing == t
}

// registerThemesAbsent 尽力注册一组主题，尊重既有注册：ID 已被不同主题实例占用的跳过
// （不覆盖、不报错），其余在同一临界区内原子写入；同一指针已注册时幂等。
func registerThemesAbsent(themes []*HighlightTheme) {
	type entry struct {
		t  *HighlightTheme
		id string
	}
	entries := make([]entry, 0, len(themes))
	for _, t := range themes {
		if id := normalizeThemeID(t.ID); id != "" {
			entries = append(entries, entry{t: t, id: id})
		}
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	seen := make(map[string]*HighlightTheme)
	accepted := make([]entry, 0, len(entries))
	for _, e := range entries {
		if existing, ok := themeRegistry[e.id]; ok && existing != e.t {
			continue
		}
		if prev, ok := seen[e.id]; ok && prev != e.t {
			continue
		}
		seen[e.id] = e.t
		accepted = append(accepted, e)
	}

	for _, e := range accepted {
		themeRegistry[e.id] = e.t
	}
}

func GetTheme(themeID string) (*HighlightTheme, error) {
	if themeID == "" {
		themeID = DefaultThemeID
	}

	// 先检查别名
	if resolvedID, ok := themeAliasMap[normalizeThemeID(themeID)]; ok {
		themeID = resolvedID
	}

	normalizedID := normalizeThemeID(themeID)
	if normalizedID == "" {
		return nil, fmt.Errorf("theme id cannot be empty")
	}

	registryMu.RLock()
	defer registryMu.RUnlock()
	theme, ok := themeRegistry[normalizedID]
	if !ok {
		return nil, fmt.Errorf("theme %q is not registered", normalizedID)
	}

	return theme, nil
}

func ListThemes() []*HighlightTheme {
	registryMu.RLock()
	defer registryMu.RUnlock()

	themes := make([]*HighlightTheme, 0, len(themeRegistry))
	for _, theme := range themeRegistry {
		themes = append(themes, theme)
	}

	// 按 ID 排序，保证返回顺序确定（Go map 遍历顺序随机）
	sort.Slice(themes, func(i, j int) bool {
		return themes[i].ID < themes[j].ID
	})

	return themes
}

func ResolveAlias(theme any) any {
	if s, ok := theme.(string); ok {
		normalized := normalizeThemeID(s)
		if resolved, ok := themeAliasMap[normalized]; ok {
			return resolved
		}
		return normalized
	}
	return theme
}

func ResolveTheme(theme any) (*HighlightTheme, error) {
	switch v := theme.(type) {
	case nil:
		return GetTheme("")
	case string:
		return GetTheme(v)
	case *HighlightTheme:
		return v, nil
	default:
		return nil, fmt.Errorf("invalid theme type: %T", theme)
	}
}

// ResolveThemeOrDefault 解析主题；未知主题名或无效类型时回退默认主题。
// 这是 NewHighlighter 的文档化行为：无效的主题配置不报错、不中断，
// 回退到 DefaultThemeID。调用前须已通过 EnsureBuiltinsRegistered 注册内置主题。
func ResolveThemeOrDefault(theme any) *HighlightTheme {
	if resolved, err := ResolveTheme(theme); err == nil && resolved != nil {
		return resolved
	}

	resolved, err := ResolveTheme(nil)
	if err != nil {
		panic(fmt.Sprintf("theme: default theme %q is not registered: %v", DefaultThemeID, err))
	}
	return resolved
}

// ResolveScopeStyle 查找 scope 对应的样式：
// 1) 精确匹配
// 2) 前缀回退（a.b.c -> a.b -> a）
// 3) defaultStyle
func ResolveScopeStyle(scope string, t *HighlightTheme) string {
	if style, ok := t.Styles[scope]; ok {
		return style
	}

	candidate := scope
	for strings.Contains(candidate, ".") {
		idx := strings.LastIndex(candidate, ".")
		candidate = candidate[:idx]
		if style, ok := t.Styles[candidate]; ok {
			return style
		}
	}

	if style, ok := t.Styles["default"]; ok {
		return style
	}
	return t.DefaultStyle
}

func ClearRegistry() {
	registryMu.Lock()
	defer registryMu.Unlock()
	themeRegistry = make(map[string]*HighlightTheme)
}
