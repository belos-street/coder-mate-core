# CodeMate Core

[English](README.md) | 简体中文

一个快速、零依赖的 Go 语法高亮引擎 —— 支持 17 种语言、10 套主题，基于有限状态机（FSM）分词器。可作为原生 Go 库使用，也可编译为 WASM 在浏览器中运行。

```go
hl := codematecore.NewHighlighter(codematecore.HighlighterOptions{})
html, _ := hl.CodeToHtml(`const x: number = 42;`, "typescript")
// → <pre style="..."><code>...</code></pre>
```

## 特性

- **17 种语言** — JavaScript、TypeScript、Python、Bash、C、C++、C#、CSS、Go、HTML、Java、JSON、Markdown、PHP、Rust、SQL、YAML
- **10 套主题** — Dark+（默认）、GitHub Light、Dracula、One Dark Pro、Nord、Monokai、Material Ocean、Tokyo Night、Solarized Dark、Solarized Light
- **零外部依赖** — 仅使用 Go 标准库
- **输出确定性** — 相同输入始终产生相同的 HTML
- **线程安全** — 共享的 `Highlighter` 可被多个 goroutine 并发调用
- **Golden 测试** — 51 个 fixture 对照 TypeScript 参考实现：23 个严格逐 token 比对、26 个文档化分歧（配 Go 侧自洽快照）、2 个 scope 映射用例
- **WASM 支持** — 可编译为 WebAssembly 供浏览器使用，附带 TypeScript 类型声明
- **有界 token 缓存** — 1024 条目 / 4 MB 代码字节 LRU 预算，仅保存 base token
- **可定制** — 单次调用的 pre style、行号 class 前缀、主题切换

## 使用方式

### Go API

```go
import codematecore "github.com/belos-street/coder-mate-core"

hl := codematecore.NewHighlighter(codematecore.HighlighterOptions{})

// 获取 token 流
tokens, err := hl.CodeToTokens("def hello(): pass", "python")

// 渲染 HTML
html, err := hl.CodeToHtml("def hello(): pass", "python")

// 带选项
html, err := hl.CodeToHtml("const x = 1;", "javascript",
    codematecore.WithPreStyle("background: #1E1E1E; padding: 12px;"),
    codematecore.WithLineClassPrefix("ln-"),
)

// 切换主题
if err := hl.UpdateTheme("github-light"); err != nil {
    // 处理未知主题
}
```

### 自定义 Highlighter

```go
hl := codematecore.NewHighlighter(codematecore.HighlighterOptions{
    Theme:           "github-light",
    PreStyle:        "background: #fff; padding: 16px;",
    LineClassPrefix: "line-",
})
```

> 未知主题名或无效主题配置会回退到默认主题（`dark-plus`）。

### WASM（浏览器）

```go
// 构建
GOOS=js GOARCH=wasm go build -o coder-mate.wasm ./cmd/wasm/
```

```html
<script src="wasm_exec.js"></script>
<script>
  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("coder-mate.wasm"), go.importObject)
    .then(result => {
      go.run(result.instance);

      // 快捷高亮
      const r = coderMateHighlight("const x = 1;", "javascript");
      document.body.innerHTML = r.html;

      // 原始 token 流（主题无关，按行分组 { text, scope, line, col }）
      const { tokens } = coderMate.codeToTokens("const x = 1;", "javascript");

      // 分块分词：块间传递 FSM 状态（多行注释、跨行字符串等）
      const first = coderMate.codeToTokensChunk("/* open", "javascript", { startLine: 1 });
      const second = coderMate.codeToTokensChunk("still comment */", "javascript", { state: first.state, startLine: 2 });

      // 多实例 API
      const id = coderMate.createHighlighter({ theme: "github-light" });
      const r2 = coderMate.highlight(id, "print('hi')", "python");
      coderMate.updateTheme(id, "dark-plus");
      coderMate.dispose(id);
    });
</script>
```

> `wasm_exec.js` 随 Go 工具链分发：从 `$(go env GOROOT)/lib/wasm/wasm_exec.js`（Go 1.24+）或 `$(go env GOROOT)/misc/wasm/wasm_exec.js`（Go 1.23）复制。JS API 的 TypeScript 类型声明见 [cmd/wasm/coder-mate.d.ts](cmd/wasm/coder-mate.d.ts)。

### WASM JS API 参考

| 函数 | 说明 |
|------|------|
| `coderMateHighlight(code, lang)` | 使用默认实例高亮，返回 `{ html }` |
| `coderMate.createHighlighter(options)` | 创建实例，返回数字 ID |
| `coderMate.highlight(id, code, lang)` | 使用指定实例高亮 |
| `coderMate.codeToTokens(code, lang)` | 使用默认实例分词，返回 `{ tokens }`（按行分组的原始 `{ text, scope, line, col }`，不含内联样式） |
| `coderMate.codeToTokensChunk(code, lang, options?)` | 从可选 FSM 状态 `state` 分词一段分块（`options: { state?: string, startLine?: number }`），返回 `{ tokens, state }`，结束状态可传给下一分块 |
| `coderMate.updateTheme(id, theme)` | 切换实例主题 |
| `coderMate.dispose(id)` | 释放实例内存 |
| `coderMate.getThemes()` | 列出可用主题 |
| `coderMate.getLanguages()` | 列出可用语言 |

`createHighlighter` 的选项：`theme`（string）、`preStyle`（string）、`lineClassPrefix`（string）。

所有导出函数都会校验参数个数、JS 类型、高亮器 ID 与选项类型。无效输入返回 `{ error }`，不会抛出异常。

`codeToTokens` 行切分约定：`tokens` 是按源码行分组的二维数组；除末行无换行符的输入外，每行末尾保留一个独立换行 token（`"\n"` 或 `"\r\n"`，scope 为 `default`）。拼接某行 token 的 `text` 可还原原始行内容（含末尾换行符，如有）。`col` 为 1 起始、双端闭合的 UTF-8 字节偏移区间。token 不包含主题 `Style` 字段，调用方可自行把 `scope` 映射到目标 CSS 类名，切换主题无需重新分词。

`codeToTokensChunk` 用于把文档按行分块分词：把上一块返回的 `state` 传给下一块的 `options.state`（`options.startLine` 用于保持 `token.line` 的全局行号），即可跨块保留多行注释、跨行模板字符串、三引号字符串、围栏代码块等 FSM 状态；`state` 是状态栈（含 C++ 原始字符串分隔符等动态状态参数）的不透明编码，非法编码返回 `{ error }`。

构建与测试 WASM 入口：

```bash
# 构建
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o coder-mate.wasm ./cmd/wasm/

# Go 测试
go test ./...

# WASM 入口测试（通过 Go 自带的 wasm exec 在 Node 中运行）
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/wasm

# 若 shell 环境变量体积过大触发 wasm argv/env 缓冲区上限，可改用精简环境：
env -i HOME="$HOME" PATH="$PATH" GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/wasm
```

## 支持的语言

| ID | 别名 |
|----|------|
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

## 主题

| ID | 显示名称 |
|----|----------|
| `dark-plus` | Dark+（默认） |
| `github-light` | GitHub Light |
| `dracula` | Dracula |
| `one-dark-pro` | One Dark Pro |
| `nord` | Nord |
| `monokai` | Monokai |
| `material-ocean` | Material Ocean |
| `tokyo-night` | Tokyo Night |
| `solarized-dark` | Solarized Dark |
| `solarized-light` | Solarized Light |

## 架构

```mermaid
flowchart LR
    code["Source code"] --> tok["Tokenizer (FSM)<br/>17 language specs<br/>10-30 grammar rules<br/>+ push/pop states"]
    tok --> tokens["Token stream<br/>Scope · Line · Col · Style"]
    tokens --> engine["Theme engine<br/>scope → color"]
    engine --> html["HTML output<br/>inline styles"]
```

分词器采用**有限状态机**和 push/pop 状态栈。每种语言按状态定义语法规则，规则按优先级匹配。跨行 token（如多行字符串）通过跨换行持久化状态来处理。

## 性能

测试环境：**Apple M1 Max**（macOS，Go 1.26.1，`GOMAXPROCS=10`）：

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

- 解析约 30 行 JavaScript 文件约 **0.45 ms**（预热后的缓存管线约 **0.15 ms**）
- 小型 `const x = 1;` 约 **5 μs**
- 空输入约 **3 ns**（零分配）
- **多字节（CJK）输入**无额外开销——中文标识符/注释/字符串与 ASCII 解析成本相当
- **并发访问**同一个共享 `Highlighter`：约 91 μs/op（GOMAXPROCS 线程，`-10` = GOMAXPROCS），无需外部加锁
- **缓存命中**避免重复解析，但每次调用从缓存 base token 样式化 + HTML 渲染仍是主要成本（约 152 μs，与预热管线成本相当）
- **主题切换**相对缓存规模为 O(1)：约 15–21 μs、37 KB / 14 allocs（每次操作包含两次切换；成本来自主题快照的深拷贝）
- **有界缓存** — 代码字节 LRU 预算（4 MB）加条目上限（1024），仅保存 base token；worst-case 堆占用在 `benchmark/` 中校准

### Go WASM 与 JS 版本对比

与原版 [JS 实现](https://github.com/belos-street/coder-mate-core-js) 对比（同一台机器实测 —— 第 12 代 Intel Core i7-12700，Windows，Go 1.26.5 —— 相同算法）：

| 指标 | JS (Bun) | Go WASM | 加速比 |
|------|----------|---------|--------|
| JavaScript 约 100 行（完整管线） | 7.79 ms | ~0.55 ms | **~14x** |
| Python 约 120 行（完整管线） | 8.36 ms | ~0.84 ms | **~10x** |
| 单个小表达式 | ~0.05 ms | ~0.004 ms | **~12x** |

Go WASM 构建在浏览器端语法高亮场景下比等价的 JS bundle 快 **10–15 倍**。token 输出由 golden 套件对照 TS 参考实现验证：23 个 fixture 逐 token 一致，26 个为文档化分歧并由 Go 侧自洽快照守护，2 个为 scope 映射用例（见 `golden_test.go`）。

自行运行基准：

```bash
# Go 基准
go test -bench=. -benchmem -count=1 ./benchmark/

# JS 基准
git clone https://github.com/belos-street/coder-mate-core-js
cd coder-mate-core-js && bun install
bun run bench:js-language
```

## 行为说明

- **非法 UTF-8** — 分词层无损（保留原始字节）；HTML 渲染层按 rune 解码，非法字节归一化为 U+FFFD。
- **主题隔离** — `GetTheme` / `ListThemes` / `ResolveTheme` 返回防御性拷贝；修改返回的主题不会影响已注册或当前生效的主题。
- **严格的 WASM 边界** — 无效的 JS 参数类型、ID 与选项返回 `{ error }`，不会让 WASM 实例 panic。

## 相关项目

- [coder-mate-core-js](https://github.com/belos-street/coder-mate-core-js) — 原始 TypeScript 版本，采用相同的 FSM 分词器，支持 17 种语言与 10 套主题。作为参考实现，适用于 Node.js / Bun 环境。
- [code-viewer-preview](https://github.com/belos-street/code-viewer-preview) — 框架无关代码查看器组件库（Core + Vue 3 + React），把本引擎的 WASM 构建接入为可插拔语法高亮后端，并在不可用时自动降级本地 JS 分词。

## 环境要求

- Go 1.23+
- 无外部依赖

## 许可证

MIT
