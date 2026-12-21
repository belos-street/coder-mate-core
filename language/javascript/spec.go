package javascript

import "github.com/belos-street/coder-mate-core/core"

var spec = core.TokenizerSpec{
	InitialState:  StateGlobal,
	Rules:         grammarRules,
	FallbackScope: ScopeDefault,
}
