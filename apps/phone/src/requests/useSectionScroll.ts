// Where the sections of Requests sit in its list, and what that asks of the scroll: the list opens on Your turn; a request coming or going
// above Your turn (or above Done, once Done is at the top) does not move what is in view; a header goes to its section's top.
import { useRef } from 'react';
import type { FlatList } from 'react-native';
import { runOnJS, useAnimatedReaction, useAnimatedScrollHandler, useSharedValue } from 'react-native-reanimated';
import { HEAD_HEIGHT, type Section } from '#src/requests/SectionHead.tsx';

/** The names of the list's marker items; `end` is the empty item after Done. */
export const MARK = { progress: 'h:progress', turn: 'h:turn', done: 'h:done', end: 'end' } as const;
export type Mark = (typeof MARK)[keyof typeof MARK];
export const isMark = (x: unknown): x is Mark => x === MARK.progress || x === MARK.turn || x === MARK.done || x === MARK.end;

export function useSectionScroll(indexOfTurn: number, hasProgress: boolean) {
  const list = useRef<FlatList>(null);
  const scrolled = useSharedValue(0);
  const inset = useSharedValue(0);
  const viewHeight = useSharedValue(0);
  // The list rests one header below Your turn when In progress is pinned above it.
  const lead = useSharedValue(0);
  lead.set(hasProgress ? HEAD_HEIGHT : 0);
  // Content y of each marker; -1 until it is drawn.
  const ys = { progress: useSharedValue(-1), turn: useSharedValue(-1), done: useSharedValue(-1), end: useSharedValue(-1) };
  const content = useRef(0);
  const entry = useRef(true);
  const entering = useSharedValue(true);
  // The bar is solid and the list starts under it, so the room taken at the top is the list's own inset (none).
  const top = () => inset.value;
  const onScroll = useAnimatedScrollHandler((e) => {
    scrolled.value = e.contentOffset.y;
    inset.value = e.contentInset.top;
  });
  const scrollTo = (offset: number, motion: 'jump' | 'glide') => {
    const max = Math.max(-top(), content.current - viewHeight.value);
    list.current?.scrollToOffset({ offset: Math.min(Math.max(offset, -top()), max), animated: motion === 'glide' });
  };
  const toTurn = () => {
    if (ys.turn.value >= 0) scrollTo(ys.turn.value - top() - lead.value, 'jump');
    else if (indexOfTurn >= 0) list.current?.scrollToIndex({ index: indexOfTurn, viewOffset: top() + lead.value, animated: false });
  };
  // Far down the list the turn is not drawn yet: go near it, and its own layout puts it at the top.
  const near = (info: { index: number; averageItemLength: number }) =>
    list.current?.scrollToOffset({ offset: info.index * info.averageItemLength - top(), animated: false });
  // While the list opens, the offset is held on Your turn: the large title folds as it scrolls and moves the offset on its own.
  useAnimatedReaction(
    () => (entering.value && ys.turn.value >= 0 ? scrolled.value + inset.value + lead.value - ys.turn.value : 0),
    (off) => {
      if (Math.abs(off) > 1) runOnJS(toTurn)();
    },
  );
  const leaveEntry = () => {
    entry.current = false;
    entering.set(false);
  };
  /** A marker was laid out at `y`: what is in view stays where it is when the sections above it change height. */
  const marked = (mark: Mark, y: number) => {
    const was = { turn: ys.turn.value, done: ys.done.value };
    if (mark === MARK.progress) ys.progress.set(y);
    if (mark === MARK.end) ys.end.set(y);
    if (mark === MARK.turn) ys.turn.set(y);
    if (mark === MARK.done) ys.done.set(y);
    if (mark === MARK.turn && entry.current) {
      toTurn();
      for (const wait of [100, 300, 600]) setTimeout(() => entry.current && toTurn(), wait);
      return;
    }
    const at = scrolled.value + top();
    // Everything from Your turn down moved by what the sections above changed; what was in view moves with it.
    if (mark === MARK.turn && was.turn >= 0 && y !== was.turn && at >= was.turn - 1) scrollTo(scrolled.value + y - was.turn, 'jump');
    // Done moved by that and by what Your turn itself gained or lost.
    if (mark === MARK.done && was.done >= 0 && was.turn >= 0) {
      const own = y - ys.turn.value - (was.done - was.turn);
      if (own !== 0 && at >= was.done - 1 - HEAD_HEIGHT) scrollTo(scrolled.value + own, 'jump');
    }
  };
  /** A header pressed: the section's top, under the headers that stay above it. */
  const goTo = (section: Section) => {
    leaveEntry();
    const y = ys[section].value;
    if (y < 0) return;
    scrollTo(section === 'done' ? y - top() - HEAD_HEIGHT : y - top(), 'glide');
  };
  return {
    list,
    shared: { scrolled, inset, lead, viewHeight, ys },
    viewHeight,
    onScroll,
    leaveEntry,
    marked,
    goTo,
    near,
    onLayout: (height: number) => viewHeight.set(height),
    onContent: (height: number) => void (content.current = height),
  };
}
