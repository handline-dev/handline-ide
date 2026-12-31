// Where the nearby window goes in the town's windows (Windows.tsx): floating in the free place, or, with none, a preview tab in the window
// without the keys, which it keeps while the founder goes from one person to the next (previewTab.ts).
import { useState } from 'react';
import type { Size } from '#src/layout/tree.ts';
import { previewOf, throughPreview, withPreview, type NearShown } from '#src/town/previewTab.ts';
import { nearIn } from '#src/town/nearPlace.ts';
import { isDeskId } from '#src/town/deskTab.ts';
import { holdsOpen, type Side, type WindowAction, type Windows } from '#src/town/windows.ts';

/** The nearby window's thing up now, and how to shut it for this stop. */
export type NearUp = NearShown & { shut: () => void };

/** `keyed`: the side of the window with the keys. */
export function useNearTab({ w, width, min, narrow, keyed }: { w: Windows; width: number; min: Size; narrow: boolean; keyed?: Side }) {
  const [up, setUp] = useState<NearUp | null>(null);
  // The tab bar it is in, while it is up: it stays there as the keys move, the windows swap or a page opens beside it.
  const [kept, setKept] = useState<string | null>(null);
  // The side it floats at while it is up: kept as the other windows close or open, while that place is free.
  const [floatAt, setFloatAt] = useState<Side | null>(null);
  const near = nearIn({ width, w, min, keyed, kept, at: floatAt });
  const floating = !!up && !narrow && !near.pane;
  const at = floating ? near.side : null;
  if (at !== floatAt) setFloatAt(at);
  const tabbed = !!up && !narrow && !!near.pane;
  const pane = tabbed ? near.pane! : null;
  if (pane !== kept) setKept(pane);
  // Pinned, it is a tab of its own: the preview goes as that comes. The desk's stays, its row being there only.
  const preview = tabbed && near.pane && (isDeskId(up.id) || !holdsOpen(w, { opens: up.opens })) ? previewOf(up, near.pane) : null;
  return {
    near,
    /** Whether it floats over the town now. */
    floats: !!up && !narrow && !near.pane,
    preview,
    /** The windows as drawn, the preview tab in them. */
    shown: preview ? withPreview(w, preview) : w,
    /** The nearby window says what it shows now, none when it is gone. */
    report: setUp,
    /** What `a` comes to with the preview up, shutting it where it takes its place; null: nothing. */
    through: (a: WindowAction): WindowAction | null => {
      if (!preview || !up) return a;
      const { act, shut } = throughPreview(w, a, preview);
      if (shut) up.shut();
      return act;
    },
  };
}
