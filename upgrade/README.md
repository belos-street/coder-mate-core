# Upgrade — 后续迭代升级索引

> 面向维护者与 Agent：记录当前版本之后**值得继续迭代的升级项**，以及**性价比低、建议不做的项**。
> 基线（2026-12-21）：17 语言 / 10 主题；零外部依赖；FSM 分词器支持 `PushStateParam` + `DynamicMatch`；
> 缓存 1024 条 / 4 MB 代码字节 LRU；WASM + `.d.ts`；CI 门禁：gofmt / vet / test / race / WASM build / WASM test / 覆盖率 85%；
> 跨包覆盖率 94.9%；golden 51 fixtures（23 严格逐 token + 26 分歧自洽快照 + 2 scope 映射）。

## 文档

| 文档 | 内容 |
|------|------|
| [roadmap.md](roadmap.md) | 可以继续迭代的升级项：优先级、收益、规模、做法与验收 |
| [low-roi.md](low-roi.md) | 性价比低或当前不建议做的项：理由、替代方案、重新评估的触发条件 |

## 使用原则

- 准备做功能 / 性能 / 规则升级前，先看本目录与 [low-roi.md](low-roi.md)，避免重复评估或做高成本低收益的事。
- **先规则、后引擎、最后才是架构**：能用现有 `GrammarRule` / `PushStateParam` / `DynamicMatch` 解决的，不新增核心机制。
- 约束不变：零外部依赖、输出确定性、线程安全、公共 API 兼容；每项都要有回归测试与对应门禁验证。
- 任务完成后请同步更新本文件与 [roadmap.md](roadmap.md) 的状态。

## 优先级定义

| 级别 | 含义 | 处理方式 |
|:---:|------|----------|
| P1 | 现有引擎能力即可完成，用户可见收益明确 | 可直接排期，按小步原子提交 |
| P2 | 有价值，但需要小引擎能力 / 局部启发式 / 设计确认 | 先写简短 design note，再实现 |
| P3 | 依赖真实需求触发，或收益有限 | 有明确场景再做 |
| 不做 | 高成本低收益，或超出语法高亮器边界 | 见 [low-roi.md](low-roi.md) |

## 一页速览

| 级别 | ID | 项目 | 收益 | 规模 | 状态 |
|:---:|:---:|------|:---:|:---:|:---:|
| P1 | U1 | SQL 方言字符串 / 注释补全（dollar-quote、`''` 转义、`#` 注释、`[ident]`） | 中高 | S-M | ⬜ |
| P1 | U2 | C++/Rust 字符串前缀 + Rust 嵌套块注释 + 生命周期/字符消歧 | 中高 | S-M | ⬜ |
| P1 | U3 | C# 字符串家族（插值字符串、raw string 引号计数） | 高 | M | ⬜ |
| P1 | U4 | PHP heredoc/nowdoc 与复杂字符串插值 | 中高 | S-M | ⬜ |
| P1 | U5 | Bash heredoc / 字符串形式 / 子 shell 状态 | 中高 | M | ⬜ |
| P1 | U6 | 基础规则补漏（HTML/CSS/Markdown/Java/Python/Go） | 中 | S-M | ⬜ |
| P1 | U7 | JS/TS 插值内嵌套模板字符串与注释 | 高 | S | ⬜ |
| P1 | U8 | Fuzz 回归（无损性 / 无 panic / 确定性） | 高 | S | ⬜ |
| P2 | U9 | 内嵌语言模式（HTML `<script>/<style>`、Markdown fenced code、PHP/HTML） | 很高 | L | ⬜ |
| P2 | U10 | 歧义上下文启发式（JS 正则字面量、嵌套泛型类型 scope） | 中高 | M | ⬜ |
| P2 | U11 | 缩进感知规则（YAML block scalar、Markdown 嵌套结构） | 中 | M-L | ⬜ |
| P2 | U12 | 剩余分配优化（benchmark 驱动，保持 API 契约） | 中 | S-M | ⬜ |
| P3 | U13 | 新语言按需接入（Kotlin/Swift/TOML/Dockerfile 等） | 按需 | M/语言 | ⬜ |
| P3 | U14 | 超大文件 / 流式高亮 | 按需 | L | ⬜ |
| P3 | U15 | 分发增强（npm 包、`wasm_exec.js` 随仓、演示页） | 按需 | S-M | ⬜ |
| P3 | U16 | CI Go 版本矩阵（1.23 + stable） | 低 | S | ⬜ |

> 规模为相对量级：S = 小范围规则/单文件级，M = 多文件或新增状态/小引擎能力，L = 核心架构或跨包设计。

## 不做什么（摘要）

- 完整语义解析器 / 类型推导（JS 正则、TS 类型、C++ 模板、Rust 生命周期的 100% 精确消歧）
- 引入 lookahead/backref 正则引擎或重写 FSM 以消除 26 个已知分歧
- 完整预处理器 / 宏展开、完整 Bash grammar、SQL 全方言解析
- 批量扩语言、压榨 WASM 体积、CI benchmark 回归门禁、逐包覆盖率补齐等

完整理由与替代方案见 [low-roi.md](low-roi.md)。
