package php

import "github.com/belos-street/coder-mate-core/core"

var Language = core.NewSpecAdapter("php", []string{"phtml", "php8"}, &spec)
