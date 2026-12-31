// Over the nearby window, what key to type: ↩ to focus it, on its box's line or over its list, and in its box, Esc to walk.
import { keyLabel } from '@handline/app-core/shared';
import { useEffect, useRef, useState, type RefObject } from 'react';
import { Cap } from '#src/ui/KeyCap.tsx';

/** Where the words go, in the window: on the box's line (at its right end with a draft there), under the box, or over the list's foot. */
type At =
  { kind: 'box'; top: number; height: number; end: boolean } | { kind: 'walk'; top: number; clear: boolean } | { kind: 'list' } | null;

/** Whether words `width` wide, centred under the box, stay off what the chat's foot holds there. */
function clearOfFoot(root: HTMLElement, width: number): boolean {
  const { left, right } = root.getBoundingClientRect();
  const from = (left + right - width) / 2 - 8;
  const to = (left + right + width) / 2 + 8;
  return ![...root.querySelectorAll('[data-foot] > *')].some((held) => {
    const r = held.getBoundingClientRect();
    return r.width > 0 && r.left < to && r.right > from;
  });
}

function placeOf(root: HTMLElement, inside: boolean, width: number): At {
  const box = root.querySelector<HTMLTextAreaElement>('textarea:not([disabled])');
  if (!box) return !inside && root.querySelector('[data-enter-row], [data-desk-item]') ? { kind: 'list' } : null;
  const from = root.getBoundingClientRect().top;
  if (inside) {
    const form = box.closest('form');
    if (!form || document.activeElement !== box) return null;
    return { kind: 'walk', top: form.getBoundingClientRect().bottom - from, clear: clearOfFoot(root, width) };
  }
  const { top, height } = box.getBoundingClientRect();
  return { kind: 'box', top: top - from, height, end: !!box.value };
}

export function TypeHint({ root, inside }: { root: RefObject<HTMLDivElement | null>; inside: boolean }) {
  const [at, setAt] = useState<At>(null);
  // The words under the box, drawn unseen till they are measured against what is there.
  const under = useRef<HTMLSpanElement>(null);
  // Not a layout effect: the window's own ref is set only after those of what it holds.
  useEffect(() => {
    const el = root.current;
    if (!el) return;
    let frame = 0;
    const look = () => {
      const now = placeOf(el, inside, under.current?.offsetWidth ?? 0);
      setAt((was) => (JSON.stringify(was) === JSON.stringify(now) ? was : now));
    };
    // What it shows is drawn and laid out as it is read, so the words are placed again as it changes.
    const again = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(look);
    };
    again();
    // Where the focus is in it says which words.
    el.addEventListener('focusin', again);
    el.addEventListener('focusout', again);
    const sized = new ResizeObserver(again);
    sized.observe(el);
    const drawn = new MutationObserver(again);
    drawn.observe(el, {
      childList: true,
      characterData: true,
      subtree: true,
      attributes: true,
      attributeFilter: ['style', 'class', 'disabled'],
    });
    return () => {
      cancelAnimationFrame(frame);
      el.removeEventListener('focusin', again);
      el.removeEventListener('focusout', again);
      sized.disconnect();
      drawn.disconnect();
    };
  }, [root, inside]);
  if (!at) return null;
  const words = (key: string, rest: string, ref?: RefObject<HTMLSpanElement | null>) => (
    <span ref={ref} className="flex items-center gap-1.5 whitespace-nowrap">
      Type <Cap text={key} /> {rest}
    </span>
  );
  if (at.kind === 'walk')
    return (
      <div
        style={{ top: at.top }}
        className={`pointer-events-none absolute inset-x-0 bottom-0 flex items-center justify-center text-xs text-muted ${at.clear ? '' : 'invisible'}`}
      >
        {words('Esc', 'to walk', under)}
      </div>
    );
  if (at.kind === 'list')
    return (
      <div className="pointer-events-none absolute inset-x-0 bottom-3 flex justify-center text-sm text-fg">
        <div className="rounded-md border border-border bg-bg px-3 py-1.5">{words(keyLabel('Enter'), 'to focus')}</div>
      </div>
    );
  return (
    <div
      style={{ top: at.top, height: at.height }}
      className={`pointer-events-none absolute inset-x-0 flex items-center text-sm text-fg ${at.end ? 'justify-end pr-10' : 'justify-center'}`}
    >
      {words(keyLabel('Enter'), 'to focus')}
    </div>
  );
}
