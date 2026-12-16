// Reading more as a scrolled box nears its end. It works on the page's own elements, so it is an entry of its own: an app with no page never imports it.
import { useEffect, useRef } from 'react';

/** Calls `more` when the sentinel (the returned ref, on an empty element at that end) comes within `margin` px of `root` (null: the
 *  window); without IntersectionObserver the box's scroll is watched. Again only after it left and came back, or `enabled` toggled.
 *  With `dwell` ms it must stay that long first, so a scroll passing by loads nothing. */
export function useNearEnd<R extends HTMLElement, S extends HTMLElement>({
  root,
  more,
  enabled,
  margin = 200,
  atTop = false,
  dwell = 0,
}: {
  root: { current: R | null } | null;
  more: () => void;
  enabled: boolean;
  margin?: number;
  atTop?: boolean;
  dwell?: number;
}): { current: S | null } {
  const sentinel = useRef<S | null>(null);
  const call = useRef(more);
  useEffect(() => {
    call.current = more;
  });
  useEffect(() => {
    const box = root?.current ?? null; // none: the window scrolls
    const el = sentinel.current;
    if (!enabled || !el || (root && !box)) return;
    if (typeof IntersectionObserver === 'function') {
      let wait: ReturnType<typeof setTimeout> | undefined;
      const io = new IntersectionObserver(
        (e) => {
          clearTimeout(wait);
          if (!e.at(-1)?.isIntersecting) return;
          if (dwell) wait = setTimeout(() => call.current(), dwell);
          else call.current();
        },
        { root: box, rootMargin: `${margin}px` },
      );
      io.observe(el);
      return () => {
        clearTimeout(wait);
        io.disconnect();
      };
    }
    const target: HTMLElement | Window = box ?? window;
    const onScroll = () => {
      const d = box ?? document.documentElement;
      const top = box ? box.scrollTop : window.scrollY;
      if (atTop ? top < margin : d.scrollHeight - top - d.clientHeight < margin) call.current();
    };
    target.addEventListener('scroll', onScroll);
    return () => target.removeEventListener('scroll', onScroll);
  }, [root, enabled, margin, atTop, dwell]);
  return sentinel;
}
