package c

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSpecAdapter("c", []string{"h", "c89", "c99", "c11"}, &spec)
