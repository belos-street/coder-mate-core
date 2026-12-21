package language

import (
	"fmt"

	"github.com/belos-street/coder-mate-core/core"
	"github.com/belos-street/coder-mate-core/language/bash"
	"github.com/belos-street/coder-mate-core/language/c"
	"github.com/belos-street/coder-mate-core/language/cpp"
	"github.com/belos-street/coder-mate-core/language/csharp"
	"github.com/belos-street/coder-mate-core/language/css"
	"github.com/belos-street/coder-mate-core/language/gorule"
	"github.com/belos-street/coder-mate-core/language/html"
	"github.com/belos-street/coder-mate-core/language/java"
	"github.com/belos-street/coder-mate-core/language/javascript"
	"github.com/belos-street/coder-mate-core/language/json"
	"github.com/belos-street/coder-mate-core/language/markdown"
	"github.com/belos-street/coder-mate-core/language/php"
	"github.com/belos-street/coder-mate-core/language/python"
	"github.com/belos-street/coder-mate-core/language/rust"
	"github.com/belos-street/coder-mate-core/language/sql"
	"github.com/belos-street/coder-mate-core/language/typescript"
	"github.com/belos-street/coder-mate-core/language/yaml"
)

var builtinLanguages = []core.LanguageAdapter{
	javascript.Language,
	typescript.Language,
	python.Language,
	bash.Language,
	c.Language,
	cpp.Language,
	csharp.Language,
	css.Language,
	gorule.Language,
	html.Language,
	java.Language,
	json.Language,
	markdown.Language,
	php.Language,
	rust.Language,
	sql.Language,
	yaml.Language,
}

func RegisterBuiltins() {
	if err := core.RegisterLanguages(builtinLanguages); err != nil {
		panic(fmt.Sprintf("language: register built-ins: %v", err))
	}
}
