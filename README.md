# CodeMate Core

English | [简体中文](README.zh-CN.md)

A fast, zero-dependency syntax highlighting engine for Go — 17 languages, 10 themes, and an FSM-based tokenizer. Runs as a native Go library or compiled to WASM for the browser.

```go
hl := codematecore.NewHighlighter(codematecore.HighlighterOptions{})
html, _ := hl.CodeToHtml(`const x: number = 42;`, "typescript")
// → <pre style="..."><code>...</code></pre>
```

## Features

- **17 languages** — JavaScript, TypeScript, Python, Bash, C, C++, C#, CSS, Go, HTML, Java, JSON, Markdown, PHP, Rust, SQL, YAML
- **10 themes** — Dark+ (default), GitHub Light, Dracula, One Dark Pro, Nord, Monokai, Material Ocean, Tokyo Night, Solarized Dark, Solarized Light
- **No external dependencies** — pure Go standard library
- **Deterministic output** — same input always produces the same HTML
- **Thread-safe** — a shared `Highlighter` can be used concurrently from multiple goroutines
- **Golden-tested** — 51 fixtures against the TypeScript reference: 23 strict token-by-token, 26 documented divergences with Go-side self-snapshots, 2 scope-mapping cases
- **WASM support** — compile to WebAssembly for browser use, with TypeScript declarations
- **Bounded token caching** — 1024 entries / 4 MB code-byte LRU budget, storing base tokens only
- **Customizable** — per-call pre style, line class prefix, theme switching

## Usage

### Go API

```go
import codematecore "github.com/belos-street/coder-mate-core"

hl := codematecore.NewHighlighter(codematecore.HighlighterOptions{})

// Get token stream
tokens, err := hl.CodeToTokens("def hello(): pass", "python")

// Render HTML
html, err := hl.CodeToHtml("def hello(): pass", "python")

// With options
html, err := hl.CodeToHtml("const x = 1;", "javascript",
    codematecore.WithPreStyle("background: #1E1E1E; padding: 12px;"),
    codematecore.WithLineClassPrefix("ln-"),
)

// Switch theme
if err := hl.UpdateTheme("github-light"); err != nil {
    // handle unknown theme
}
```

### Custom Highlighter

```go
hl := codematecore.NewHighlighter(codematecore.HighlighterOptions{
    Theme:           "github-light",
    PreStyle:        "background: #fff; padding: 16px;",
    LineClassPrefix: "line-",
})
```

> Unknown theme names or invalid theme values fall back to the default theme (`dark-plus`).

### WASM (Browser)

```go
// Build
GOOS=js GOARCH=wasm go build -o coder-mate.wasm ./cmd/wasm/
```

```html
<script src="wasm_exec.js"></script>
<script>
  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("coder-mate.wasm"), go.importObject)
    .then(result => {
      go.run(result.instance);

      // Quick highlight
      const r = coderMateHighlight("const x = 1;", "javascript");
      document.body.innerHTML = r.html;

      // Raw token stream (theme-independent, rows of { text, scope, line, col })
      const { tokens } = coderMate.codeToTokens("const x = 1;", "javascript");

      // Chunked tokenization: carry FSM state across chunks (multi-line comments, strings)
      const first = coderMate.codeToTokensChunk("/* open", "javascript", { startLine: 1 });
      const second = coderMate.codeToTokensChunk("still comment */", "javascript", { state: first.state, startLine: 2 });

      // Multi-instance API
      const id = coderMate.createHighlighter({ theme: "github-light" });
      const r2 = coderMate.highlight(id, "print('hi')", "python");
      coderMate.updateTheme(id, "dark-plus");
      coderMate.dispose(id);
    });
</script>
```

> `wasm_exec.js` ships with the Go toolchain: copy it from `$(go env GOROOT)/lib/wasm/wasm_exec.js` (Go 1.24+) or `$(go env GOROOT)/misc/wasm/wasm_exec.js` (Go 1.23). TypeScript declarations for the JS API live in [cmd/wasm/coder-mate.d.ts](cmd/wasm/coder-mate.d.ts).

### WASM JS API Reference

| Function | Description |
|----------|-------------|
| `coderMateHighlight(code, lang)` | Highlight with default instance, returns `{ html }` |
| `coderMate.createHighlighter(options)` | Create instance, returns numeric ID |
| `coderMate.highlight(id, code, lang)` | Highlight with specific instance |
| `coderMate.codeToTokens(code, lang)` | Tokenize with default instance, returns `{ tokens }` (rows of raw `{ text, scope, line, col }`, no inline styles) |
| `coderMate.codeToTokensChunk(code, lang, options?)` | Tokenize one chunk from an optional FSM `state` (`options: { state?: string, startLine?: number }`), returns `{ tokens, state }` with the end state for the next chunk |
| `coderMate.updateTheme(id, theme)` | Switch theme on an instance |
| `coderMate.dispose(id)` | Release instance memory |
| `coderMate.getThemes()` | List available themes |
| `coderMate.getLanguages()` | List available languages |

Options for `createHighlighter`: `theme` (string), `preStyle` (string), `lineClassPrefix` (string).

All exported functions validate argument count, JS types, highlighter IDs, and option types. Invalid input returns `{ error }` instead of throwing.

`codeToTokens` line convention: `tokens` is an array of rows, one per source line, and every row except the last line of a non-newline-terminated input ends with a separate newline token (`"\n"` or `"\r\n"`, scope `default`). Joining a row's token texts yields the original line content (plus its trailing newline when present). `col` is a 1-based inclusive UTF-8 byte-offset range. Token objects omit the theme `Style` field, so callers can map `scope` to their own CSS classes and switch themes without re-tokenizing.

`codeToTokensChunk` splits a document into line-aligned chunks: pass the previous chunk's `state` into the next call (`options.startLine` keeps `token.line` globally numbered). The state is an opaque encoded FSM state stack (including dynamic state parameters such as C++ raw-string delimiters), so multi-line comments, template strings, triple-quoted strings and fenced code blocks stay consistent across chunk boundaries. An invalid `state` encoding returns `{ error }`.

Build and test the WASM entry:

```bash
# Build
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o coder-mate.wasm ./cmd/wasm/

# Go tests
go test ./...

# WASM entry tests (run in Node via Go's wasm exec wrapper)
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/wasm

# If your shell exports a very large environment, Go's wasm argv/env buffer can overflow; use:
env -i HOME="$HOME" PATH="$PATH" GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/wasm
```

## Supported Languages

| ID | Aliases |
|----|---------|
| `javascript` | `js` |
| `typescript` | `ts` |
| `python` | `py` |
| `bash` | `sh`, `shell` |
| `c` | `h`, `c89`, `c99`, `c11` |
| `cpp` | `c++`, `cc`, `cxx`, `hpp`, `hxx`, `hh` |
| `csharp` | `cs`, `c#` |
| `css` | |
| `go` | `golang` |
| `html` | `htm` |
| `java` | `jav` |
| `json` | |
| `markdown` | `md` |
| `php` | `phtml`, `php8` |
| `rust` | `rs` |
| `sql` | `postgresql`, `pgsql` |
| `yaml` | `yml` |

## Themes

| ID | Display Name |
|----|--------------|
| `dark-plus` | Dark+ (default) |
| `github-light` | GitHub Light |
| `dracula` | Dracula |
| `one-dark-pro` | One Dark Pro |
| `nord` | Nord |
| `monokai` | Monokai |
| `material-ocean` | Material Ocean |
| `tokyo-night` | Tokyo Night |
| `solarized-dark` | Solarized Dark |
| `solarized-light` | Solarized Light |

## Architecture

```mermaid
flowchart LR
    code["Source code"] --> tok["Tokenizer (FSM)<br/>17 language specs<br/>10-30 grammar rules<br/>+ push/pop states"]
    tok --> tokens["Token stream<br/>Scope · Line · Col · Style"]
    tokens --> engine["Theme engine<br/>scope → color"]
    engine --> html["HTML output<br/>inline styles"]
```

The tokenizer uses a **finite state machine** with push/pop state stack. Each language defines grammar rules per state, and rules are matched in priority order. Cross-line tokens (e.g. multi-line strings) are handled by persisting state across line breaks.

## Performance

Benchmarked on **Apple M1 Max** (macOS, Go 1.26.1, `GOMAXPROCS=10`):

```
BenchmarkParse_JavaScript-10           2,526    448,236 ns/op    67,080 B/op     534 allocs/op
BenchmarkParse_Python-10               3,463    351,939 ns/op    50,845 B/op     500 allocs/op
BenchmarkParse_MultiByte-10            3,738    320,949 ns/op    46,554 B/op     370 allocs/op
BenchmarkCodeToHtml_SmallJS-10       238,407      5,003 ns/op     5,240 B/op      60 allocs/op
BenchmarkCodeToHtml_Python-10         10,000    118,719 ns/op   140,772 B/op   1,340 allocs/op
BenchmarkCodeToHtml_LargeJS-10         8,347    150,090 ns/op   185,433 B/op   1,730 allocs/op
BenchmarkCodeToHtml_MultiByte-10      10,000    112,923 ns/op   139,667 B/op   1,300 allocs/op
BenchmarkCodeToHtml_Parallel-10       13,041     91,427 ns/op   185,508 B/op   1,730 allocs/op
BenchmarkCodeToHtml_CacheHit-10        7,843    151,685 ns/op   185,420 B/op   1,730 allocs/op
BenchmarkParse_EmptyCode-10       358,126,905        3.35 ns/op        0 B/op        0 allocs/op
BenchmarkParse_SingleChar-10       1,921,566       642.5 ns/op      236 B/op        6 allocs/op
BenchmarkParse_ManyShortLines-10      72,082     16,786 ns/op    3,910 B/op       56 allocs/op
BenchmarkUpdateTheme-10               56,407     21,432 ns/op   37,392 B/op       14 allocs/op
BenchmarkUpdateTheme_WarmCache-10     75,597     15,487 ns/op   37,392 B/op       14 allocs/op
BenchmarkCodeToHtml_Oversized-10          15  77,382,253 ns/op 33,731,716 B/op 273,031 allocs/op
```

- **~0.45 ms** to parse a ~30-line JavaScript file (~0.15 ms for the warm, cache-backed pipeline)
- **~5 μs** for a small `const x = 1;`
- **~3 ns** for empty input (zero allocations)
- **Multi-byte (CJK) input** handled without extra overhead — Chinese identifiers/comments/strings parse at the same cost as ASCII
- **Concurrent access** on one shared `Highlighter`: ~91 μs/op across GOMAXPROCS threads (`-10` = GOMAXPROCS), safe without external locking
- **Cache hit** avoids re-parsing, while per-call styling from cached base tokens and HTML rendering still dominate (~152 μs, roughly the warm pipeline cost)
- **Theme switching** is O(1) with respect to cache size: ~15–21 μs and 37 KB / 14 allocs per op (two switches; the cost is deep-copying the theme snapshot)
- **Bounded cache** — code-byte LRU budget (4 MB) plus entry cap (1024), base tokens only; worst-case heap is calibrated in `benchmark/`

### Go WASM vs JS Version

Compared to the [JS version](https://github.com/belos-street/coder-mate-core-js) of the same engine (measured on the same machine — 12th Gen Intel Core i7-12700, Windows, Go 1.26.5 — same algorithm):

| Metric | JS (Bun) | Go WASM | Speedup |
|--------|----------|---------|---------|
| JavaScript ~100 lines (full pipeline) | 7.79 ms | ~0.55 ms | **~14x** |
| Python ~120 lines (full pipeline) | 8.36 ms | ~0.84 ms | **~10x** |
| Single small expression | ~0.05 ms | ~0.004 ms | **~12x** |

The Go WASM build runs **10-15x faster** than the equivalent JS bundle for browser-side syntax highlighting. Token output is verified against the TS reference by the golden suite: 23 fixtures match token-for-token, 26 are documented divergences guarded by Go-side self-snapshots, and 2 are scope-mapping cases (see `golden_test.go`).

Run benchmarks yourself:

```bash
# Go benchmarks
go test -bench=. -benchmem -count=1 ./benchmark/

# JS benchmarks
git clone https://github.com/belos-street/coder-mate-core-js
cd coder-mate-core-js && bun install
bun run bench:js-language
```

## Behavior Notes

- **Invalid UTF-8** — tokenization is lossless at the token-stream level (raw bytes are preserved); HTML rendering decodes runes and normalizes invalid bytes to U+FFFD.
- **Theme isolation** — `GetTheme` / `ListThemes` / `ResolveTheme` return defensive copies; mutating a returned theme does not affect registered or active themes.
- **Strict WASM boundary** — invalid JS argument types, ids, and options return `{ error }`; they never panic the WASM instance.

## Related Projects

- [coder-mate-core-js](https://github.com/belos-street/coder-mate-core-js) — The original TypeScript version with the same FSM-based tokenizer, supporting 17 languages and 10 themes. Serves as the reference implementation and is suitable for Node.js / Bun environments.
- [code-viewer-preview](https://github.com/belos-street/code-viewer-preview) — Framework-agnostic code viewer component library (Core + Vue 3 + React) that integrates this engine's WASM build as a pluggable syntax highlighting backend with automatic local-JS fallback.

## Requirements

- Go 1.23+
- No external dependencies

## License

MIT
