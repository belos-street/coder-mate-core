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
	registryMu sync.RWMutex
	// themeRegistry 存注册时的深拷贝快照，与调用方后续修改完全隔离
	themeRegistry = make(map[string]*HighlightTheme)
	// themeSources 记录注册时传入的原始指针，仅用于身份/幂等判重（不参与样式读取）
	themeSources = make(map[string]*HighlightTheme)
)

// cloneTheme 深拷贝主题：Styles 为可变 map，必须复制以隔离调用方后续修改，
// 保证注册表快照与已解析到 Highlighter 的主题不可变。
func cloneTheme(t *HighlightTheme) *HighlightTheme {
	if t == nil {
		return nil
	}
	clone := *t
	clone.Styles = make(ThemeStyleMap, len(t.Styles))
	for k, v := range t.Styles {
		clone.Styles[k] = v
	}
	return &clone
}

func normalizeThemeID(id string) string {
	return strings.TrimSpace(strings.ToLower(id))
}

func RegisterTheme(theme *HighlightTheme) error {
	return RegisterThemes([]*HighlightTheme{theme})
}

// RegisterThemes 原子注册一组主题：全部校验通过才整体写入，任一冲突则全部不写入，
// 调用方不会看到半初始化状态。同一主题指针重复注册为幂等空操作（不刷新已有快照）；
// 同 ID 的不同主题实例仍拒绝。注册表保存深拷贝快照，调用方后续修改原主题不影响已注册内容。
func RegisterThemes(themes []*HighlightTheme) error {
	ids := make([]string, len(themes))
	for i, theme := range themes {
		if theme == nil {
			return fmt.Errorf("theme cannot be nil")
		}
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
		if existing, ok := themeSources[id]; ok && existing != theme {
			return fmt.Errorf("theme %q is already registered", theme.ID)
		}
		if prev, ok := seen[id]; ok && prev != theme {
			return fmt.Errorf("theme %q is already registered", theme.ID)
		}
		seen[id] = theme
	}

	for i, theme := range themes {
		id := ids[i]
		if src, ok := themeSources[id]; ok && src == theme {
			// 幂等空操作：同一指针重复注册不得刷新既有快照
			continue
		}
		themeRegistry[id] = cloneTheme(theme)
		themeSources[id] = theme
	}
	return nil
}

// isThemeRegistered 报告指定主题指针是否已按其 ID 注册（源指针同一性，而非仅 ID 存在）。
func isThemeRegistered(t *HighlightTheme) bool {
	registryMu.RLock()
	defer registryMu.RUnlock()
	src, ok := themeSources[normalizeThemeID(t.ID)]
	return ok && src == t
}

// registerThemesAbsent 尽力注册一组主题，尊重既有注册：ID 已被不同主题实例占用的跳过
// （不覆盖、不报错），其余在同一临界区内原子写入；同一指针已注册时为幂等空操作。
func registerThemesAbsent(themes []*HighlightTheme) {
	type entry struct {
		t  *HighlightTheme
		id string
	}
	entries := make([]entry, 0, len(themes))
	for _, t := range themes {
		if t == nil {
			continue
		}
		if id := normalizeThemeID(t.ID); id != "" {
			entries = append(entries, entry{t: t, id: id})
		}
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	seen := make(map[string]*HighlightTheme)
	accepted := make([]entry, 0, len(entries))
	for _, e := range entries {
		if existing, ok := themeSources[e.id]; ok && existing != e.t {
			continue
		}
		if prev, ok := seen[e.id]; ok && prev != e.t {
			continue
		}
		seen[e.id] = e.t
		accepted = append(accepted, e)
	}

	for _, e := range accepted {
		if src, ok := themeSources[e.id]; ok && src == e.t {
			// 幂等空操作：不刷新既有快照
			continue
		}
		themeRegistry[e.id] = cloneTheme(e.t)
		themeSources[e.id] = e.t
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

	// 返回防御拷贝：调用方修改返回值不得影响注册表快照
	return cloneTheme(theme), nil
}

func ListThemes() []*HighlightTheme {
	registryMu.RLock()
	defer registryMu.RUnlock()

	themes := make([]*HighlightTheme, 0, len(themeRegistry))
	for _, theme := range themeRegistry {
		themes = append(themes, cloneTheme(theme))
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
		if v == nil {
			return nil, fmt.Errorf("theme cannot be nil")
		}
		// 返回深拷贝：Highlighter 不得持有调用方可变指针
		return cloneTheme(v), nil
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
	if t == nil {
		return ""
	}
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
	themeSources = make(map[string]*HighlightTheme)
}
