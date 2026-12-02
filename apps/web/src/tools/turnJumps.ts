import { useEffect, useLayoutEffect, useState } from 'react';
import { GO_TURN, goToAsk, goToTurn, takeTyping } from '#src/tools/TaskTurn.ts';
import { keptScroll } from '#src/ui/keptScroll.ts';

/** Where a task tab scrolls as it opens and on GO_TURN; returns a count bumped when the comment box is to take the keys. */
export function useTurnJumps(loaded: boolean, id: number): number {
  const [typing, setTyping] = useState(() => (takeTyping(id) ? 1 : 0));
  useEffect(() => {
    if (!loaded) return;
    const marked = keptScroll.take(`turn:${id}`);
    if (!marked) return;
    const at = setTimeout(() => goToTurn(id), 100);
    return () => clearTimeout(at);
  }, [loaded, id]);
  // A request row's mark: taken before the first paint, so the tab never shows its top first.
  useLayoutEffect(() => {
    if (!loaded) return;
    const ask = keptScroll.take(`ask:${id}`);
    if (typeof ask === 'number' || ask === 'end') goToAsk(id, ask);
  }, [loaded, id]);
  useEffect(() => {
    const on = (e: Event) => {
      if ((e as CustomEvent<number>).detail !== id) return;
      keptScroll.take(`turn:${id}`);
      if (takeTyping(id)) setTyping((n) => n + 1);
      goToTurn(id);
    };
    window.addEventListener(GO_TURN, on);
    return () => window.removeEventListener(GO_TURN, on);
  }, [id]);
  return typing;
}
