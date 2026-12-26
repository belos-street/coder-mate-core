// Type definitions for the coder-mate WASM JS API (see cmd/wasm/main.go).
// Invalid arguments or unknown ids return an object with an `error` field
// instead of throwing.

export {};

export interface HighlightResult {
  html?: string;
  error?: string;
}

/** 单个原始 token：不含主题内联样式，col 为 1 起始、双端闭合的 UTF-8 字节偏移 */
export interface WasmToken {
  text: string;
  scope: string;
  line: number;
  col: [number, number];
}

export interface TokensResult {
  /** 按行分组的 token 行；每个非末行末尾保留换行 token（\n 或 \r\n） */
  tokens?: WasmToken[][];
  error?: string;
}

export interface ChunkTokensOptions {
  /** 上一分块返回的结束状态（不透明字符串）；省略或空串表示从语言初始状态开始 */
  state?: string;
  /** 本分块首行的全局行号（1 起始），默认 1；用于 token.line 编号 */
  startLine?: number;
}

export interface ChunkTokensResult {
  /** 按行分组的 token 行（与整段分词形状一致） */
  tokens?: WasmToken[][];
  /** 本分块结束时的 FSM 状态编码，传给下一分块的 options.state 可保持跨行状态 */
  state?: string;
  error?: string;
}

export interface HighlighterOptions {
  theme?: string;
  preStyle?: string;
  lineClassPrefix?: string;
}

export interface ThemeInfo {
  id: string;
  displayName: string;
}

export interface LanguageInfo {
  id: string;
  aliases: string[];
}

declare global {
  /** Highlight code with the default highlighter. */
  function coderMateHighlight(code: string, lang: string): HighlightResult;

  const coderMate: {
    /** Create an instance; returns a numeric id or `{ error }` on invalid options. */
    createHighlighter(options?: HighlighterOptions | null): number | HighlightResult;
    highlight(id: number, code: string, lang: string): HighlightResult;
    /** Tokenize code with the default highlighter into rows of raw tokens (theme-independent). */
    codeToTokens(code: string, lang: string): TokensResult;
    /** Tokenize a chunk of code starting from an optional FSM state and return the end state. */
    codeToTokensChunk(code: string, lang: string, options?: ChunkTokensOptions | null): ChunkTokensResult;
    updateTheme(id: number, theme: string): void | HighlightResult;
    dispose(id: number): void | HighlightResult;
    getThemes(): ThemeInfo[];
    getLanguages(): LanguageInfo[];
  };
}
