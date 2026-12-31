// What a pressed line of the chat opens under it: it grows down from the line and closes back into it.
import { useLayoutState } from '@shopify/flash-list';
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { useReducedMotion } from 'react-native-reanimated';

const MS = 220;

/** The folds open in this chat. They are kept here, not in the row: the list draws another row with the one that left the screen. */
export interface Folds {
  open: ReadonlySet<string>;
  toggle: (id: string) => void;
}
export const FoldsOf = createContext<Folds>({ open: new Set(), toggle: () => {} });

export function useFold(id: string) {
  const { open, toggle } = useContext(FoldsOf);
  return { open: open.has(id), toggle: () => toggle(id) };
}

/** Slow at both ends. */
const eased = (t: number) => (t < 0.5 ? 2 * t * t : 1 - 2 * (1 - t) * (1 - t));

export function Unfold({ open, children }: { open: boolean; children: ReactNode }) {
  const still = useReducedMotion();
  // How much of it shows, 0 to 1. The list places its rows from JavaScript: a height it lays out with each step, in the same frame, keeps
  // the rows under the fold at its edge, where one moved on the UI thread runs ahead of them.
  const [share, setShare] = useLayoutState(open ? 1 : 0);
  const [height, setHeight] = useState(0);
  const at = useRef(share);
  const measured = height > 0;
  useEffect(() => {
    const from = at.current;
    const to = open ? 1 : 0;
    if (from === to || !measured) return;
    const began = performance.now();
    let frame = 0;
    const step = () => {
      const t = still ? 1 : Math.min(1, (performance.now() - began) / MS);
      at.current = from + (to - from) * eased(t);
      setShare(at.current);
      if (t < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [open, measured, still, setShare]);
  // Kept while it closes.
  if (!open && share === 0) return null;
  return (
    <View style={[s.clip, share < 1 && { height: height * share }]}>
      <View style={s.whole} onLayout={(e) => setHeight(e.nativeEvent.layout.height)}>
        {children}
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  // `scroll` cuts as `hidden` does, and lets what is inside take its whole height while the fold is still shut, so it can be measured.
  clip: { overflow: 'scroll' },
  whole: { flexShrink: 0 },
});
