package csharp

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSimpleAdapter("csharp", []string{"cs", "c#"}, func(code string) core.TokenStream {
	return core.Parse(code, &spec)
})
