# CodeMate Core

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
- **WASM support** — compile to WebAssembly for browser use
- **Token caching** — avoids re-parsing repeated input
- **Customizable** — per-call pre style, line class prefix, theme switching

## Usage

### Go API

```go
import codematecore "code-mate-core"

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

      // Multi-instance API
      const id = coderMate.createHighlighter({ theme: "github-light" });
      const r2 = coderMate.highlight(id, "print('hi')", "python");
      coderMate.updateTheme(id, "dark-plus");
      coderMate.dispose(id);
    });
</script>
```

### WASM JS API Reference

| Function | Description |
|----------|-------------|
| `coderMateHighlight(code, lang)` | Highlight with default instance, returns `{ html }` |
| `coderMate.createHighlighter(options)` | Create instance, returns numeric ID |
| `coderMate.highlight(id, code, lang)` | Highlight with specific instance |
| `coderMate.updateTheme(id, theme)` | Switch theme on an instance |
| `coderMate.dispose(id)` | Release instance memory |
| `coderMate.getThemes()` | List available themes |
| `coderMate.getLanguages()` | List available languages |

Options for `createHighlighter`: `theme` (string), `preStyle` (string), `lineClassPrefix` (string).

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
|----|-------------|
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
BenchmarkParse_JavaScript-10           2,490    599,459 ns/op   101,548 B/op   1,401 allocs/op
BenchmarkParse_Python-10               3,130    374,980 ns/op    75,854 B/op   1,093 allocs/op
BenchmarkParse_MultiByte-10            3,398    347,294 ns/op    74,698 B/op   1,075 allocs/op
BenchmarkCodeToHtml_SmallJS-10       234,507      5,088 ns/op     5,432 B/op      68 allocs/op
BenchmarkCodeToHtml_Python-10          9,705    121,900 ns/op   145,695 B/op   1,541 allocs/op
BenchmarkCodeToHtml_LargeJS-10         7,672    152,603 ns/op   191,303 B/op   1,973 allocs/op
BenchmarkCodeToHtml_MultiByte-10      10,000    122,197 ns/op   144,591 B/op   1,501 allocs/op
BenchmarkCodeToHtml_Parallel-10       12,312     94,910 ns/op   191,408 B/op   1,974 allocs/op
BenchmarkCodeToHtml_CacheHit-10        7,533    153,693 ns/op   191,284 B/op   1,973 allocs/op
BenchmarkParse_EmptyCode-10       59,310,760        20.13 ns/op       16 B/op       1 allocs/op
BenchmarkParse_SingleChar-10       1,678,543       704.9 ns/op      302 B/op       8 allocs/op
BenchmarkParse_ManyShortLines-10      63,789     18,523 ns/op    5,301 B/op      95 allocs/op
BenchmarkUpdateTheme-10               57,448     20,752 ns/op   37,392 B/op      14 allocs/op
BenchmarkUpdateTheme_WarmCache-10     75,799     15,792 ns/op   37,392 B/op      14 allocs/op
BenchmarkCodeToHtml_Oversized-10          14  84,740,110 ns/op 38,693,641 B/op 411,127 allocs/op
```

- **~0.6 ms** to parse a ~30-line JavaScript file (~0.15 ms for the warm, cache-backed pipeline)
- **~5 μs** for a small `const x = 1;`
- **~20 ns** for empty input (near-zero overhead)
- **Multi-byte (CJK) input** handled without extra overhead — Chinese identifiers/comments/strings parse at the same cost as ASCII
- **Concurrent access** on one shared `Highlighter`: ~95 μs/op across GOMAXPROCS threads (`-10` = GOMAXPROCS), safe without external locking
- **Cache hit** avoids re-parsing, while per-call styling from cached base tokens and HTML rendering still dominate (~154 μs, roughly the warm pipeline cost)
- **Theme switching** is O(1) with respect to cache size: ~16–21 μs and 37 KB / 14 allocs per op (two switches; the cost is deep-copying the theme snapshot)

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

## Related Projects

- [coder-mate-core-js](https://github.com/belos-street/coder-mate-core-js) — The original TypeScript version with the same FSM-based tokenizer, supporting 17 languages and 10 themes. Serves as the reference implementation and is suitable for Node.js / Bun environments.

## Requirements

- Go 1.23+
- No external dependencies

## License

MIT
