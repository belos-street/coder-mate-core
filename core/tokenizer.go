package core

import (
	"errors"
	"strings"
	"unicode/utf8"
)

func NewParserContext(initialState string) *ParserContext {
	return &ParserContext{
		StateStack: []string{initialState},
		Line:       1,
		Col:        1,
	}
}

func PushState(ctx *ParserContext, state string) *ParserContext {
	newCtx := *ctx
	newStack := make([]string, len(ctx.StateStack))
	copy(newStack, ctx.StateStack)
	newStack = append(newStack, state)
	newCtx.StateStack = newStack
	return &newCtx
}

func PopState(ctx *ParserContext) (*ParserContext, error) {
	if len(ctx.StateStack) <= 1 {
		return nil, errors.New("cannot pop the last state from stack")
	}
	newCtx := *ctx
	newStack := make([]string, len(ctx.StateStack)-1)
	copy(newStack, ctx.StateStack[:len(ctx.StateStack)-1])
	newCtx.StateStack = newStack
	return &newCtx, nil
}

// stateParamSep 分隔状态名与动态参数（仅内部编码，CurrentState 只暴露状态名）。
const stateParamSep = "\x00"

func splitStateParam(state string) (base, param string) {
	base, param, _ = strings.Cut(state, stateParamSep)
	return base, param
}

func CurrentState(ctx *ParserContext) string {
	base, _ := splitStateParam(ctx.StateStack[len(ctx.StateStack)-1])
	return base
}

func SplitTokenByLineBreak(text, tokenScope, fallbackScope string, startLine, startCol int) []Token {
	var tokens []Token
	remaining := text
	currentLine := startLine
	currentCol := startCol

	for len(remaining) > 0 {
		lineBreakIndex := strings.IndexByte(remaining, '\n')

		if lineBreakIndex == -1 {
			tokens = append(tokens, Token{
				Text:  remaining,
				Scope: tokenScope,
				Line:  currentLine,
				Col:   [2]int{currentCol, currentCol + len(remaining) - 1},
				Style: TokenStyle{},
			})
			break
		}

		isCRLF := lineBreakIndex > 0 && remaining[lineBreakIndex-1] == '\r'
		var lineBreakChar string
		if isCRLF {
			lineBreakChar = remaining[lineBreakIndex-1 : lineBreakIndex+1]
		} else {
			lineBreakChar = remaining[lineBreakIndex : lineBreakIndex+1]
		}

		var beforeLineBreak string
		if isCRLF {
			beforeLineBreak = remaining[:lineBreakIndex-1]
		} else {
			beforeLineBreak = remaining[:lineBreakIndex]
		}

		if beforeLineBreak != "" {
			beforeToken := Token{
				Text:  beforeLineBreak,
				Scope: tokenScope,
				Line:  currentLine,
				Col:   [2]int{currentCol, currentCol + len(beforeLineBreak) - 1},
				Style: TokenStyle{},
			}
			tokens = append(tokens, beforeToken)
			currentCol = beforeToken.Col[1] + 1
		}

		tokens = append(tokens, Token{
			Text:  lineBreakChar,
			Scope: fallbackScope,
			Line:  currentLine,
			Col:   [2]int{currentCol, currentCol + len(lineBreakChar) - 1},
			Style: TokenStyle{},
		})

		currentLine++
		currentCol = 1

		var sliceStart int
		if isCRLF {
			sliceStart = lineBreakIndex - 1
		} else {
			sliceStart = lineBreakIndex
		}
		remaining = remaining[sliceStart+len(lineBreakChar):]
	}

	return tokens
}

// matchRule 在当前状态规则中查找首个匹配，返回命中的规则与匹配文本。
// 动态状态编码中的参数会传给 DynamicMatch 规则，正则规则忽略它。
func matchRule(code string, ctx *ParserContext, spec *TokenizerSpec) (*GrammarRule, string) {
	baseState, param := splitStateParam(ctx.StateStack[len(ctx.StateStack)-1])
	rules, ok := spec.Rules[baseState]
	if !ok {
		return nil, ""
	}
	for i := range rules {
		rule := &rules[i]
		if rule.DynamicMatch != nil {
			if n := rule.DynamicMatch(code, param); n > 0 {
				return rule, code[:n]
			}
			continue
		}
		if rule.Regex == nil {
			continue
		}
		match := rule.Regex.FindStringIndex(code)
		if match == nil || match[0] != 0 {
			continue
		}
		return rule, code[:match[1]]
	}
	return nil, ""
}

// rulePushState 返回规则命中后要压栈的状态名（含动态参数的内部编码）。
func rulePushState(rule *GrammarRule, matchedText string) string {
	state := rule.PushState
	if rule.PushStateParam && rule.Regex != nil {
		if sub := rule.Regex.FindStringSubmatch(matchedText); len(sub) > 1 && sub[1] != "" {
			state += stateParamSep + sub[1]
		}
	}
	return state
}

func MatchToken(code string, ctx *ParserContext, spec *TokenizerSpec) (*Token, *ParserContext) {
	if len(code) == 0 {
		return nil, ctx
	}

	rule, matchedText := matchRule(code, ctx, spec)
	if rule == nil {
		return matchFallbackToken(code, ctx, spec)
	}

	token := Token{
		Text:  matchedText,
		Scope: rule.Scope,
		Line:  ctx.Line,
		Col:   [2]int{ctx.Col, ctx.Col + len(matchedText) - 1},
		Style: TokenStyle{},
	}

	newCtx := *ctx
	if rule.PushState != "" {
		newCtx = *PushState(&newCtx, rulePushState(rule, matchedText))
	}
	if rule.PopState {
		// 与 TS 版对齐：栈底 pop 静默忽略（PopState 返回错误时不回退）
		if popped, err := PopState(&newCtx); err == nil {
			newCtx = *popped
		}
	}
	newCtx.Col = token.Col[1] + 1

	return &token, &newCtx
}

// matchFallbackToken 当前状态无规则命中时的兜底：按单个 rune 消费，
// 保证多字节字符（CJK、emoji 等）不会被按字节切碎。code 须非空。
// Text 取原始字节切片（code[:size]）：非法 UTF-8 字节按原字节保留，
// 保证**分词层**无损；HTML 渲染层（escapeHtml）按 rune 解码，会把非法
// UTF-8 字节归一化为 U+FFFD，无损保证止于 token 流。
func matchFallbackToken(code string, ctx *ParserContext, spec *TokenizerSpec) (*Token, *ParserContext) {
	newCtx := *ctx
	newCtx.StateStack = newStateStack(ctx.StateStack)
	token := fallbackTokenInPlace(code, &newCtx, spec)
	return &token, &newCtx
}

// fallbackTokenInPlace 与 matchFallbackToken 语义一致，但原地推进 ctx 的列号
// （仅限 Parse 这类独占 ctx 的调用方）。
func fallbackTokenInPlace(code string, ctx *ParserContext, spec *TokenizerSpec) Token {
	_, size := utf8.DecodeRuneInString(code)
	token := Token{
		Text:  code[:size],
		Scope: spec.FallbackScope,
		Line:  ctx.Line,
		Col:   [2]int{ctx.Col, ctx.Col + size - 1},
		Style: TokenStyle{},
	}
	ctx.Col += size
	return token
}

func newStateStack(original []string) []string {
	s := make([]string, len(original))
	copy(s, original)
	return s
}

// normalizeParserContext 归一化外部传入的解析上下文：空状态栈回退初始状态，
// 非正行列归一为 1，并复制状态栈保证解析过程不修改调用方切片。
func normalizeParserContext(ctx ParserContext, spec *TokenizerSpec) ParserContext {
	stateStack := ctx.StateStack
	if len(stateStack) == 0 {
		stateStack = []string{spec.InitialState}
	}
	line := ctx.Line
	if line <= 0 {
		line = 1
	}
	col := ctx.Col
	if col <= 0 {
		col = 1
	}
	// 预留扩容空间，解析过程原地 push/pop 避免每个 token 拷贝整栈
	owned := make([]string, len(stateStack), len(stateStack)+4)
	copy(owned, stateStack)
	return ParserContext{StateStack: owned, Line: line, Col: col}
}

func cloneParserContext(ctx ParserContext) ParserContext {
	return ParserContext{
		StateStack: newStateStack(ctx.StateStack),
		Line:       ctx.Line,
		Col:        ctx.Col,
	}
}

// ParseFromState 从给定解析上下文（状态栈与行列）继续分词，返回本段 token 流与结束上下文。
// 用于分块/按需分词：把上一段的结束上下文传给下一段即可保持跨行 FSM 状态（多行注释、字符串等）。
// 返回的上下文状态栈是独立切片，可安全跨段传递；输入 ctx 不会被修改。
func ParseFromState(code string, spec *TokenizerSpec, ctx ParserContext) (TokenStream, ParserContext) {
	work := normalizeParserContext(ctx, spec)
	if len(code) == 0 {
		return nil, cloneParserContext(work)
	}
	var rows TokenStream
	var currentRowTokens []Token
	remainingCode := code

	for len(remainingCode) > 0 {
		// 行首换行按字节判断（\n 或 \r\n），避免每轮正则匹配
		lineBreakLen := 0
		if remainingCode[0] == '\n' {
			lineBreakLen = 1
		} else if remainingCode[0] == '\r' && len(remainingCode) > 1 && remainingCode[1] == '\n' {
			lineBreakLen = 2
		}
		if lineBreakLen > 0 {
			lineBreakText := remainingCode[:lineBreakLen]
			currentRowTokens = append(currentRowTokens, Token{
				Text:  lineBreakText,
				Scope: spec.FallbackScope,
				Line:  work.Line,
				Col:   [2]int{work.Col, work.Col + lineBreakLen - 1},
				Style: TokenStyle{},
			})

			rows = append(rows, currentRowTokens)
			currentRowTokens = []Token{}
			work.Line++
			work.Col = 1

			remainingCode = remainingCode[lineBreakLen:]
			continue
		}

		rule, matchedText := matchRule(remainingCode, &work, spec)
		var token Token
		if rule == nil || len(matchedText) == 0 {
			// 无命中或零宽匹配防护：按 1 rune 兜底消费
			token = fallbackTokenInPlace(remainingCode, &work, spec)
		} else {
			token = Token{
				Text:  matchedText,
				Scope: rule.Scope,
				Line:  work.Line,
				Col:   [2]int{work.Col, work.Col + len(matchedText) - 1},
				Style: TokenStyle{},
			}
			if rule.PushState != "" {
				work.StateStack = append(work.StateStack, rulePushState(rule, matchedText))
			}
			if rule.PopState && len(work.StateStack) > 1 {
				// 与 TS 版对齐：栈底 pop 静默忽略
				work.StateStack = work.StateStack[:len(work.StateStack)-1]
			}
			work.Col = token.Col[1] + 1
		}

		if strings.Contains(token.Text, "\n") {
			splitTokens := SplitTokenByLineBreak(
				token.Text,
				token.Scope,
				spec.FallbackScope,
				token.Line,
				token.Col[0],
			)

			for _, splitToken := range splitTokens {
				currentRowTokens = append(currentRowTokens, splitToken)
				if strings.Contains(splitToken.Text, "\n") {
					rows = append(rows, currentRowTokens)
					currentRowTokens = []Token{}
					work.Line = splitToken.Line + 1
					work.Col = 1
				} else {
					work.Line = splitToken.Line
					work.Col = splitToken.Col[1] + 1
				}
			}
		} else {
			currentRowTokens = append(currentRowTokens, token)
		}

		remainingCode = remainingCode[len(token.Text):]
	}

	if len(currentRowTokens) > 0 {
		rows = append(rows, currentRowTokens)
	}

	return rows, cloneParserContext(work)
}

func Parse(code string, spec *TokenizerSpec) TokenStream {
	if len(code) == 0 {
		return nil
	}
	rows, _ := ParseFromState(code, spec, *NewParserContext(spec.InitialState))
	return rows
}
