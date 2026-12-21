package python

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSimpleAdapter("python", []string{"py"}, func(code string) core.TokenStream {
	return core.Parse(code, &spec)
})
