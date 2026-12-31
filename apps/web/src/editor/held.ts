// An editor's state, carried on when its view goes: what is unsent as a tab closes is still sent, and laid over what is newer.
import type { EditorState, Transaction } from '@codemirror/state';
import type { EditorView } from '@codemirror/view';
import { flash, unflash } from '#src/editor/extensions.ts';

/** Lit updates fade after this long. */
const FADE_MS = 1600;

export type Held = ReturnType<typeof held>;

export function held(current: () => EditorView | null) {
  let kept: EditorState | null = null;
  let fade: ReturnType<typeof setTimeout> | undefined;
  return {
    state: () => kept ?? current()?.state ?? null,
    /** Called before the view is destroyed. */
    detach() {
      kept = current()?.state ?? null;
      clearTimeout(fade);
    },
    /** `tr` made on `state()`; `far`, someone else's, is lit where it lands. */
    apply(tr: Transaction, { far }: { far: boolean }) {
      if (kept) return void (kept = tr.state);
      const v = current();
      if (!v) return;
      if (!far) return v.dispatch(tr);
      const landed: { from: number; to: number }[] = [];
      tr.changes.iterChangedRanges((...[, , from, to]) => landed.push({ from, to }));
      v.dispatch(tr, { effects: flash.of(landed) });
      clearTimeout(fade);
      fade = setTimeout(() => current()?.dispatch({ effects: unflash.of(null) }), FADE_MS);
    },
  };
}
