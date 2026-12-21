package markdown

import "github.com/belos-street/coder-mate-core/core"

var spec = core.TokenizerSpec{
	InitialState:  GrammarStateGlobal,
	Rules:         grammarRules,
	FallbackScope: ScopeDefault,
}
