// The editor's parts, and the light on what came in from elsewhere.
import { collab } from '@codemirror/collab';
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { markdown, markdownLanguage } from '@codemirror/lang-markdown';
import { searchKeymap } from '@codemirror/search';
import { StateEffect, StateField, type Extension } from '@codemirror/state';
import { Decoration, EditorView, keymap, placeholder, type DecorationSet } from '@codemirror/view';
import { toggleWrap } from '#src/editor/commands.ts';
import { find } from '#src/editor/find.ts';
import { livePreview } from '#src/editor/livePreview.ts';

// What came in from elsewhere is lit for a moment where it landed.
export const flash = StateEffect.define<{ from: number; to: number }[]>();
const TYPED = ['input', 'delete', 'undo', 'redo', 'move'];
export const unflash = StateEffect.define<null>();
const lit = Decoration.mark({ class: 'cm-md-incoming' });
const flashes = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(v, tr) {
    let d = v.map(tr.changes);
    for (const e of tr.effects) {
      if (e.is(flash)) d = d.update({ add: e.value.filter((r) => r.to > r.from).map((r) => lit.range(r.from, r.to)) });
      if (e.is(unflash)) d = Decoration.none;
    }
    return d;
  },
  provide: (f) => EditorView.decorations.from(f),
});

/** The editor's parts: collab from `version` as `me`, its own undo, Markdown with the live preview, find (⌘F), and the keys. */
export function editorExtensions({
  hint,
  version,
  me,
  onEdit,
  onSave,
}: {
  hint: string;
  version: number;
  me: string;
  onEdit: () => void;
  onSave: () => void;
}): Extension[] {
  return [
    collab({ startVersion: version, clientID: me }),
    history(),
    markdown({ base: markdownLanguage }),
    livePreview(),
    flashes,
    placeholder(hint),
    EditorView.lineWrapping,
    find,
    keymap.of([
      {
        key: 'Mod-b',
        run: (v) => {
          toggleWrap(v, '**');
          return true;
        },
      },
      {
        key: 'Mod-i',
        run: (v) => {
          toggleWrap(v, '*');
          return true;
        },
      },
      // Saving is automatic; ⌘S sends at once instead of waiting.
      {
        key: 'Mod-s',
        run: () => {
          onSave();
          return true;
        },
        preventDefault: true,
      },
      ...searchKeymap,
      ...historyKeymap,
      ...defaultKeymap,
      indentWithTab,
    ]),
    EditorView.updateListener.of((u) => {
      if (u.docChanged && u.transactions.some((t) => TYPED.some((kind) => t.isUserEvent(kind)))) onEdit();
    }),
  ];
}
