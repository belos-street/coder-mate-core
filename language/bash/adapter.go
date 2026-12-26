package bash

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSpecAdapter("bash", []string{"sh", "shell"}, &spec)
