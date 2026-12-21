package core

import "regexp"

type TokenStyle map[string]string

type Token struct {
	Text  string
	Scope string
	Line  int
	// Col 为 1 起始、双端闭合的列区间，按 UTF-8 字节偏移计（非 rune / UTF-16 计数），
	// 多字节字符按其字节数推进
	Col   [2]int
	Style TokenStyle
}

type GrammarRule struct {
	Regex     *regexp.Regexp
	Scope     string
	PushState string
	PopState  bool

	// PushStateParam 配合 Regex 与 PushState 使用：为 true 时取 Regex 的第 1 个捕获组
	// 作为参数，随 PushState 一起压栈（内部编码为 state + "\x00" + param），
	// 供该状态的 DynamicMatch 规则读取（如原始字符串的结束分隔符必须回指开始分隔符）。
	PushStateParam bool

	// DynamicMatch 可选：替代 Regex 的自定义匹配器，用于 RE2 无法表达的动态匹配。
	// param 为当前状态携带的参数（来自 PushStateParam）；返回匹配的字节数，0 表示不匹配。
	DynamicMatch func(code, param string) int
}

type ParserContext struct {
	StateStack []string
	Line       int
	Col        int
}

type TokenizerSpec struct {
	InitialState  string
	Rules         map[string][]GrammarRule
	FallbackScope string
}

type TokenStream [][]Token
