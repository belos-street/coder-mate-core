package core

import (
	"regexp"
	"strings"
	"testing"
)

func signatureRows(rows TokenStream, lineCount int) [][]string {
	sigs := make([][]string, lineCount)
	for i, row := range rows {
		if i >= lineCount {
			continue
		}
		for _, tok := range row {
			if tok.Text == "\n" || tok.Text == "\r\n" {
				continue
			}
			sigs[i] = append(sigs[i], tok.Scope+"|"+tok.Text)
		}
	}
	return sigs
}

func TestParseFromState_EmptyCodeAndNormalization(t *testing.T) {
	spec := &TokenizerSpec{
		InitialState:  "root",
		FallbackScope: "default",
		Rules: map[string][]GrammarRule{
			"root": {
				{Regex: regexp.MustCompile(`^a+`), Scope: "ident"},
			},
		},
	}

	rows, next := ParseFromState("", spec, ParserContext{})
	if rows != nil {
		t.Fatalf("expected nil rows for empty code, got %v", rows)
	}
	if len(next.StateStack) != 1 || next.StateStack[0] != "root" || next.Line != 1 || next.Col != 1 {
		t.Fatalf("unexpected normalized state: %+v", next)
	}

	input := ParserContext{StateStack: []string{"root"}, Line: 3, Col: 5}
	rows, next = ParseFromState("aa", spec, input)
	if len(rows) != 1 || len(rows[0]) != 1 || rows[0][0].Line != 3 || rows[0][0].Col != [2]int{5, 6} {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	if next.Col != 7 || next.Line != 3 {
		t.Fatalf("unexpected next context: %+v", next)
	}
	if input.Col != 5 || input.Line != 3 {
		t.Fatalf("input context must not be mutated: %+v", input)
	}

	// 返回的结束状态是独立切片，修改它不影响输入
	next.StateStack[0] = "changed"
	if input.StateStack[0] != "root" {
		t.Fatalf("input state stack must not be mutated: %+v", input)
	}
}

func TestParseFromState_ChunkedMatchesFullParse(t *testing.T) {
	spec := &TokenizerSpec{
		InitialState:  "global",
		FallbackScope: "default",
		Rules: map[string][]GrammarRule{
			"global": {
				{Regex: regexp.MustCompile(`^//[^\n]*`), Scope: "comment.line"},
				{Regex: regexp.MustCompile(`^/\*`), Scope: "comment.block", PushState: "block"},
				{Regex: regexp.MustCompile(`^[a-zA-Z]+`), Scope: "ident"},
				{Regex: regexp.MustCompile(`^[0-9]+`), Scope: "number"},
				{Regex: regexp.MustCompile(`^[^\s]`), Scope: "punct"},
			},
			"block": {
				{Regex: regexp.MustCompile(`^[\s\S]*?\*/`), Scope: "comment.block", PopState: true},
				{Regex: regexp.MustCompile(`^[\s\S]+`), Scope: "comment.block"},
			},
		},
	}
	code := "const a = 1;\n/* block\n   still block\n*/ const b = 2;\nlet c = 3;"
	full, _ := ParseFromState(code, spec, ParserContext{})
	lines := []string{
		"const a = 1;",
		"/* block",
		"   still block",
		"*/ const b = 2;",
		"let c = 3;",
	}

	for _, chunkSize := range []int{1, 2, 3} {
		var combined TokenStream
		state := ParserContext{Line: 1, Col: 1}
		for start := 0; start < len(lines); start += chunkSize {
			end := start + chunkSize
			if end > len(lines) {
				end = len(lines)
			}
			chunk := strings.Join(lines[start:end], "\n")
			state.Line = start + 1
			state.Col = 1
			rows, next := ParseFromState(chunk, spec, state)
			combined = append(combined, rows...)
			state = next
		}
		fullSigs := signatureRows(full, len(lines))
		combinedSigs := signatureRows(combined, len(lines))
		for i := range fullSigs {
			if len(fullSigs[i]) != len(combinedSigs[i]) {
				t.Fatalf("chunkSize=%d line %d token count mismatch: %v vs %v", chunkSize, i, fullSigs[i], combinedSigs[i])
			}
			for j := range fullSigs[i] {
				if fullSigs[i][j] != combinedSigs[i][j] {
					t.Fatalf("chunkSize=%d line %d token %d mismatch: %q vs %q", chunkSize, i, j, fullSigs[i][j], combinedSigs[i][j])
				}
			}
		}
	}
}
