# 07 — WASM 入口

> **所属 Phase**：Phase 6
> **参考**：Go `syscall/js` 标准库

---

## 1. 构建约束

实现文件：`cmd/wasm/main.go`

```go
//go:build js && wasm
```

## 2. 导出的 JavaScript API

```javascript
// 全局便捷函数（使用默认 Highlighter 实例）
window.coderMateHighlight(code, lang) → { html: string } | { error: string }

// Highlighter 实例管理
window.coderMate.createHighlighter(options) → highlighterId  // int, 从 1 开始递增
window.coderMate.highlight(highlighterId, code, lang) → { html: string } | { error: string }
window.coderMate.codeToTokens(code, lang) → { tokens: WasmToken[][] } | { error: string }
window.coderMate.codeToTokensChunk(code, lang, options?) → { tokens: WasmToken[][], state: string } | { error: string }
// options: { state?: string, startLine?: number }；state 为不透明 FSM 状态栈编码，跨块传递保留多行注释/字符串状态
window.coderMate.updateTheme(highlighterId, theme) → void
window.coderMate.dispose(highlighterId) → void  // 释放 Go 端持有的实例和缓存

// 辅助查询 API（可选）
window.coderMate.getThemes() → [{id: string, displayName: string}, ...]
window.coderMate.getLanguages() → [{id: string, aliases: [string]}, ...]
```

### codeToTokens 返回约定

- 使用默认 Highlighter 实例，返回按行分组的 token 流：`WasmToken = { text, scope, line, col: [start, end] }`（不含主题 `Style`，主题无关）。
- 每行末尾保留独立换行 token（`"\n"` 或 `"\r\n"`，scope `default`），末行无换行符时不补；拼接行内 token 文本可还原源码行（加换行符）。
- `col` 为 1 起始、双端闭合的 UTF-8 字节偏移（多字节字符按字节推进）。
- 空代码返回 `{ tokens: [] }`；参数类型错误、空语言或未注册语言返回 `{ error }`（不抛异常）。
- Go 侧用 `encoding/json` 编码后经 `JSON.parse` 转为 JS 对象，避免逐 token 反射转换的开销。

### highlighterId 管理

- Go 端用 `map[int]*Highlighter` + `sync.Mutex` 管理实例
- `createHighlighter` 返回递增整数 ID
- `dispose(id)` 从 map 中删除实例，Go GC 回收缓存内存
- 默认实例 id=0，不需要 dispose

## 3. 初始化

- WASM 模块加载后 `main()` 自动执行
- 注册所有内置语言和主题
- 创建默认 Highlighter 实例（id=0，使用 dark-plus 主题）
- 将全局函数挂载到 `js.Global()`

## 4. WASM 编译与测试命令

```bash
# 编译（含体积裁剪）
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o coder-mate.wasm ./cmd/wasm/

# 原生 Go 测试
go test ./...

# WASM 入口测试（Node 运行；环境变量过大时改用 env -i 精简环境）
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/wasm
```

## 5. 前端加载示例

```html
<script src="wasm_exec.js"></script>
<script>
  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("coder-mate.wasm"), go.importObject)
    .then(result => {
      go.run(result.instance);
      // window.coderMateHighlight 现已可用
      const result = coderMateHighlight("const x = 1;", "javascript");
      console.log(result.html);
    });
</script>
```
