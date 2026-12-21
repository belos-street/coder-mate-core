# CodeMate Core 多维度 Review 报告

> 审查日期：2026-12-01
> 审查对象：`code-mate-core`（Go + WASM 语法高亮引擎，TS 版复刻），HEAD `9aeef09`
> 审查方法：全量源码静态阅读 + 完整验证套件（vet / test / race / 覆盖率 / gofmt / WASM 构建）+ 多组独立探针实验（临时模块，不侵入仓库）+ 资源实测
> 环境：Go 1.26.5 windows/amd64（CI 门禁为 Go 1.23）
>
> **二次复核（2026-12-01）**：已对照 HEAD `9aeef09` 逐项检查源码，并重跑 `go vet ./...`、`go test -count=1 ./...`、`go test -race -count=1 ./...`、`gofmt -l .` 与 WASM 构建，均通过。另用独立临时模块复现 C1/C2、纠正 JS 续行判断，并验证新增的 H4/M2/C5。
>
> **状态约定**：凡结论成立且需要后续处理的问题均标为 **待修复**；「可选」表示工程改进而非正确性缺陷。H2 的 11.8 GB、H3 的 8.18 秒沿用原报告实测，本次未重复进行高内存/满缓存压测，不冒充二次实测结果。

---

## 一、总体结论

**工程素养显著高于一般个人项目，但存在 2 个服务端投产前必须修复的高危问题，以及 1 个应优先封闭的主题注入面。**

项目的分层设计、确定性保证、测试文化和提交纪律都做得扎实：零外部依赖、94.9% 跨包覆盖率、race 全绿、38 个原子化 conventional commits、10 份 spec 文档。这些是真实的优点，不是表面功夫。

但探针实验证实了三个「注释/文档声称安全、实际不安全」的缺口：

1. **并发首次注册会 panic**（原探针 3 次中 2 次复现）——`manager.go` 注释声称「并发调用安全且幂等」，两者均不成立。**状态：待修复**；
2. **缓存内存上界实测 11.8 GB**——「内存有界」的注释在工程意义上不成立。**状态：待修复**；
3. **自定义主题 style 值可破出 HTML 属性**——形成注入面（内置主题安全）。**状态：待修复**。

作为简历级项目，修复这三项比新增任何功能都更有价值：它们恰好是「能写出来」和「能上生产」的分界线。

### 评分卡

| 维度 | 评分 | 一句话结论 |
|------|:---:|-----------|
| 架构与设计 | 8.5/10 | 分层清晰、FSM 设计干净、主题变体机制优雅 |
| 正确性 | 7/10 | 主路径可靠，嵌套插值与 C 尖括号两处规则缺陷已证实 |
| 并发安全 | 6/10 | 读写路径设计正确，但注册路径有 panic 竞态、主题切换持锁过重 |
| 性能与资源 | 6/10 | 单次高亮很快，缓存内存策略与全量重刷是硬伤 |
| 安全性 | 7.5/10 | 文本/选项转义到位且有测试，主题 style 值是唯一注入面 |
| 测试质量 | 8.5/10 | 断言精确、覆盖真实；golden 弱化分支需补自洽基准 |
| 工程实践 | 8/10 | CI 四道门禁 + 原子提交；缺 WASM 构建门禁 |
| 文档 | 8.5/10 | README/spec/agents.md 完整；个别宣称与实现有漂移 |
| **综合** | **7.5/10** | 修复 P0/P1 关键项后再重新评分更有依据 |

---

## 二、验证基线（全部实测）

| 检查项 | 结果 |
|--------|------|
| `go vet ./...` | ✅ 通过 |
| `go test -count=1 ./...` | ✅ 全部通过（22 个包） |
| `go test -race ./...` | ✅ 全部通过，无数据竞争 |
| `gofmt -l .` | ✅ 无未格式化文件 |
| 覆盖率（包内口径） | 89.3% |
| 覆盖率（`-coverpkg=./...` 跨包口径） | **94.9%** |
| WASM 构建（`GOOS=js GOARCH=wasm`） | ✅ 成功，3.71 MB raw / 1.02 MB gzip |
| golden 基准 | 51 个 fixture 全部通过（断言强度分层，见 §8） |

低覆盖包说明：`language/c`（25%）与 `language/javascript`（14.3%）的包内低覆盖是**统计口径假象**——它们的规则经 `core.Parse` 在根包 golden/adapter 测试中被大量执行；跨包口径下仅剩 `c.ScopeExists`（死代码）与 `javascript.GetRules` 的防御性拷贝分支未覆盖。

---

## 三、架构与设计（8.5/10）

### 优点

- **分层干净**：`core`（FSM 引擎 + 注册表）→ `language/*`（17 份语法规格）→ `theme`（scope→style 解析 + 变体）→ 根包 `highlighter`（缓存 + 渲染）→ `cmd/wasm`（JS 桥）。依赖方向单向，无循环。
- **FSM + push/pop 状态栈**是语法高亮的正确抽象；跨行 token 通过 `SplitTokenByLineBreak` 拆分并持久化状态，CRLF/LF 均处理（`core/tokenizer.go`）。
- **确定性是一等公民**：style map 按 key 排序序列化（`highlighter.go:127`）、语言/主题列表排序输出、2000 次迭代确定性测试。Go map 遍历随机性这个经典坑被系统性地堵住了。
- **主题变体机制优雅**：9 个预设主题通过 12 色 colorMap 替换 Dark+ 基底生成（`theme/presets.go` + `theme/variant.go`），避免了 10 份手写样式表的维护负担。
- **适配器样板已消除**：`core.NewSimpleAdapter` 统一 17 个语言包（提交 `ce47844`），每个语言包只剩 rules/spec/types 三个实质文件。
- **防御性设计到位**：零宽匹配死循环防护（`core/tokenizer.go:214`）、栈底 pop 静默忽略与 TS 对齐、非法 UTF-8 按原字节保留、缓存深拷贝防调用方篡改。

### 问题

| # | 问题 | 位置 | 建议 | 状态 |
|---|------|------|------|------|
| A1 | `GrammarRule.Skip` 是**语义死字段**：CSS 规则显式写了 `Skip: false`，但解析器从不读取。原文「全仓库无任何使用」不准确 | `core/types.go:22`、`language/css/rules.go:43` | 删除字段及该赋值 | 待修复 |
| A2 | `c.ScopeExists` 无调用方（0% 覆盖，grep 证实） | `language/c/types.go:3` | 删除 | 待修复 |
| A3 | `theme.ResolveAlias` 导出但仓库内部不用（`GetTheme` 已内置别名处理） | `theme/registry.go:85` | 未发布可删除；已发布则先评估外部调用方，不应仅因内部未用就认定为死代码 | 待修复（API 取舍） |
| A4 | `theme.DefaultThemeID` 是可变导出 var，理论上可被外部并发改写 | `theme/registry.go:10` | 若不支持自定义默认主题则改为 const；否则需文档化并发约束 | 待修复 |
| A5 | 模块路径 `code-mate-core` 非域名路径，无法作为常规远程模块 `go get`；README 示例被迫用 import alias | `go.mod` | 若开源，改为 `github.com/belos-street/coder-mate-core-go` 之类；本地项目不算缺陷 | 待修复（开源前） |
| A6 | 根包无 package doc 注释（`core/doc.go` 有，根包没有） | `api.go` | 补一行 godoc | 待修复（可选） |

---

## 四、正确性（7/10）

主路径分词无损、行号正确、17 语言规则整体质量不错（Python 的 f-string/三引号/装饰器状态机、JS 的 ES2020 覆盖都看得出打磨痕迹）。但探针证实两处规则缺陷：

### C1【中｜待修复】JS 模板插值不支持嵌套花括号（本次已复现）

`${ {a: 1}.a }` 中，内层 `}` 会提前弹出插值状态，后续 `.a }` 被误判为模板字符串内容：

```text
输入: const s = `${ {a: 1}.a }`;
实际: "}" → punctuation.definition.template-expression.js   ← 内层 } 提前 pop
      ".a }" → string.quoted.backtick.js                    ← 错误：仍在插值内
```

根因：`StateTemplateInterpolation` 的 `^}` 规则无条件 pop（`language/javascript/rules.go:207`），`^\{` 只当普通 operator 不追踪深度。
建议：插值状态内维护花括号深度（`{` 加深、`}` 深度为 0 时才 pop），并补 golden case。是否属于「超越参考实现」需实际核验 TS；原「TS 大概率有同样问题」只是推测，不应作为已证实结论。

### C2【中｜待修复】C 语言比较表达式被误判为尖括号字符串（本次已复现）

```text
输入: if (a < b && c > d) {}
实际: "< b && c >" → string.quoted.angle.c    ← 整段比较被吞成 #include 风格字符串
```

根因：`^<[^>\r\n]+>` 规则在全局状态无条件生效（`language/c/rules.go:21`）。
建议：尖括号字符串仅在 `#include` directive 上下文中匹配（directive 命中后 push 专用状态），全局状态删除该规则。二次复核确认 C++ 已通过 `GrammarStatePreprocessorInclude` 限定该匹配（`language/cpp/rules.go:23,45-50`），没有同类全局误判，可直接参考其结构。

### C3【低｜待修复】非法 UTF-8：token 无损 ≠ HTML 无损（已证实，属宣称漂移）

`matchFallbackToken` 注释承诺「非法 UTF-8 按原字节保留，分词完全无损」——token 层确实如此（探针验证 `a\xffb` 拼接还原）。但 `escapeHtml` 用 `for _, r := range text` 遍历，非法字节被解码为 U+FFFD 后重新编码，**HTML 输出中原始字节丢失**（探针：html 含 U+FFFD、不含 0xff）。

这不一定是缺陷（HTML 里替换非法字节是合理行为），但与「无损」宣称存在口径差。建议在 `escapeHtml` 或 README 明确：无损性保证止于 token 流，HTML 渲染对非法 UTF-8 做 U+FFFD 归一化。

### C4【低】其他规则观察

- **二次复核纠正：原「JS 行续接会被截断为字符串结束」不成立，应从缺陷清单撤销。** `\\.` 虽不直接匹配换行，但 `^.*` 会先消费到行尾，外层 `Parse` 消费换行时保留字符串状态；下一行仍按字符串处理。本次探针输入 `const s = "a\\\nb";`，输出中 `a\\` 与 `b"` 均为字符串 scope，状态没有提前 pop。可改进的是把「反斜杠 + 换行」纳入同一语义 token，并非当前正确性 bug。
- Python 数字规则允许前导 `-`（`a-1` 中 `-1` 整体成数字 token），属常见高亮器取舍，与 TS 一致即可。**状态：无需修复（设计取舍）**。
- `CodeToHtml` 中 token 样式来自 `CodeToTokens` 时刻的主题，而 `preStyle` 取渲染时刻的主题快照（`highlighter.go:249`）——`UpdateTheme` 交错时两者可能来自不同主题。仅外观级不一致，可在文档注明或统一快照时机。**状态：待修复（低优先级）**。

### C5【中｜待修复】C++ / Rust 原始字符串未校验匹配的结束分隔符（本次新增并已复现）

- C++ 开始规则记录不了 `R"delimiter(` 中的 delimiter，结束规则接受任意 `)[^"\r\n\\]{0,16}"`（`language/cpp/rules.go:28,77-80`）。探针 `R"foo(a)bar"b)foo"` 在错误的 `)bar"` 处提前结束，后续内容被拆成普通代码。
- Rust 开始规则接受任意数量的 `#`，结束规则却用 `"#*` 接受任意数量（包括 0 个）的 `#`（`language/rust/rules.go:20,54-57`）。探针 `r##"a"#b"##` 在 `"#` 处提前 pop，而合法终止符应为 `"##`。
- 建议把开始捕获的分隔符/hash 数量存入解析上下文，或引入支持动态终止匹配的专用规则；分别为「内容含较短/错误终止符」补回归测试。该问题同样说明：仅用无捕获语义的 `GrammarRule` 难以表达一类合法语法，不只是 RE2 缺 lookahead 的问题。

---

## 五、并发安全（6/10）

### 做得对的

- 读写路径的锁设计正确：解析在锁外（幂等，允许并发重复解析）、缓存命中/写入/主题切换在锁内、返回前深拷贝（`highlighter.go:197-235`）。
- 注册表用 `sync.RWMutex`，`defaultPreStyle`/`lineClassPrefix` 构造后只读不加锁——注释把保护范围写清楚了，这是好习惯。
- `TestConcurrentHighlighting`（8 goroutine × 50 轮混合读写 + 主题切换）+ 全量 `-race` 通过。

### H1【高｜待修复】并发首次注册 panic（原探针 3 次中 2 次复现）

**这是本次 review 最重要的发现。** 两个缺陷叠加：

1. `core.RegisterLanguage` 用 `reflect.DeepEqual(existing, lang)` 判断「同一适配器重复注册应幂等放行」（`core/registry.go:53`）。但 `simpleAdapter` 含 func 字段，而 **`reflect.DeepEqual` 对非 nil func 永远返回 false**——同一内置适配器第二次注册必然报 "already registered"。
2. `language.EnsureBuiltinsRegistered` 是 check-then-act，检查与注册不在同一临界区（`language/manager.go:8-12`）。两个 goroutine 同时首次调用 → 都看到「未注册」→ 都执行 `RegisterBuiltins` → 第二个撞上缺陷 1 → **panic**。

原探针：清空注册表后 50 个 goroutine 并发调用 `EnsureBuiltinsRegistered()`，3 次运行 2 次 panic（样本仅 3 次，不应把 2/3 当作稳定概率；源码已足以证实竞态）：

```text
panic: language: register built-in "javascript": language id or alias "javascript" is already registered
  language.RegisterBuiltins()  builtins.go:49
  language.EnsureBuiltinsRegistered()  manager.go:10
```

`manager.go` 注释声称「重复注册幂等，并发调用安全」——**两条都不成立**。`NewHighlighter` 内部调用此函数，因此「新进程启动时并发创建多个 Highlighter」这一常见服务端场景即可触发。现有测试未覆盖是因为：`TestRegisterLanguage_Duplicate` 用的 mockAdapter 不含 func 字段，且没有并发首注册用例；`-race` 也抓不到它（这是逻辑竞态，不是数据竞争）。

对照：theme 侧 `RegisterTheme` 用指针同一性判断（`existing != theme`），内置主题是同一指针，因此**重复注册不会 panic**；但其 `EnsureBuiltinsRegistered` 仍是跨多次加锁的 check-then-act，存在 H4 所述的可见性/完整性问题，不能笼统称为「同样结构却安全」。

**修复建议（二次复核修正：两项应协同，而不是任选其一）**：
- `EnsureBuiltinsRegistered` 用包级互斥锁把「完整性检查 + 全量注册」放进同一临界区，保证其他调用方看不到半初始化状态；不要直接使用不可重置的 `sync.Once`，以免破坏 `ResetBuiltins` 测试场景。
- `RegisterLanguage` 的重复注册应基于**适配器身份/稳定注册标识**，让同一内置实例幂等，同时仍拒绝同 ID 的不同实现。原建议「canonical ID 与别名集合一致即视为同一注册」会误放行不同 Parse 实现，甚至覆盖已有适配器，不应采纳。
- 补「清空注册表 + 并发首注册」「直接重复 RegisterBuiltins」「并发注册期间读取所有语言」回归测试。

### H4【中｜待修复】内置注册只检查首项，可能永久缺语言或暴露半初始化状态（本次新增）

`language.EnsureBuiltinsRegistered` 只检查 `builtinLanguages[0]`（JavaScript），存在即跳过全部注册（`language/manager.go:8-12`）。本次探针仅注册 `javascript.Language` 后调用 Ensure，`python` 仍未注册。这意味着：

- 用户预先注册首项 JavaScript、或一次 `RegisterBuiltins` 中途失败，后续 Ensure 不会补齐其余 16 种语言；
- 并发首注册时，另一个 goroutine 可能在 JavaScript 已写入、其余语言尚未写入期间直接返回，随后对 Python 等语言的高亮会暂时报「not registered」；
- 主题侧只检查 `DefaultThemeID`（`theme/presets.go:293-300`）也有同类完整性/可见性问题，只是重复注册因指针同一性而不会 panic。

建议完整性检查覆盖整个内置集合，并与全量注册共用一把包级锁；不要以「第一个项目已存在」代表「全部初始化完成」。

### M3【中｜待修复】主题对象外部可变，现有互斥锁无法覆盖（本次新增）

`GetTheme`/`ListThemes` 返回注册表内部指针，`ResolveTheme`/`UpdateTheme` 也直接保存调用方传入的 `*HighlightTheme`；其中 `Styles` 是可变 map（`theme/registry.go:43-82,96-106`、`highlighter.go:296-312`）。调用方若在渲染期间改写字段或 map，会产生数据竞争，严重时触发 concurrent map read/write；即使在单线程中修改，已缓存的 `styledRows` 也不会同步更新。

建议在注册/解析/切换边界深拷贝并约定返回值只读，或明确不可变契约并提供正式更新接口；补「调用方修改原主题不影响 Highlighter」及 race 测试。

### H3【高→中｜待修复】UpdateTheme 持锁全量重刷（原实测 8.2 秒）

`UpdateTheme` 在互斥锁内对**全部缓存条目**重新 applyThemeStyles（`highlighter.go:307-312`）。实测满缓存（1024 条 × 64KB）下耗时 **8.18 秒**，期间所有 `CodeToTokens`/`CodeToHtml` 全部阻塞。

README 宣称「主题切换 ~100 ns、零分配」——仅在空缓存时成立（`BenchmarkUpdateTheme` 恰好是空缓存）。建议：
- 缓存条目只存 `baseRows` + 主题版本号，读取时惰性重刷（读路径已有 styleCache，成本可控）；
- 或重刷移出锁外做双缓冲交换；
- 至少修正 README 的性能宣称口径。

---

## 六、性能与资源（6/10）

### 优点

- 单次高亮性能真实可信：~5 μs 小表达式、~0.4 ms 30 行 JS，benchmark 可复现且 `ReportAllocs` 齐全。
- 缓存命中路径诚实：README 明说「cache hit ≈ 全管线成本，clone + 重渲染占主导」，没有夸大缓存收益。
- 超长代码（>64KB）不入缓存、空输入 22 ns——边界情况有考虑。

### H2【高｜待修复】缓存内存上界实测 11.8 GB（原实测，结构性风险已复核）

`maxCacheEntries=1024` × `maxCacheableCodeLen=64KB` 的组合，注释称「保证服务端对任意用户输入调用时内存有界」。实测：1024 个互不相同的 ~64KB JS 片段全部入缓存后，**GC 后堆增长 11,785 MB（≈11.5 MB/条）**。

原因：每条缓存同时持有 `baseRows` + `styledRows` 两份 token 流，每个 token 携带独立 style map（hmap + bucket 开销远超 token 结构本身）；64KB 代码可产出数万 token。「有界」在数学上成立，在工程上等于没有——任意用户持续提交不同的大代码片段即可打爆服务端内存。

**修复建议**：条目数上限之外增加**代码字节预算**（按 `len(code)` 记账，超限逐出最旧条目），采用 LRU + 字节预算 + 最大条目数多约束，并只存 `baseRows`（styledRows 惰性生成，与 H3 修复协同）。注意：`len(code)` 预算不是堆内存预算，原建议的 16~32 MB 仍可能因 token/style map 放大到很高的堆占用；最终阈值应由代表性输入的内存 benchmark 校准，文档也不得把它表述为精确堆上界。

### P1【中｜待修复（优化）】分配优化空间（非缺陷，是机会）

- `Parse` 每消费一个 token 都 `newStateStack` 全量拷贝状态栈（`core/tokenizer.go:233/238/245`），即使栈从未变化；`MatchToken` 每次也拷贝 ctx。30 行 JS ≈ 1400 allocs 的主要来源。状态栈在 Parse 内是单所有者，可改为原地 mutate + 仅在 push/pop 时拷贝，预计分配减半以上。
- `escapeHtml` 对纯 ASCII 文本也走 rune 遍历；可先 `strings.IndexAny` 快速路径。
- 每轮循环用 `lineBreakRegex.FindStringIndex` 判断行首换行，可换直接字节检查；原建议只写 `remainingCode[0] == '\n'` 会漏掉 CRLF，必须同时处理 `\n` 与 `\r\n`。
- `cloneTokenStream` 中 `newToken.Col = token.Col` 是冗余赋值（`newToken := token` 已拷贝，`highlighter.go:159`）。

这些属于「锦上添花」，建议在 H2/H3 修复后用 benchmark 验证收益再合入。

### H5【中｜待修复】`parsedStyleCache` 无上限，可绕过高亮缓存限制增长（本次新增）

`parsedStyleCache` 以原始 style 字符串为 key，只在未命中时永久写入，没有逐出或重置（`highlighter.go:37,171-195,219-221,307-312`）。`UpdateTheme` 接受任意 `*HighlightTheme`；在每次切换到唯一样式后至少高亮一个未缓存 token，或对非空主缓存执行切换，就能让 map 持续增长。即使 H2 把主缓存改为字节预算，这条路径仍会保留所有已解析的历史样式。空缓存上仅切换主题不会新增条目，原结论需保留这一触发条件。

建议将解析缓存绑定到有界主题/样式集合，或在主题切换时只保留当前主题派生项并设置容量上限；补高频唯一样式的内存回归测试。

### P2【低｜待修复（优化）】超长代码虽不缓存，仍会先复制进 cache key（本次新增）

`CodeToTokens` 在判断 `len(code) <= maxCacheableCodeLen` 之前无条件执行 `createCacheKey`（`highlighter.go:203,223-232`）。字符串拼接会为任意大输入分配约 `len(lang)+1+len(code)` 的 key，即使该输入最终绝不入缓存。超大代码因此仍产生一次可避免的完整复制和短时内存峰值。

建议在创建 key/查询缓存前先判断长度；超长输入直接走「解析 + 当前主题样式 + 返回」路径，并用大输入 benchmark 验证分配下降。

---

## 七、安全性（7.5/10）

### 做得对的（有测试背书）

- 代码文本经 `escapeHtml` 转义 `& < > " ' \t`，`TestCodeToHtml_HtmlEscaping` 覆盖。
- `preStyle` / `lineClassPrefix` 入属性前经 `escapeHtmlAttr` 转义，`TestCodeToHtml_AttributeInjectionEscaped` 用真实注入载荷断言（提交 `f21e201` 专门修过这个面）。探针复验：`" onmouseover="alert(1)` 被正确转义。
- WASM 侧正常的未知语言/主题等业务错误以 `{error}` 对象返回；但参数类型错误可 panic，见 W1，不能概括为「不向 JS 抛异常」。

### M1【中｜待修复】自定义主题 style 值可破出 style 属性（已证实）

`stringifyInlineStyle` 将 style 的 property/value **原样**拼入 `style="..."`（`highlighter.go:283-285`），不做转义。注册一个恶意主题即可注入：

```go
theme.RegisterTheme(&theme.HighlightTheme{
    ID: "evil", DefaultStyle: `color: red" onclick="alert(1)`, ...})
// 输出: <span style="color: red" onclick="alert(1);">x</span>   ← 属性边界破出
```

威胁模型：内置 10 主题全部安全；风险面是「从用户输入构造主题」的场景（用户自定义配色是合理产品需求），以及 `UpdateTheme(any)` 接受任意 `*HighlightTheme` 的开放 API。一旦服务端把用户提交的配色表喂给 `CreateThemeVariant`/`RegisterTheme`，就是存储型 XSS。

**修复建议**：在 `stringifyInlineStyle`（或 `parseInlineStyle` 入口）对 property/value 做字符白名单校验或转义——至少禁止 `"` `'` `<` `>`，与 `escapeHtmlAttr` 对齐。补一条注入回归测试。这是低成本高收益的加固。

### M2【低｜待修复】`UpdateTheme` 接受 typed-nil 后会在后续高亮 panic（本次新增并已复现）

`ResolveTheme` 对 `*HighlightTheme` 分支不做 nil 检查（`theme/registry.go:96-106`），因此 `var t *HighlightTheme; hl.UpdateTheme(t)` 返回 nil 并把 `currentTheme` 置为 nil；下一次缓存未命中的 `CodeToTokens` 在 `ResolveScopeStyle` 解引用时 panic。本次探针已复现。`RegisterTheme(nil)` 与 `RegisterLanguage(nil)` 也会因直接解引用/调用方法而 panic，属于同一公共 API 边界校验缺口。

建议对 nil 与 typed-nil 明确返回错误，补对应回归测试。该问题不是远程注入面，严重度低于 M1，但不符合返回 `error` 的 API 预期。

### 其他

- WASM JS 桥对参数不做类型校验；其中 `.Int()`/`.Get()` 对错误类型会 panic，不只是 `.String()` 的表示值问题，详见 W1。属可用性/健壮性问题，不宜描述成「所有错误均以 `{error}` 返回」。
- 无网络/文件/命令执行面，依赖为零，供应链风险极低——这是零依赖策略的真实安全红利。

---

## 八、测试质量（8.5/10）

### 优点

- **断言精确**：语言包测试断言完整 token 序列与具体 scope 字符串、主题测试断言具体色值（`#569CD6` vs `#D73A49`），不是「不报错就算过」的形式主义测试（提交 `bf4b7dc` 明确淘汰过形式主义测试）。
- **关键不变量有专属测试**：缓存克隆防篡改、2000 次确定性、属性注入、零宽防护、多字节无损、CRLF 拆分、栈不可变性。
- **golden 基建有工程判断**：`knownDivergences` 对每条分歧写了归因（RE2 无 lookahead 的结构性取舍），`scopeOnlyDivergences` 做映射硬化比对而非一放了之——比「全部 skip」诚实得多。

### M4【中｜待修复】golden 断言强度分层 + README 宣称漂移

51 个 fixture 中：**26 个（51%）** 在 `knownDivergences` 清单内，只断言无损性 + 行号单调，**token 边界/scope 回归在这些 case 上抓不到**；2 个 scope 映射硬化；仅 23 个严格逐 token 比对。

逐条记录分歧并保留无损断言有维护价值，但：
- README 宣称「51 token-stream fixtures verified against the TypeScript reference implementation」——** overstated**，一半 fixture 并未逐 token 验证。建议改为「51 fixtures：23 严格比对 + 26 文档化分歧（无损性回归）+ 2 scope 映射比对」。同一 README 的「producing identical token output」（`README.md:191`）也与 28 个分歧 case 直接冲突，应同步修正。
- 分歧 case 目前只有「无损」这一条底线，建议为它们建立 **Go 侧自洽快照基准**（首次运行固化 Go 自己的 token 流），这样即使与 TS 不同，Go 自身的后续回归也能被抓到。这是把「已知分歧」从免检区变成受控区的关键一步。
- **二次复核纠正归因措辞**：「RE2 不支持 lookahead」是事实，但「等价改写必须吞掉分隔符」「硬约束」过于绝对。通过捕获组拆分、专用 matcher 或后处理仍可保持边界；准确说法应是「当前仅正则 + 单 token 输出的规则模型存在结构性限制」，而非 Go/RE2 无法解决。

### 其他缺口

- H1/H4 的并发首注册与部分初始化场景无测试（见 §5）。**状态：待修复**。
- CI 无覆盖率门禁（覆盖率数据本地可得，门槛可设 85%）。**状态：待修复（可选；阈值应防止把口径变化误当回归）**。
- `theme/darkplus` 包 0% 包内覆盖（经根包间接执行，跨包口径已覆盖，属口径问题非真缺口）。**状态：无需修复**。

---

## 九、工程实践（8/10）

### 优点

- **Git 纪律好**：38 个提交全部 conventional 风格、原子单元（fix/test/refactor/docs 分离），有「断言先行」「分歧归因」这类高质量提交信息。
- **CI 四道门禁**：gofmt / vet / test / race（`.github/workflows/ci.yml`），与 agents.md 宣称一致。
- **文档体系完整**：agents.md 入口 + 需求索引 + 10 份 spec + 实现计划，且提交 `0a5b963` 专门校准过文档漂移——文档维护意识在个人项目里少见。
- `.gitignore` 正确覆盖覆盖率产物；LF 行尾统一（`.gitattributes`）。

### 问题

| # | 问题 | 建议 | 状态 |
|---|------|------|------|
| E1【中】 | **CI 不构建 WASM 目标**——`cmd/wasm` 带 `js && wasm` build tag，普通 `go test ./...` 完全不编译它，WASM 入口可以悄悄坏掉而 CI 全绿 | 加一步 `GOOS=js GOARCH=wasm go build ./cmd/wasm/`（初次及二次复核均手动验证当前可构建） | 待修复 |
| E2【低】 | CI 固定 Go 1.23，go.mod 1.23.5，README benchmark 数据来自 1.26.5 | 无实质风险；建议 CI 矩阵加一个最新稳定版，benchmark 注明工具链版本（已注明） | 待修复（可选） |
| E3【低】 | `testdata/golden/dump.ts` 依赖外部 TS 仓库 + bun 才能再生成 golden | 注释已写明生成命令，可接受；建议在 spec 08 固化「再生成流程」并记录参考实现版本/commit | 待修复（可选） |
| E4【低】 | 无 golangci-lint（仅 vet） | 零运行时依赖不等于 CI 不能引入 lint 工具，但 vet + gofmt 已覆盖主要面；按维护收益决定 | 待修复（可选） |

---

## 十、WASM 与分发（7.5/10）

- 构建通过，产物 **3.71 MB raw / 1.02 MB gzip**；`-ldflags="-s -w"` 仅减 1.7%（体积主体是 runtime + regexp + reflect，strip 不是杠杆）。若在意浏览器加载，可评估 `wasm-opt -Oz`（Binaryen）或 TinyGo，但后者与标准库 regexp 的兼容性需验证——当前体积对「浏览器端高亮」场景可接受，gzip 后 1 MB 属合理量级。
- 多实例 API（create/highlight/updateTheme/dispose/getThemes/getLanguages）设计完整，`dispose` 正确释放 map 引用；全局 `js.FuncOf` 回调与进程同生命周期，不 Release 是合理的。
- `select{}` 保活是标准做法；`nextID` 单调递增无溢出顾虑。
- 缺口：仓库不附带 `wasm_exec.js`（需用户从 GOROOT 拷贝，README 已提示）。**状态：待修复（分发改进）**。
- JS API 无 TypeScript 类型声明文件——对「给前端同事用」的定位，补一份 `coder-mate.d.ts` 是低成本高感知的改进。**状态：待修复（可选）**。

### W1【中｜待修复】WASM 参数类型错误会 panic，原报告低估为「健壮性小问题」（本次新增）

`jsHighlight`/`jsUpdateTheme`/`jsDispose` 对 id 直接调用 `Value.Int()`，`jsCreateHighlighter` 对任意非 null/undefined 参数调用 `Value.Get()`（`cmd/wasm/main.go:56-69,82-88,105-110,127-135`）。Go 标准库明确规定：Int 的输入不是 JS number、Get 的接收者不是对象时会 panic。因此字符串 id、Symbol id 或数值 options 等普通误用都可能绕过 `{error}` 返回路径并抛出 Go panic，影响整个 WASM 实例。

建议在所有导出入口检查参数个数、`js.Type`、id 范围与 options 类型，对无效输入统一返回 `{error}`；同时补 WASM 侧测试或浏览器集成测试。原「无类型校验属小问题」应升级为本项，但无需定性为安全漏洞。

---

## 十一、问题清单汇总（按优先级）

| 级别 | 编号 | 问题 | 位置 | 状态 |
|:---:|:---:|------|------|:---:|
| 🔴 P0 | H1 | 并发首次注册 panic（DeepEqual func 陷阱 + check-then-act） | `core/registry.go:53`、`language/manager.go:8` | 待修复（探针证实） |
| 🔴 P0 | H2 | 缓存原实测 11.8 GB，条目数策略不足以控制堆占用 | `highlighter.go:15-22,224-232` | 待修复（原实测 + 静态复核） |
| 🟠 P1 | H3 | UpdateTheme 持锁全量重刷，满缓存原实测 8.2 s 阻塞 | `highlighter.go:296-315` | 待修复（原实测 + 静态复核） |
| 🟠 P1 | H4 | 内置语言/主题只检查首项，存在缺失与半初始化可见性 | `language/manager.go:8-12`、`theme/presets.go:293-300` | 待修复（本次探针证实） |
| 🟠 P1 | H5 | parsedStyleCache 随唯一自定义样式无限增长 | `highlighter.go:37,171-195` | 待修复（静态证实） |
| 🟠 P1 | M1 | 自定义主题 style 值破出属性 → HTML 注入 | `highlighter.go:127-151,283` | 待修复（探针证实） |
| 🟠 P1 | M3 | 外部可修改主题指针/map，绕过锁并造成缓存陈旧 | `theme/registry.go`、`highlighter.go:296-315` | 待修复（静态证实） |
| 🟠 P1 | M4 | golden 51% 弱化断言 + README 两处一致性宣称漂移 | `golden_test.go:42-73`、`README.md:18,191` | 待修复（静态证实） |
| 🟠 P1 | E1 | CI 缺 WASM 构建门禁 | `.github/workflows/ci.yml` | 待修复（静态证实） |
| 🟡 P2 | C1 | JS 模板插值嵌套花括号提前 pop | `language/javascript/rules.go:205-253` | 待修复（本次复现） |
| 🟡 P2 | C2 | C 比较表达式误判尖括号字符串 | `language/c/rules.go:21` | 待修复（本次复现） |
| 🟡 P2 | C5 | C++/Rust 原始字符串结束分隔符不匹配开始分隔符 | `language/cpp/rules.go:28,78`、`language/rust/rules.go:20,55` | 待修复（本次复现） |
| 🟡 P2 | C3 | 非法 UTF-8 在 HTML 层被 U+FFFD 归一化（宣称口径差） | `highlighter.go:52-74` | 待修复（文档口径） |
| 🟡 P2 | M2 | typed-nil 主题导致后续高亮 panic | `theme/registry.go:96-106`、`highlighter.go:296-315` | 待修复（本次复现） |
| 🟡 P2 | W1 | WASM 错误参数类型经 Int/Get 触发 panic | `cmd/wasm/main.go:56-69,82-88,105-135` | 待修复（静态证实） |
| 🟡 P2 | A1-A4 | 语义死字段、未调用 API、可变默认主题 ID | 见 §3 | 待修复（A3 需先评估兼容性） |
| 🟡 P2 | P2 | 超长代码仍先复制为 cache key | `highlighter.go:203,223-232` | 待修复（优化） |
| ⚪ P3 | P1 | 状态栈逐 token 拷贝等分配优化 | `core/tokenizer.go` | 待修复（优化，先做 benchmark） |
| ⚪ P3 | A5/A6/E2-E4 | 模块路径、根包 godoc、CI 版本矩阵、golden 再生成文档 | 见 §3/§9 | 待修复（可选/发布前） |
| ⚪ P3 | — | `.d.ts`、`wasm_exec.js` 分发；`cloneTokenStream` 冗余赋值 | `cmd/wasm/main.go`、`highlighter.go:159` | 待修复（可选） |

### 建议修复顺序

1. **H1 + H4**（适配器身份幂等 + 全量原子注册 + 并发/部分初始化回归测试）——同时消除 panic、缺语言和半初始化可见性；
2. **H2 + H3 + H5 + P2 协同**（多重缓存预算 + 只存 baseRows + 惰性重刷 + 样式缓存有界 + 超长输入跳过 key）——一次设计调整覆盖主要内存与锁阻塞路径；
3. **M1 + M3 + M2**（style 值校验/转义、主题不可变边界、nil 校验及测试）——低成本封闭注入与主题相关 panic/竞态；
4. **E1 + M4**（CI 加 WASM 构建，修正 README 两处宣称，建立 Go 侧自洽快照）；
5. **C1/C2/C5** 规则修复并补回归 case；若参考实现也存在同问题，可注明「有意修正」，不应在未核验参考实现时直接宣称全面超越；
6. **W1** 与其余 P2/P3 按原子提交分批清理。

---

## 十二、修复 TODO（分批执行）

> **执行约定**：每批独立交付、独立验证；批内按原子单元提交（先单测通过 → review → 提交）。上一批「验证门禁」全部勾选后再进入下一批。批次顺序与 §11「建议修复顺序」一致。
> **状态标记**：⬜ 未开始 / 🔄 进行中 / ✅ 已完成。每批完成后勾选门禁并在「进度总览」记录 commit。
> **范围纪律**：每批只做本批清单内的事，不提前实现后续批次范围；可选/发布前项单独标注，不阻塞主线。

### 批次 1｜注册路径并发安全（P0）✅

对应：**H1、H4、I1** ｜ 依赖：无（首批） ｜ 完成提交：`2a121b9`（core）、`ac54ae4`（language/theme）
目标：消除并发首注册 panic、内置集合缺失与半初始化可见性。

任务：
- [x] `core.RegisterLanguage` 幂等判断改为适配器身份/稳定注册标识——同一实例幂等放行、同 ID 不同实现仍拒绝；移除对含 func 适配器的 `reflect.DeepEqual`
- [x] `language.EnsureBuiltinsRegistered`：包级锁内「全量完整性检查 + 注册」原子化；检查覆盖整个 `builtinLanguages` 而非首项
- [x] `theme.EnsureBuiltinsRegistered`：同样原子化 + 全量完整性检查（覆盖 10 主题而非仅 `DefaultThemeID`）
- [x] 兼容 `ResetBuiltins`/`ClearRegistry` 测试场景（不用不可重置的 `sync.Once`）
- [x] 回归测试：清空 + 并发首注册、直接重复 `RegisterBuiltins`、仅注册首项后 Ensure 补齐、并发注册期间读取全部语言/主题
- [x] **I1**：完整性检查升级为实例身份 + 别名核对（语言）/内置指针核对（主题）；Ensure 改容忍式注册（`RegisterLanguagesAbsent`/`registerThemesAbsent`），尊重调用方预注册的自定义适配器（不覆盖、不 panic）；公开 `RegisterBuiltins`/`RegisterBuiltInThemes` 保持严格语义；收窄注释

验证门禁：
- [x] `go test -race ./...` 全绿（全套 20 轮、注册相关 100 轮均通过）
- [x] 探针 P10（50 goroutine 并发首注册）多轮无 panic
- [x] 探针 V4（部分初始化）python 可补齐
- [x] I1 边界探针：自定义 javascript/github-light 保留、python/dracula 补齐、js 别名按预期缺失

实际提交单元：`fix(core)` 身份幂等 + 原子/容忍式批量注册 ／ `fix(language,theme)` 完整性检查与尊重自定义的原子补齐（测试随各笔提交）

### 批次 2｜缓存与主题切换资源治理（P0/P1）✅

对应：**H2、H3、H5、P2** ｜ 依赖：批次 1
目标：缓存堆占用有界、主题切换不再持锁全量重刷、样式缓存有界、超长输入零冗余复制。
前置：本批涉及缓存策略设计（预算口径／逐出策略／惰性重刷），先写简短 design note 确认再编码（spec-first）。

**Design note（2026-12-02）**

数据结构：
- `cachedEntry` 只存 `baseRows` + `codeBytes` + LRU 链表元素指针，**删除 `styledRows`**（内存约减半，主题切换无需重刷）。
- `highlighter` 增加 `lru *list.List`（`container/list`，零依赖）与 `cacheBytes` 记账；常量 `maxCacheBytes`（待校准）、保留 `maxCacheEntries=1024`、`maxCacheableCodeLen=64KB`。
- 新增 `themeState{theme; mu sync.RWMutex; parsed map[string]core.TokenStyle}`；`highlighter.current *themeState`。`UpdateTheme` 仅替换指针（**O(1)**，不重刷缓存）→ H3；旧 `themeState` 随读者释放被 GC，`parsed` 天然只保留当前主题派生项 → H5。

读路径 `CodeToTokens`：
- 超长输入（`>maxCacheableCodeLen`）：**不建 key、不查/写缓存**，直接 parse + 当前 themeState 样式化返回 → P2。
- 命中：h.mu 内移到 LRU 队首、取 `baseRows` 与 `current` 快照 → 解锁 → **锁外**样式化 → 返回新建流（无需 clone）。
- 未命中：锁外 parse → h.mu 内插入并按「字节预算 + 条目数」从队尾 LRU 逐出 → 解锁 → 样式化返回。
- 样式化经 `themeState.mu`（RWMutex，读多写少）查/填 `parsed`；`baseRows` 创建后不可变，锁外读安全。

逐出：插入前若 `cacheBytes+len(code) > maxCacheBytes` 或 `len(cache) >= maxCacheEntries`，从队尾逐出直至满足；64KB 上限保证单条不会超预算。

校准与验证：用 token 密集 worst-case 实测 baseRows-only 放大系数，选定 `maxCacheBytes` 使 worst-case 堆占用落在低百 MB 量级，记录新实测替换 11.8 GB 口径；benchmark 覆盖满缓存 UpdateTheme（应 ~O(1)）、cache hit、parallel、大输入分配；门禁 gofmt/vet/test/race + 确定性 + 新增「预算逐出／主题切换惰性／超长短路」回归测试。

兼容与范围：公共 API 不变（不新增 Options）；输出确定性不变；`CodeToHtml` preStyle 快照时机（C4）不在本批范围。

任务：
- [x] 缓存改多重约束：代码字节预算 + LRU + 最大条目数；阈值由代表性输入内存 benchmark 校准（不得宣称为精确堆上界）
- [x] 缓存条目只存 `baseRows`，`styledRows` 读取时惰性生成（带主题版本号）
- [x] `UpdateTheme` 不再锁内全量重刷（惰性／双缓冲）
- [x] `parsedStyleCache` 有界：绑定当前主题派生项，或设容量上限／切换时清理
- [x] 超长输入（`>maxCacheableCodeLen`）在 `createCacheKey` 前短路，直接解析 + 样式 + 返回
- [x] 内存／延迟 benchmark：1024×64KB 堆占用受控、满缓存 `UpdateTheme` 延迟显著下降

验证门禁：
- [x] `go test -race ./...` 全绿；确定性测试仍通过（缓存/主题相关 5 轮 race 复验通过）
- [x] 内存 benchmark 复测堆占用有界：**worst-case 228.7 MB**（原 11.8 GB，约 51× 下降；4MB 代码字节预算，放大系数 ~57×）
- [x] 满缓存 `UpdateTheme` 延迟 benchmark：**~170 ns/op、O(1)**（原 8.18 s）；cache hit 130 µs（原 221 µs）、parallel 71 µs（原 86 µs）

校准结论：`maxCacheBytes = 4MB`（用户选定「均衡」档）经 worst-case 实测落在低百 MB 目标内，予以保留；注释明确其为代码字节预算而非精确堆上界。

过程记录：字节预算回归测试初版真实解析 >4MB 代码，在 race 插桩下耗时数百秒触发测试超时；改为对 `evictLocked` 注入合成条目验证预算不变量（零解析开销），真实路径记账一致性由 LRU 测试覆盖。属测试设计问题，非产品缺陷。

实际提交单元：`refactor(highlighter)` baseRows-only + LRU 字节预算 + themeState 惰性样式化 + 超长短路（`5222bbd`）／ `test(benchmark)` 满缓存/超长 benchmark（`d157649`）。README 性能口径刷新归批次 4。

### 批次 3｜主题边界加固（P1/P2）✅

对应：**M1、M3、M2** ｜ 依赖：批次 2 ｜ 完成提交：`1b99bfc`（core）、`b66184d`（theme）、`cf7ba62`（highlighter + 根包回归）
目标：封闭 style 注入面、主题不可变边界、nil/typed-nil 校验。

任务：
- [x] `stringifyInlineStyle`/`parseInlineStyle` 对 property/value 校验或转义（至少禁 `"` `'` `<` `>`，与 `escapeHtmlAttr` 对齐）
- [x] 主题不可变边界：`RegisterTheme`/`ResolveTheme`/`UpdateTheme` 深拷贝入参；`GetTheme`/`ListThemes` 返回只读契约（或防御拷贝）
- [x] `ResolveTheme`/`RegisterTheme`/`RegisterLanguage` 对 nil 与 typed-nil 返回错误而非 panic
- [x] 回归测试：style 注入载荷不破出属性、调用方修改原主题不影响 Highlighter（含 race）、nil/typed-nil 返回 error

验证门禁：
- [x] `go test -race ./...` 全绿（注册/主题相关 5 轮 race 复验通过）
- [x] 探针 P5 注入不再破出（`style-attr breakout: false`）；V5/V6 nil 返回 error 且不再 panic

实现要点与契约变更：
- theme 注册表改为「深拷贝快照（`themeRegistry`）+ 源指针身份表（`themeSources`）」：既隔离调用方后续修改，又保留批次 1/I1 的指针身份幂等与判重语义；`GetTheme`/`ListThemes`/`ResolveTheme` 一律返回防御拷贝；`ResolveScopeStyle(nil)` 返回空串不再 panic。
- `stringifyInlineStyle` 对 property/value 走 `escapeHtmlAttr`（浏览器解码后 CSS 语义不变）。
- core 新增 `isNilAdapter`（含 typed-nil），`RegisterLanguage(s)` 返回错误、`RegisterLanguagesAbsent` 跳过。
- **契约变更**：`ResolveTheme(*HighlightTheme)` 不再返回同一指针；`GetTheme`/`ListThemes` 返回拷贝。已同步更新 `TestResolveTheme_Pointer` 与 `TestEnsureBuiltinsRegistered_RespectsCustomTheme`（改为按内容断言）。
- **review 后 minor 1**：同指针重注册改为幂等空操作（`RegisterThemes`/`registerThemesAbsent` 均跳过写入，不刷新既有快照），与不可变目标一致；注释语义同步修正，并补 `TestRegisterTheme_SamePointerDoesNotRefreshSnapshot` 固化。
- **review 后 minor 2**：根包三个新测试（evil-style / iso-theme / iso-race）补 `t.Cleanup` 恢复内置注册表基线，消除包级残留。

实际提交单元：`fix(core)` 语言 nil 校验（`1b99bfc`）／ `fix(theme)` 不可变边界与 nil 校验（`b66184d`）／ `fix(highlighter)` style 值转义 + 根包注入/隔离/nil 回归（`cf7ba62`）。提交顺序按依赖排列（根包测试依赖 theme 快照语义，随注入修复同行）。

### 批次 4｜工程门禁与文档校准（P1）✅

对应：**E1、M4**（含 README 两处漂移） ｜ 依赖：无强依赖（建议在批次 5 前落地快照基建） ｜ 完成提交：`8dab714`（ci）、`20a2e23`（docs）、`cebabc2`（test golden）
目标：WASM 纳入 CI、一致性宣称与实现对齐、分歧 case 受控。

任务：
- [x] CI 增加 `GOOS=js GOARCH=wasm go build ./cmd/wasm/` 门禁
- [x] README 修正「51 fixtures verified」为分层口径（23 严格 + 26 分歧无损 + 2 scope 映射）
- [x] README 修正「producing identical token output」（`README.md:191`）与 28 分歧 case 的冲突
- [x] README 性能口径刷新（批次 2 引起）：UpdateTheme 空/满缓存 ns 与 allocs（现 ~323/170 ns、4 allocs，非「~100 ns、zero allocations」）、cache hit/parallel 新数值、移除「token clone」表述
- [x] 为 `knownDivergences` case 建立 Go 侧自洽快照基准（固化 Go 自身 token 流，抓后续回归）
- [x] （可选）CI 覆盖率门禁，阈值防止把口径变化误当回归

验证门禁：
- [x] CI 全绿含 WASM 构建（本地等价执行全绿：gofmt / vet / test / race / WASM 构建 / 覆盖率 93.6% ≥ 85%；远程 Actions 待推送后生效）
- [x] golden 自洽快照稳定、严格 case 无回归

实现要点：
- CI 新增 `wasm build` 与 `coverage gate`（`-coverpkg=./...` 跨包口径，阈值 85%，当前 93.6%，避免包内口径假象误报）。
- README 性能块改为 Apple M1 Max（macOS，Go 1.26.1，GOMAXPROCS=10）实测并补充 `UpdateTheme_WarmCache` / `CodeToHtml_Oversized`；**注意批次 3 深拷贝主题快照后 UpdateTheme 实测为 ~20.8 µs / 15.8 µs、37,392 B、14 allocs/op（两次切换），仍 O(1) 不随缓存规模增长**，批次 2 记录的 ~323/170 ns、4 allocs 已过期，以新实测为准。JS vs Go WASM 对比表保留原 i7-12700 / Windows / Go 1.26.5 环境说明，避免与基准块混淆。
- Go 侧自洽快照存于 `testdata/golden-go/<lang>-<case>.json`（26 份，复用 `goldenCase` 结构）；`TestGoldenGoSelfSnapshot` 严格比对 text/scope/line，并校验快照 code 与 fixture 一致、`knownDivergences`/fixture/快照三者双向完整（无缺失、无残留）。重新生成：`UPDATE_GOLDEN=1 go test -run TestGoldenGoSelfSnapshot .`。已用注入 scope 的临时篡改验证失败路径（CI 能抓到回归）。

实际提交单元：`ci` WASM + 覆盖率门禁（`8dab714`）／ `docs` README 一致性与性能校准（`20a2e23`）／ `test(golden)` Go 侧自洽快照（`cebabc2`）。

### 批次 5｜语言规则正确性（P2）⬜

对应：**C1、C2、C5、C3**（文档口径） ｜ 依赖：批次 4
目标：修复嵌套插值、C 尖括号误判、原始字符串分隔符校验。

任务：
- [ ] C1：JS 模板插值状态维护花括号深度（`{` 加深、`}` 深度 0 才 pop）
- [ ] C2：C 尖括号字符串限定到 `#include` 上下文（参考 cpp `GrammarStatePreprocessorInclude` 结构）
- [ ] C5：C++/Rust 原始字符串结束分隔符匹配开始分隔符（上下文存 delimiter/hash 数，或专用 matcher）
- [ ] C3：在 `escapeHtml`/README 明确「无损止于 token 流，HTML 对非法 UTF-8 做 U+FFFD 归一化」
- [ ] 各补回归/golden case；宣称「超越参考实现」前先核验 TS 是否同问题

验证门禁：
- [ ] `go test -race ./...` 全绿；golden 无回归
- [ ] 探针 V2/V3（C5）及 C1/C2 复现输入修复后分词正确

建议提交单元：`fix(javascript)` 嵌套插值 ／ `fix(c)` 尖括号上下文 ／ `fix(cpp+rust)` 原始字符串分隔符 ／ `docs` UTF-8 口径 ／ `test` 回归 case

### 批次 6｜WASM 健壮性与清理（P2/P3）⬜

对应：**W1、A1–A6、P1** 及其余可选 ｜ 依赖：批次 1–5 主体完成后收尾
目标：WASM 参数校验、死代码清理、分配优化、分发改进。

任务：
- [ ] W1：所有导出入口校验参数个数／`js.Type`／id 范围／options 类型，无效输入统一 `{error}`
- [ ] A1：删除 `GrammarRule.Skip` 字段及 `language/css/rules.go:43` 赋值
- [ ] A2：删除 `c.ScopeExists`
- [ ] A3：`ResolveAlias` 先评估外部调用方再决定删除/降级（已发布需兼容评估）
- [ ] A4：`DefaultThemeID` 改 const（或文档化并发约束）
- [ ] P1：状态栈原地 mutate（仅 push/pop 拷贝）、`escapeHtml` ASCII 快速路径、行首换行字节检查（同时处理 `\n` 与 `\r\n`）、`cloneTokenStream` 冗余赋值；先 benchmark 验证收益
- [ ] （可选/发布前）A5 模块路径、A6 根包 godoc、`.d.ts`、`wasm_exec.js` 分发、E2–E4

验证门禁：
- [ ] vet／test／race／gofmt／WASM 构建全绿
- [ ] 分配优化 benchmark 收益为正
- [ ] WASM 错误参数返回 `{error}` 而非 panic

建议提交单元：`fix(wasm)` 参数校验 ／ `refactor` 死代码清理 ／ `perf` 分配优化 ／ `chore` 分发与文档（可选）

### 进度总览

| 批次 | 范围 | 优先级 | 状态 | 完成 commit |
|:---:|------|:---:|:---:|------|
| 1 | H1+H4+I1 注册并发安全 | P0 | ✅ | `2a121b9` / `ac54ae4` |
| 2 | H2+H3+H5+P2 资源治理 | P0/P1 | ✅ | `5222bbd` / `d157649` |
| 3 | M1+M3+M2 主题边界 | P1/P2 | ✅ | `1b99bfc` / `b66184d` / `cf7ba62` |
| 4 | E1+M4 门禁与文档 | P1 | ✅ | `8dab714` / `20a2e23` / `cebabc2` |
| 5 | C1+C2+C5+C3 规则正确性 | P2 | ⬜ | — |
| 6 | W1+A1–A6+P1 健壮性清理 | P2/P3 | ⬜ | — |

---

## 附录：探针实验方法

所有探针在独立临时模块（`replace code-mate-core => 本仓库`）中运行，不修改仓库任何文件：

| 探针 | 验证内容 | 结果 |
|------|---------|------|
| P1 | 同一内置适配器二次注册 | ❌ 报 already registered（幂等性不成立） |
| P2 | `${ {a:1}.a }` 嵌套插值 | ❌ 内层 `}` 提前 pop（二次复核再次复现） |
| P3 | C `a < b && c > d` | ❌ 误判尖括号字符串（二次复核再次复现） |
| P4 | `a\xffb` token/HTML 无损性 | token ✅ / HTML ❌（U+FFFD） |
| P5 | 恶意主题 style 值 | ❌ 属性破出注入成立 |
| P6 | preStyle 注入载荷 | ✅ 正确转义 |
| P7 | 零宽规则死循环防护 | ✅ 兜底生效 |
| P8 | UpdateTheme 未知主题 | ✅ 返回错误（文档化行为） |
| P9 | 空输入/换行行结构 | ✅ 符合预期 |
| P10 | 50 goroutine 并发首注册 × 3 轮 | ❌ 原探针 3 轮中 2 轮 panic（样本量不代表稳定概率） |
| 内存实测 | 1024 × 64KB 入缓存 | 原实测堆增长 11,785 MB，填充 52 s（二次复核未重跑） |
| 主题切换实测 | 满缓存 UpdateTheme | 原实测 8.18 s（持锁；二次复核未重跑） |
| P11（二次） | JS 字符串反斜杠 + 换行续接 | ✅ 状态未提前 pop；原 C4 缺陷结论撤销 |
| P12（二次） | 仅预注册 JavaScript 后 EnsureBuiltinsRegistered | ❌ Python 仍未注册，证实 H4 |
| P13（二次） | typed-nil `*HighlightTheme` 传给 UpdateTheme | ❌ Update 返回 nil，后续高亮 nil pointer panic，证实 M2 |
| P14（二次） | C++ `R"foo(a)bar"b)foo"` | ❌ 在错误的 `)bar"` 处提前结束，证实 C5 |
| P15（二次） | Rust `r##"a"#b"##` | ❌ 在较短的 `"#` 处提前结束，证实 C5 |

*二次复核修订完*
