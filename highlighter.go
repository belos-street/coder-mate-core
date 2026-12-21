package codematecore

import (
	"container/list"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/belos-street/coder-mate-core/core"
	"github.com/belos-street/coder-mate-core/language"
	"github.com/belos-street/coder-mate-core/theme"
)

const (
	// maxCacheEntries 缓存条目上限（与字节预算共同约束，LRU 逐出）
	maxCacheEntries = 1024
	// maxCacheableCodeLen 超长代码不入缓存：大文件重复高亮的缓存价值低，
	// 却占用大量内存
	maxCacheableCodeLen = 64 * 1024
	// maxCacheBytes 缓存代码字节预算：按 len(code) 记账，超限从 LRU 队尾逐出。
	// 注意这是代码字节预算而非精确堆上界——token/style map 会放大堆占用，
	// 阈值由 worst-case 内存 benchmark 校准（见 benchmark/）。
	maxCacheBytes = 4 * 1024 * 1024
)

// cachedEntry 只存未样式化的 baseRows：styledRows 读取时按当前主题惰性生成，
// 使主题切换无需重刷缓存、缓存内存约减半。baseRows 创建后不可变。
type cachedEntry struct {
	key       string
	baseRows  core.TokenStream
	codeBytes int
	elem      *list.Element
}

// themeState 绑定一个主题与其派生样式解析缓存。UpdateTheme 仅替换指针（O(1)），
// 旧 state 随读者释放被 GC，parsed 天然只保留当前主题派生项（有界）。
type themeState struct {
	theme  *theme.HighlightTheme
	mu     sync.RWMutex
	parsed map[string]core.TokenStyle
}

func newThemeState(t *theme.HighlightTheme) *themeState {
	return &themeState{theme: t, parsed: make(map[string]core.TokenStyle)}
}

type highlighter struct {
	// mu 保护 cache / lru / cacheBytes / current；defaultPreStyle 与
	// lineClassPrefix 构造后只读，无需加锁
	mu              sync.Mutex
	current         *themeState
	defaultPreStyle string
	lineClassPrefix string
	cache           map[string]*cachedEntry
	lru             *list.List
	cacheBytes      int
}

func normalizeLanguageID(lang string) (string, error) {
	normalized := strings.TrimSpace(strings.ToLower(lang))
	if normalized == "" {
		return "", fmt.Errorf(`option "lang" cannot be empty`)
	}
	return normalized, nil
}

func createCacheKey(langID, code string) string {
	return langID + "\x00" + code
}

// htmlEscapeChars 是 escapeHtml 需要转义的字符集合（与下方 switch 保持一致）。
const htmlEscapeChars = "&<>\"'\t"

// escapeHtml 转义 HTML 文本。合法 UTF-8 且无需转义的文本原样返回（零分配）；
// 按 rune 遍历意味着非法 UTF-8 字节在 HTML 输出中会被归一化为 U+FFFD
// （分词层仍按原字节无损保留，无损保证止于 token 流）。
func escapeHtml(text string) string {
	if !strings.ContainsAny(text, htmlEscapeChars) && utf8.ValidString(text) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text) + 16)
	for _, r := range text {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		case '\t':
			b.WriteString("&#9;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// escapeHtmlAttr 转义 HTML 属性值：防止含引号的选项值（如 preStyle /
// lineClassPrefix）破出属性边界形成注入面。
func escapeHtmlAttr(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parseInlineStyle(styleText string) core.TokenStyle {
	style := make(core.TokenStyle)
	declarations := strings.Split(styleText, ";")

	for _, declaration := range declarations {
		trimmed := strings.TrimSpace(declaration)
		if trimmed == "" {
			continue
		}

		separatorIndex := strings.Index(trimmed, ":")
		if separatorIndex == -1 {
			continue
		}

		property := strings.TrimSpace(trimmed[:separatorIndex])
		value := strings.TrimSpace(trimmed[separatorIndex+1:])

		if property == "" || value == "" {
			continue
		}
		style[property] = value
	}

	return style
}

func stringifyInlineStyle(style core.TokenStyle) string {
	if len(style) == 0 {
		return ""
	}

	// 按 key 排序序列化，保证相同 style 的输出逐字节确定（Go map 遍历顺序随机）
	properties := make([]string, 0, len(style))
	for property := range style {
		properties = append(properties, property)
	}
	sort.Strings(properties)

	var b strings.Builder
	for _, property := range properties {
		// property/value 原样拼入 style="..." 会形成属性注入面（M1）：
		// 与 escapeHtmlAttr 对齐转义，浏览器解码后 CSS 语义不变
		b.WriteString(escapeHtmlAttr(property))
		b.WriteString(": ")
		b.WriteString(escapeHtmlAttr(style[property]))
		b.WriteString("; ")
	}
	result := b.String()
	if len(result) >= 2 {
		result = result[:len(result)-1]
	}
	return result
}

// styleFor 解析 scope 对应样式并拷贝为独立 map；parsed 经 RWMutex 保护（读多写少），
// 可在 h.mu 之外并发调用。
func (ts *themeState) styleFor(scope string) core.TokenStyle {
	styleText := theme.ResolveScopeStyle(scope, ts.theme)

	ts.mu.RLock()
	cached, ok := ts.parsed[styleText]
	ts.mu.RUnlock()
	if !ok {
		cached = parseInlineStyle(styleText)
		ts.mu.Lock()
		ts.parsed[styleText] = cached
		ts.mu.Unlock()
	}

	newStyle := make(core.TokenStyle, len(cached))
	for k, v := range cached {
		newStyle[k] = v
	}
	return newStyle
}

// applyThemeStyles 基于当前主题状态为 baseRows 生成全新样式化流（不修改 baseRows），
// 返回值与缓存无别名，调用方可安全持有/修改。
func applyThemeStyles(rows core.TokenStream, ts *themeState) core.TokenStream {
	result := make(core.TokenStream, len(rows))
	for i, rowTokens := range rows {
		result[i] = make([]core.Token, len(rowTokens))
		for j, token := range rowTokens {
			newToken := token
			newToken.Style = ts.styleFor(token.Scope)
			result[i][j] = newToken
		}
	}
	return result
}

func (h *highlighter) CodeToTokens(code, lang string) (core.TokenStream, error) {
	langID, err := normalizeLanguageID(lang)
	if err != nil {
		return nil, err
	}

	// 超长输入不入缓存：不建 key、不查/写缓存，直接解析 + 当前主题样式化
	if len(code) > maxCacheableCodeLen {
		baseRows, err := language.Tokenize(code, langID)
		if err != nil {
			return nil, err
		}
		h.mu.Lock()
		ts := h.current
		h.mu.Unlock()
		return applyThemeStyles(baseRows, ts), nil
	}

	cacheKey := createCacheKey(langID, code)

	h.mu.Lock()
	if entry, ok := h.cache[cacheKey]; ok {
		h.lru.MoveToFront(entry.elem)
		baseRows, ts := entry.baseRows, h.current
		h.mu.Unlock()
		return applyThemeStyles(baseRows, ts), nil
	}
	h.mu.Unlock()

	// 解析在锁外进行：并发未命中同一 key 时可能重复解析，但结果幂等
	baseRows, err := language.Tokenize(code, langID)
	if err != nil {
		return nil, err
	}

	h.mu.Lock()
	ts := h.current
	if entry, ok := h.cache[cacheKey]; ok {
		// 并发未命中已插入同 key：复用既有 baseRows，避免重复记账
		h.lru.MoveToFront(entry.elem)
		baseRows = entry.baseRows
	} else {
		h.evictLocked(len(code))
		entry := &cachedEntry{key: cacheKey, baseRows: baseRows, codeBytes: len(code)}
		entry.elem = h.lru.PushFront(entry)
		h.cache[cacheKey] = entry
		h.cacheBytes += len(code)
	}
	h.mu.Unlock()

	return applyThemeStyles(baseRows, ts), nil
}

// evictLocked 按字节预算与条目数从 LRU 队尾逐出（须持有 h.mu）。
func (h *highlighter) evictLocked(incoming int) {
	for h.cacheBytes+incoming > maxCacheBytes || len(h.cache) >= maxCacheEntries {
		back := h.lru.Back()
		if back == nil {
			break
		}
		entry := back.Value.(*cachedEntry)
		h.lru.Remove(back)
		delete(h.cache, entry.key)
		h.cacheBytes -= entry.codeBytes
	}
}

func (h *highlighter) CodeToHtml(code, lang string, opts ...HtmlOption) (string, error) {
	rows, err := h.CodeToTokens(code, lang)
	if err != nil {
		return "", err
	}

	o := &htmlOptions{}
	for _, opt := range opts {
		opt(o)
	}

	// current 可能被并发的 UpdateTheme 替换，先在锁内取主题快照
	h.mu.Lock()
	currentTheme := h.current.theme
	h.mu.Unlock()

	preStyle := h.defaultPreStyle
	if o.PreStyle != "" {
		preStyle = o.PreStyle
	} else if preStyle == "" && currentTheme != nil && currentTheme.PreStyle != "" {
		preStyle = currentTheme.PreStyle
	} else if preStyle == "" {
		preStyle = DefaultPreStyle
	}

	lineClassPrefix := h.lineClassPrefix
	if o.LineClassPrefix != "" {
		lineClassPrefix = o.LineClassPrefix
	} else if lineClassPrefix == "" {
		lineClassPrefix = DefaultLineClassPrefix
	}

	var rowsHtml strings.Builder
	for rowIndex, rowTokens := range rows {
		rowsHtml.WriteString(`<div class="code-line `)
		rowsHtml.WriteString(escapeHtmlAttr(lineClassPrefix))
		rowsHtml.WriteString(strconv.Itoa(rowIndex + 1))
		rowsHtml.WriteString(`">`)

		for _, token := range rowTokens {
			style := stringifyInlineStyle(token.Style)
			if style == "" {
				// 无样式 token 不输出空 span，减少 HTML 体积
				rowsHtml.WriteString(escapeHtml(token.Text))
				continue
			}
			rowsHtml.WriteString(`<span style="`)
			rowsHtml.WriteString(style)
			rowsHtml.WriteString(`">`)
			rowsHtml.WriteString(escapeHtml(token.Text))
			rowsHtml.WriteString(`</span>`)
		}

		rowsHtml.WriteString(`</div>`)
	}

	return `<pre style="` + escapeHtmlAttr(preStyle) + `"><code>` + rowsHtml.String() + `</code></pre>`, nil
}

func (h *highlighter) UpdateTheme(t any) error {
	newTheme, err := theme.ResolveTheme(t)
	if err != nil {
		return err
	}

	// 仅替换主题状态指针（O(1)）：缓存只存 baseRows，样式读取时惰性生成，
	// 无需锁内全量重刷；旧 themeState 随读者释放被 GC。
	h.mu.Lock()
	h.current = newThemeState(newTheme)
	h.mu.Unlock()

	return nil
}
