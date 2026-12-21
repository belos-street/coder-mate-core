# 升级路线图（可以继续迭代的项）

> 状态图例：⬜ 未开始 / 🔄 进行中 / ✅ 已完成。总览见 [README.md](README.md)。
> 每项完成时请补充测试（规则严格 token 序列 / golden 或 Go 侧快照）、跑全量门禁（gofmt / vet / test / race / WASM build+test / 覆盖率），并更新状态。

---

## P1｜现有引擎能力即可补齐

### U1｜SQL 方言字符串与注释（⬜ S-M）

**现状缺口**

- PostgreSQL dollar-quoted 字符串 `$$...$$`、`$tag$...$tag$` 不支持（`$tag$` 会被当普通标识符/操作符）。
- 标准 SQL 用 `''` 表示单引号转义，当前字符串状态按反斜杠转义处理，`'it''s'` 会被切成多段。
- MySQL `#` 行注释、SQL Server `[ident]` 标识符、PostgreSQL 嵌套块注释未支持。

**做法要点**

- 参考 `language/cpp/rules.go` / `language/rust/rules.go` 的 `PushStateParam + DynamicMatch`：
  - 开始规则 `^\$([A-Za-z_][A-Za-z0-9_]*)?\$` 捕获 tag（`$$` 时为空）并压栈，`DynamicMatch` 查找同 tag 的结束符 `$tag$`。
- 字符串状态内按方言允许 `''`（连续两个引号不 pop）。
- 增加 `#` 行注释、`[ident]` 规则；嵌套块注释可用 push 同状态模拟深度。

**涉及位置**：`language/sql/rules.go`、`language/sql/adapter_test.go`

**验收**：覆盖 `SELECT $$a'b$$;`、`SELECT $tag$a$tag$;`、`SELECT 'it''s';`、`SELECT [name] FROM t;`、`# comment`；严格 token 序列 + 无损性。

---

### U2｜C++/Rust 字符串前缀、嵌套块注释与生命周期消歧（⬜ S-M）

**现状缺口**

- C++ 只识别裸 `R"delim(...)delim"`，`LR"` / `u8R"` / `uR"` / `UR"` 前缀会落入 identifier + 普通字符串。
- Rust 只识别 `r#*"`，`b"..."`、`br#*"..."#*`、`c"..."`、`cr#*"..."#*` 不支持。
- Rust 允许嵌套块注释 `/* /* */ */`，当前在第一个 `*/` 提前结束。
- Rust `'a` 生命周期会被 `^'` 规则当成单引号字符串起点，吞掉后续内容。

**做法要点**

- C++ 开始正则改为 `^(?:u8|[uUL])?R"([^\s()\\\r\n]{0,16})\(`（保持分隔符在第 1 捕获组）。
- Rust 开始正则扩展前缀：`^(?:br|cr|b|c|r)(#*)"`，仍按捕获组数量区分 raw 终止符或普通字符串状态。
- 嵌套块注释：`/*` 再 push 同一注释状态，`*/` 才 pop。
- 生命周期消歧按规则顺序解决：先匹配字符字面量 `^'(?:\\.|[^'\\\n])'`（含 `b'a'`），再匹配生命周期 `^'[A-Za-z_][A-Za-z0-9_]*`，最后才回退到 `^'` 字符串状态。

**涉及位置**：`language/cpp/rules.go`、`language/rust/rules.go` 及对应 `adapter_test.go`

**验收**：C++ `LR"(x)"`、Rust `br##"a"#b"##`、嵌套注释、生命周期 `fn foo<'a>(x: &'a str)` 与字符 `'a'` 均严格断言。

---

### U3｜C# 字符串家族（⬜ M）

**现状缺口**

- 插值字符串 `$"..."` / `$@"..."` / `@$"..."` 被当作普通字符串或普通 verbatim 字符串，`{expr}` 内不解析，嵌套花括号会错位。
- C# 11 raw string 用任意数量（≥3）的引号包裹，当前固定按 `"""` 结束；`""""...""""` 会提前结束。
- 复杂 attribute（跨行、嵌套括号）与嵌套泛型 scope 不准确。

**做法要点**

- Raw string：开始规则 `^(\$*)"{3,}`（捕获 `$` 数量，引号数量从匹配文本推导）配合 `PushStateParam + DynamicMatch` 匹配同数量的结束引号串（可顺带支持 `$"""` 插值，若无把握先只保证边界正确）。
- 插值字符串：新增插值状态，按 `{` 压入同状态 / `}` 弹出维护深度，`{{` / `}}` 转义优先匹配；`{expr}` 内复用普通 C# 词法（字符串、注释、嵌套花括号）；格式说明符 `:` 之后单独处理。
- 复杂 attribute 可改为状态化匹配（`[ ... ]` 支持括号深度与跨行）。

**涉及位置**：`language/csharp/rules.go`、`language/csharp/adapter_test.go`

**验收**：`$"x = {a + 1:N2}"`、`$@"{x}"`、`""""quoted"""content""""`、嵌套花括号 `{new { A = 1 }}`。

---

### U4｜PHP heredoc/nowdoc 与复杂字符串插值（⬜ S-M）

**现状缺口**

- `<<<EOT ... EOT;` / `<<<'EOT' ... EOT;` 不支持，正文里的 `$var`、PHP 代码会被误高亮。
- 双引号字符串只识别简单 `$var`，不支持 `{$obj->prop}`、`${expr}` 等复杂插值。
- `...` 变参运算符未在操作符规则中。

**做法要点**

- Heredoc/nowdoc：RE2 不支持反向引用，需把 `'label'`、`"label"`、裸 `label` 写成三条并列规则（各自捕获 label 为第 1 组），`PushStateParam` + `DynamicMatch` 查找行首结束标识（PHP 7.3+ 允许缩进结束标识，可兼容行首空白 + label + 可选 `;`；nowdoc 与 heredoc 可用不同状态区分是否解析插值）。
- 插值：双引号状态内遇到 `{` 或 `${` 压入插值状态，复用 PHP 词法规则并按花括号深度 pop。
- 操作符补 `...`。

**涉及位置**：`language/php/rules.go`、`language/php/adapter_test.go`

**验收**：heredoc/nowdoc 正文明确定界、`"Hello {$user->name}!"`、`"{$arr['k']}"`、缩进结束标识、`foo(...$args)`。

---

### U5｜Bash heredoc、字符串形式与子 shell 状态（⬜ M）

**现状缺口**

- heredoc `<<EOF ... EOF` / `<<-EOF` / 引号定界符不支持。
- `$'...'` ANSI-C 字符串、`$"..."` locale 字符串不支持。
- `$(...)`、`$((...))`、`<(...)`、`>(...)` 没有子状态；嵌套 `${a:-${b}}` 在第一个 `}` 提前结束。

**做法要点**

- Heredoc：RE2 不支持反向引用，把 `'EOF'`、`"EOF"`、`EOF` 写成三条并列规则捕获定界符，压栈 + `DynamicMatch` 找行首定界符行（`<<-` 允许前导 tab）。同一行多个 heredoc 属边界情况，先支持单个。
- 字符串：补 `$'...'`（反斜杠转义）、`$"..."`；双引号状态内识别 `$(...)` / 反引号子命令。
- 子 shell/算术展开：`$(`、`$((`、`<(`、`>(` 压入对应子状态，括号深度或专用结束；`${...}` 内部允许嵌套 `${...}`（push 同状态）。

**涉及位置**：`language/bash/rules.go`、`language/bash/adapter_test.go`

**验收**：heredoc（含 `<<-`、引号定界）、`$'\n'`、`$(echo "$(date)")`、`$((1 + (2 * 3)))`、`${a:-${b}}`。

---

### U6｜基础规则补漏（⬜ S-M）

按语言拆成独立小提交，优先做可见收益高的：

- **HTML**：多行属性值（当前 `AttributeValue` 按 `[^"\r\n]*` 匹配，跨行会提前 pop）；`<![CDATA[...]]>`。
- **CSS**：函数参数括号嵌套（`calc()`、`rgba()`、`var()`、`url()`），当前函数名后参数没有专属状态；CSS 转义 / Unicode range；`url()` 内分号或引号处理。
- **Markdown**：
  - inline code 改为按反引号数量闭合（`` ``a`b`` ``），可用 `PushStateParam` 存反引号个数或 `DynamicMatch`。
  - 转义字符 `\*`、`\_`、`` \` ``、`\\` 优先匹配，不进入强调状态。
  - 嵌套/跨行强调规则（`***bold italic***`、`**a *b* c**`）与列表/引用缩进，可先做内联部分；缩进相关的块结构见 U11。
  - front matter（`---` 开头 YAML 头）可选。
- **Java**：模块关键字 `module`、`requires`、`exports`、`opens`、`uses`、`provides`、`to`、`with`、`transitive`、`permits`；嵌套泛型 scope 见 U10。
- **Python**：PEP 701 同引号嵌套 f-string、f-string 内字符串字面量/注释、格式说明符（`:.2f`）、`=` 调试语法；标注泛型参数的 scope 细化。
- **Go**：泛型实例化 `Foo[T]` / 类型约束 `~int | string` 的 scope 精化（受 RE2 无 lookahead 限制，做到视觉合理即可）。

---

### U7｜JS/TS 插值内嵌套模板字符串与注释（⬜ S）

**现状缺口**

- 模板插值 `${...}` 状态内不支持反引号：`` `${`${x}`}` `` 的嵌套模板被当普通代码。
- 插值内注释 `/* } */` 的花括号会被误当成对象花括号参与深度计数（当前 `{`/`}` 压栈/pop 逻辑已支持嵌套花括号，但注释/字符串内需先被对应状态消费）。

**做法要点**

- 在 `StateTemplateInterpolation` 中补 `` ^` `` → 推入 `StateStringBacktick`（关闭时自然回到插值状态）。
- 补 `^//` 与 `^/\*` → 推入 `StateMultilineComment`；补普通双/单引号已有。
- TypeScript 通过 `js.GetRules()` 复用规则，改完在 TS 侧补一条继承验证。

**涉及位置**：`language/javascript/rules.go`、`language/javascript/adapter_test.go`、`language/typescript/adapter_test.go`

**验收**：`` `${`inner ${x}`}` ``、`` `${/* } */ obj.a}` ``、`${ "}" }` 的分词边界与插值深度正确。

---

### U8｜Fuzz 回归（⬜ S）

**目标**：为分词器提供低成本的鲁棒性网，防止后续规则/优化引入死循环、panic、丢字符或非确定性。

**做法要点**

- 在根包或 `core` 增加 `FuzzParseLossless`：
  - 语料种子来自 `testdata/golden/*.json`、各语言代表性片段；
  - 对全部内置语言（或随机选语言）执行 `language.Tokenize`，断言：无 panic、拼接 token 文本 == 输入（无损）、两次解析结果相同（确定性）、换行不丢。
- 排查非法 UTF-8、超长行、仅换行/空白、零宽匹配规则等边界。
- CI 普通 `go test` 会跑种子语料；本地可执行 `go test -fuzz=FuzzParseLossless -fuzztime=...` 做探索（不纳入 CI 时长）。

**涉及位置**：`core/` 或根包 `fuzz_test.go`

**验收**：种子全部通过、`go test ./...` / `-race` 全绿；发现并修复至少一类边界问题（若发现）。

---

## P2｜需要小引擎能力或设计确认

### U9｜内嵌语言模式（⬜ L）

**价值最高的一项**：一次引擎能力升级可同时解决 HTML `<script>/<style>`、Markdown fenced code 按语言高亮、PHP `<?php ?>` 与 HTML 双模式，以及未来 JSX/Vue 等模板的基础。

**现状缺口**

- 一个 `TokenizerSpec` 只能跑一份规则表，无法在输入中途切换到另一种语言再切回来。

**设计方向（先写 design note）**

- 在 `TokenizerSpec` / `GrammarRule` 引入“委托/嵌入”概念：外层规则命中后进入嵌入状态，由子 `TokenizerSpec`（或解析器回调）处理 token，直到满足结束条件再回到外层状态。
- 需要考虑：
  - 行/列游标连续；子语言跨行 token 与外层行切分 `SplitTokenByLineBreak` 的协作；
  - 外层扫描结束标记的时机（如 HTML raw text 元素按字面 `</script` 结束，Markdown fence 按结束围栏行，PHP `?>` 回到 HTML）；
  - scope 命名保留子语言后缀（如 `.js`/`.css`），主题解析无需改动；
  - 确定性、缓存 key 不变（语言 ID 仍是最外层语言）；
  - 不支持表驱动纯正则无法表达时，允许少量 Go 回调但不能变成按语言写解析器。
- 分步落地建议：HTML `<script>/<style>` → Markdown fenced code → PHP/HTML 双模式。

**涉及位置**：`core/types.go`、`core/tokenizer.go`、`language/html`、`language/markdown`、`language/php`、`language/manager`（子语言解析入口避免循环依赖）

**验收**：嵌入用例无损且 scope 正确；未嵌入语言 golden 无回归；`-race` 与确定性测试通过。

---

### U10｜歧义上下文启发式（⬜ M）

**现状缺口**

- JS `/` 无法区分正则字面量 `/ab+/g` 与除法 `a / b`，当前正则被拆成操作符+标识符。
- C++/Java/C# 嵌套泛型 `Map<String, List<Integer>>` 只支持单层 `<[^>]*>`，内层 `>` 之后的外层 `>` 成为 operator。

**做法要点**

- JS 正则：需要有限的“前一个有效 token”上下文（`=`、`(`、`,`、`return`、`=>`、`:`、`[`、`!` 等后允许正则；标识符/数字/`)` 后是除法）。可选方案：
  - 外推少量状态（如 global / after-operator / expect-expression），或
  - 在引擎层增加轻量上下文提示（例如规则可声明可接受的前驱 scope 集合），避免每个语言手工状态爆炸。
- 嵌套泛型：仅在“类型上下文”（关键字 `new`/`extends`/`implements`/`instanceof`、已知类型名后等）允许 `<` 进入泛型深度状态，遇到 `>>` 按深度拆分或 pop。
- 接受启发式的残余误差，并在注释/文档中标注“启发式，不保证 100%”；配套回归用例锁定常见模式。

**涉及位置**：`core/types.go`、`core/tokenizer.go`（若需上下文能力）、`language/javascript`、`language/java`、`language/csharp`、`language/cpp`

**验收**：常见 JS 正则（字面量、字符类 `/[/]/`、flag）与除法样例；嵌套泛型 2-3 层样例；其余语言 golden 快照不回归。

---

### U11｜缩进感知规则（⬜ M-L）

**现状缺口**

- YAML block scalar `|` / `>`（`|-`、`|+`、`|2` 等 chomping/indent 指示符）内容应按缩进整体保持字符串 scope，现在被当普通 YAML 行解析。
- Markdown 嵌套列表、多行引用、缩进代码块等依赖行首缩进上下文。

**做法要点**

- 需要让规则能读取/保存“基准缩进”：例如扩展 `DynamicMatch` 相关上下文（传入当前列/行首空白），或在状态参数中保存块起始缩进并在 `DynamicMatch` 中检查后续行缩进是否小于基准。
- YAML 先支持 `|`/`>` 及常见修饰符，再评估复杂键 `?`、多行 plain scalar、`%YAML` 指令。
- Markdown 可先补内联与 fence 内语言（U6/U9），缩进块结构视需求再做。

**涉及位置**：`core/types.go`、`core/tokenizer.go`、`language/yaml/rules.go`、`language/markdown/rules.go`

**验收**：YAML block scalar 含空行/缩进/注释边界；Markdown 嵌套列表与缩进代码；确认不影响现有 golden 与确定性。

---

### U12｜剩余分配优化（⬜ S-M）

**现状（优化后基线，Apple M1 Max / Go 1.26.1）**

- `Parse_JavaScript`：~534 allocs、~67 KB/op（30 行 JS）；`CodeToHtml_LargeJS`：~1730 allocs、~185 KB/op。
- 空输入已是 0 allocs；状态栈拷贝和换行正则已移除。

**可评估点（每项先 pprof / benchmark 再改）**

- `Parse` 行内 token 切片按输入长度预估容量，减少 slice 扩容。
- 检查 empty `TokenStyle{}` / 每 token map 分配是否可延迟或复用；注意不能破坏 `CodeToTokens` 返回值可独立修改的契约。
- `CodeToHtml` 的 `rowsHtml` Builder 预分配估算值；`escapeHtml` 已走快速路径。
- 避免 `styleFor` 每 token 拷贝 map 的方案需要契约权衡（目前不可做，见 low-roi L11）。

**约束**：以 benchmark 收益为准、保持公共 API 与并发语义、不引入共享可变状态；无可测量收益就不合入。

**验收**：`go test -bench=. -benchmem -count=1 ./benchmark/` 对比前后；allocs/B/op 改善且延迟不退化；`-race` 与 golden 全绿；更新 README 性能数据。

---

## P3｜按需求触发

### U13｜新语言按需接入（⬜）

- 候选（仅当实际消费方需要）：Kotlin、Swift、TOML、Dockerfile、Lua、Nginx、GraphQL 等。
- 每种语言新增 `rules.go` / `types.go` / `spec.go` / `adapter.go` / `adapter_test.go`，并补 golden 或 Go 侧自洽快照（无 TS 基准时至少固化 Go 自身 token 流 + 无损性断言）。
- 同步更新 `language/builtins.go`、README/README.zh-CN 语言数量与表格。
- 不为“看起来支持多”批量扩语言（维护成本高，见 low-roi）。

### U14｜超大文件 / 流式高亮（⬜）

- 当前 `>64 KB` 的输入直接不走缓存（避免大对象入缓存），每次仍全量 `Parse`。
- 触发条件：编辑器实时高亮、日志/大文件查看器等明确场景。
- 方向：按行区间增量解析 + 状态快照（保存行首 `ParserContext`），或提供分段 API；需设计状态序列化与缓存键。
- 无真实需求前不做。

### U15｜分发增强（⬜）

- 仅在出现前端消费方时评估：npm 包封装（wasm 二进制 + `wasm_exec.js` + `.d.ts`）、把 `wasm_exec.js` 随仓附带（需固定 Go 版本）、在线演示页。
- 当前文档已说明从 GOROOT 拷贝 `wasm_exec.js`，并已提供 `cmd/wasm/coder-mate.d.ts`。

### U16｜CI Go 版本矩阵（⬜）

- 目前 CI 固定 Go 1.23；建议矩阵加入最新 stable，捕获新版本 vet/test 行为变化。
- 成本很低但会增加 CI 时长；若出现新版本兼容问题再开启也可以。
