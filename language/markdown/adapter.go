package markdown

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSpecAdapter("markdown", []string{"md"}, &spec)
