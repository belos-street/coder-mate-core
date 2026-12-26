package yaml

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSpecAdapter("yaml", []string{"yml"}, &spec)
