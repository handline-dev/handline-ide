import { useEffect, type RefObject } from 'react';

/** A scroller that stays at its end when its box shrinks (the composer below it grows): the last lines keep their place, the list scrolls
 * in place of the composer covering them. Only when it was at its end; a reader up the page is not moved. */
export function useKeepEnd(box: RefObject<HTMLElement | null>, on: boolean) {
  useEffect(() => {
    const el = box.current;
    if (!el || !on) return;
    let height = el.clientHeight;
    const watch = new ResizeObserver(() => {
      const shrunk = height - el.clientHeight;
      height = el.clientHeight;
      const wasAtEnd = el.scrollHeight - el.scrollTop - el.clientHeight - shrunk <= 2;
      if (shrunk !== 0 && wasAtEnd) el.scrollTop += shrunk;
    });
    watch.observe(el);
    return () => watch.disconnect();
  }, [box, on]);
}
