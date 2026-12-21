package gorule

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSimpleAdapter("go", []string{"golang"}, func(code string) core.TokenStream {
	return core.Parse(code, &spec)
})
