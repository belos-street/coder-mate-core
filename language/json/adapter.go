package json

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSimpleAdapter("json", nil, func(code string) core.TokenStream {
	return core.Parse(code, &spec)
})
