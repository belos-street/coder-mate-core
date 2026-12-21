package sql

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSimpleAdapter("sql", []string{"postgresql", "pgsql"}, func(code string) core.TokenStream {
	return core.Parse(code, &spec)
})
