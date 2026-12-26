package language

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/belos-street/coder-mate-core/core"
)

func tokenSignatures(rows core.TokenStream, lineCount int) [][]string {
	sigs := make([][]string, lineCount)
	for i, row := range rows {
		if i >= lineCount {
			continue
		}
		for _, tok := range row {
			if tok.Text == "\n" || tok.Text == "\r\n" {
				continue
			}
			sigs[i] = append(sigs[i], strconv.Itoa(tok.Line)+"|"+tok.Scope+"|"+tok.Text)
		}
	}
	return sigs
}

func chunkSamples() map[string]string {
	return map[string]string{
		"javascript": "const a = 1;\n/* block comment\n   line two\n*/\nconst tpl = `hello\n  world ${a}`;\nfunction f() {\n  return tpl;\n}",
		"typescript": "interface User {\n  id: number;\n}\n/* block\n   comment */\nconst t: User = { id: 1 };",
		"python":     "def f():\n    \"\"\"doc line 1\n    doc line 2\n    \"\"\"\n    s = '''multi\n    line'''\n    return 1",
		"bash":       "echo 'line one\nline two'\ncount=1\nif [ \"$count\" -gt 0 ]; then\n  echo ok\nfi",
		"c":          "#include <stdio.h>\n/* comment\n   line 2\n*/\nint main() {\n  return 0;\n}",
		"cpp":        "/* block\n*/\nconst char* s = R\"(raw line 1\nraw line 2)\";\nint x = 1;",
		"csharp":     "/* block\n*/\nvar s = @\"C:\\temp\";\nvar raw = \"\"\"\nraw line 1\nraw line 2\n\"\"\";\nint x = 1;",
		"css":        "/* comment\n   line 2\n*/\n.foo {\n  color: red;\n}",
		"go":         "/* block\n*/\nvar s = `raw\nstring`\nfunc main() {\n}",
		"html":       "<!-- comment\nline 2 -->\n<div class=\"a\">\n  hello\n</div>",
		"java":       "/* block\n*/\nclass A {\n  String s = \"x\";\n}",
		"json":       "{\n  \"a\": 1,\n  \"b\": [\n    true,\n    null\n  ]\n}",
		"markdown":   "# Title\n<!-- comment\nline 2 -->\n```go\nfunc main() {}\n```\nplain text",
		"php":        "<?php\n/* block\n*/\n$s = \"hello\";\nfunction f() {\n}",
		"rust":       "/* block\n*/\nlet s = r#\"raw line 1\nraw line 2\"#;\nfn main() {\n}",
		"sql":        "-- comment\n/* block\n   line 2\n*/\nSELECT \"col\", 'x' FROM t;",
		"yaml":       "key: value\nlist:\n  - one\n  - two\n# comment\nnested:\n  a: 1",
	}
}

func TestChunkedTokenizationMatchesFullParse(t *testing.T) {
	EnsureBuiltinsRegistered()
	samples := chunkSamples()
	langs := ListLanguages()
	if len(samples) != len(langs) {
		t.Fatalf("sample count %d != builtin language count %d", len(samples), len(langs))
	}

	for _, lang := range langs {
		langID := lang.ID()
		code, ok := samples[langID]
		if !ok {
			t.Fatalf("missing sample for language %q", langID)
		}
		lines := strings.Split(code, "\n")

		fullRows, fullState, err := core.TokenizeFromState(code, langID, core.ParserContext{Line: 1, Col: 1})
		if err != nil {
			t.Fatalf("%s: full tokenize error: %v", langID, err)
		}
		fullSigs := tokenSignatures(fullRows, len(lines))

		for _, chunkSize := range []int{1, 2, 3} {
			var combined core.TokenStream
			ctx := core.ParserContext{Line: 1, Col: 1}
			for start := 0; start < len(lines); start += chunkSize {
				end := start + chunkSize
				if end > len(lines) {
					end = len(lines)
				}
				ctx.Line = start + 1
				ctx.Col = 1
				chunk := strings.Join(lines[start:end], "\n")
				rows, next, err := core.TokenizeFromState(chunk, langID, ctx)
				if err != nil {
					t.Fatalf("%s chunkSize=%d: tokenize error: %v", langID, chunkSize, err)
				}
				combined = append(combined, rows...)
				ctx = next
			}
			combinedSigs := tokenSignatures(combined, len(lines))
			if !reflect.DeepEqual(fullSigs, combinedSigs) {
				for i := range fullSigs {
					if i < len(combinedSigs) && !reflect.DeepEqual(fullSigs[i], combinedSigs[i]) {
						t.Fatalf("%s chunkSize=%d line %d mismatch:\nfull:  %v\nchunk: %v", langID, chunkSize, i+1, fullSigs[i], combinedSigs[i])
					}
				}
				t.Fatalf("%s chunkSize=%d signatures differ", langID, chunkSize)
			}
			if !reflect.DeepEqual(fullState.StateStack, ctx.StateStack) {
				t.Fatalf("%s chunkSize=%d final state %v != full state %v", langID, chunkSize, ctx.StateStack, fullState.StateStack)
			}
		}
	}
}

func TestBuiltinAdaptersSupportStatefulTokenization(t *testing.T) {
	EnsureBuiltinsRegistered()
	for _, lang := range ListLanguages() {
		if _, ok := lang.(core.StatefulLanguageAdapter); !ok {
			t.Errorf("language %q does not implement StatefulLanguageAdapter", lang.ID())
		}
	}
}
