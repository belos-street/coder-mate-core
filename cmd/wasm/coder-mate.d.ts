// Type definitions for the coder-mate WASM JS API (see cmd/wasm/main.go).
// Invalid arguments or unknown ids return an object with an `error` field
// instead of throwing.

export {};

export interface HighlightResult {
  html?: string;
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
    updateTheme(id: number, theme: string): void | HighlightResult;
    dispose(id: number): void | HighlightResult;
    getThemes(): ThemeInfo[];
    getLanguages(): LanguageInfo[];
  };
}
