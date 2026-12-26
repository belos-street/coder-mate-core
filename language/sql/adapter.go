package sql

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSpecAdapter("sql", []string{"postgresql", "pgsql"}, &spec)
