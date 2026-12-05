// Syntax colour for a line of code, by the language its file name says. The colours are the theme's --code-* tokens (styles.css).
import hljs from 'highlight.js/lib/common';

// @sort-keys
const BY_EXT: Record<string, string> = {
  cjs: 'javascript',
  cts: 'typescript',
  h: 'c',
  jsx: 'javascript',
  mjs: 'javascript',
  mts: 'typescript',
  tsx: 'typescript',
};

/** The language a path's file is written in, or undefined when none is known. */
export function langOf(path: string): string | undefined {
  const name = path.split('/').pop() ?? '';
  if (name === 'Makefile') return 'makefile';
  if (name === 'Dockerfile') return 'dockerfile';
  const ext = name.includes('.') ? name.split('.').pop()!.toLowerCase() : '';
  const lang = BY_EXT[ext] ?? ext;
  return lang && hljs.getLanguage(lang) ? lang : undefined;
}

/** One line coloured: its HTML, escaped by the highlighter, or null when the language is unknown. */
export function lineHtml(text: string, lang: string | undefined): string | null {
  if (!lang || !text) return null;
  return hljs.highlight(text, { language: lang, ignoreIllegals: true }).value;
}

/** A line of code in its language's colours; plain when the language is unknown. */
export function CodeLine({ text, lang }: { text: string; lang: string | undefined }) {
  return <CodeHtml html={lineHtml(text, lang)} text={text} />;
}

/** A line already coloured (`html`), or its plain `text` when it is not. */
export function CodeHtml({ html, text }: { html: string | null; text: string }) {
  return html === null ? <>{text}</> : <span dangerouslySetInnerHTML={{ __html: html }} />;
}
