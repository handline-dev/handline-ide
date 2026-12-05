// The read-only code view's editor parts: line numbers, the highlighter's colours (the classes ui/code.tsx's diffs use), the line a
// link points at, and find (⌘F, ⌘G). Text can be selected and copied; it is never edited here.
import { defaultKeymap } from '@codemirror/commands';
import { highlightSelectionMatches, searchKeymap } from '@codemirror/search';
import { EditorState, StateField, type Extension, type Text } from '@codemirror/state';
import { Decoration, EditorView, highlightActiveLineGutter, keymap, lineNumbers, type DecorationSet } from '@codemirror/view';
import hljs from 'highlight.js/lib/common';
import { find } from '#src/editor/find.ts';
import { hljsRanges } from '#src/viewer/hljsRanges.ts';

/** Past this many characters a file is shown without colour: the highlighter runs on the whole text at once. */
const MAX_COLOURED = 512 * 1024;

function colours(doc: Text, lang: string): DecorationSet {
  if (doc.length > MAX_COLOURED) return Decoration.none;
  const html = hljs.highlight(doc.toString(), { language: lang, ignoreIllegals: true }).value;
  return Decoration.set(hljsRanges(html).map((r) => Decoration.mark({ class: r.cls }).range(r.from, r.to)));
}

/** The whole text coloured in `lang`, again whenever the text changes (a refresh). */
const syntax = (lang: string) =>
  StateField.define<DecorationSet>({
    create: (s) => colours(s.doc, lang),
    update: (v, tr) => (tr.docChanged ? colours(tr.state.doc, lang) : v),
    provide: (f) => EditorView.decorations.from(f),
  });

const target = Decoration.line({ class: 'cm-code-target' });
/** The line a link pointed at, kept lit while the text around it changes. */
const targetLine = (pos: number) =>
  StateField.define<DecorationSet>({
    create: () => Decoration.set([target.range(pos)]),
    update: (v, tr) => v.map(tr.changes),
    provide: (f) => EditorView.decorations.from(f),
  });

/** Where line `line` starts in `doc`, the last line when the file is shorter. */
export function lineStart(doc: Text, line: number) {
  const n = Math.min(Math.max(line, 1), doc.lines);
  return doc.line(n).from;
}

export function codeExtensions({ lang, doc, line }: { lang?: string; doc: Text; line?: number }): Extension[] {
  return [
    EditorState.readOnly.of(true),
    lineNumbers(),
    highlightActiveLineGutter(),
    find,
    highlightSelectionMatches(),
    keymap.of([...searchKeymap, ...defaultKeymap]),
    ...(lang ? [syntax(lang)] : []),
    ...(line ? [targetLine(lineStart(doc, line))] : []),
  ];
}
