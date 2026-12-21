package javascript

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSimpleAdapter("javascript", []string{"js"}, func(code string) core.TokenStream {
	return core.Parse(code, &spec)
})
