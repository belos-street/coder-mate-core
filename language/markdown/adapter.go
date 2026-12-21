package markdown

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSimpleAdapter("markdown", []string{"md"}, func(code string) core.TokenStream {
	return core.Parse(code, &spec)
})
