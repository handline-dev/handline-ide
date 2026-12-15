// The web side of the chat's scroll: measures the view, feeds the events to the shared `chatScroll` and does what it answers. This is the only
// place that sets the stream's scroll position, and the PC enters a chat at the bottom and never pins a sent message to the top.
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react';
import { placeFor } from '#src/ui/Disclosure.tsx';
import { keptScroll } from '#src/ui/keptScroll.ts';
import { START, chatScroll, type ChatEntry, type Geometry, type ScrollEvent, type ScrollState } from '@handline/app-core/chat';

export const NEAR = 40; // px from the end that still counts as the bottom
const GLIDE_MS = 600;
const PRESS_MS = 1500; // how long after a press the pressed control is held in place while the lines grow

type Line = { id: string; off: number };
/** What holds a reader above the bottom: the first line in view, and the first whole one for when an older page lands (`top`, what the chat
 * began with, differs then), since the page can join the first line and grow it upward (a run of steps, a task card). */
type Place = Line & { whole: Line | null; top: string };

const beginsWith = (box: HTMLElement): string => {
  const el = box.querySelector<HTMLElement>('[data-id]');
  return el ? `${el.dataset.id} ${el.dataset.top ?? ''}` : '';
};

/** The first line in view and how far below the top of `box` it sits: what a reader is looking at. */
function lineInView(box: HTMLElement): Place | null {
  const { top, bottom } = box.getBoundingClientRect();
  let first: Line | null = null;
  let whole: Line | null = null;
  for (const [n, el] of [...box.querySelectorAll('[data-id]')].entries()) {
    const at = el.getBoundingClientRect();
    const id = el.getAttribute('data-id');
    if (!id || at.bottom <= top) continue;
    if (first && at.top >= bottom) break;
    const line = { id, off: at.top - top };
    first ??= line;
    if (n === 0 || at.top < top) continue;
    whole = line;
    break;
  }
  return first && { ...first, whole, top: beginsWith(box) };
}

/** The line named `id`, found again by its name: a page landing can re-create the element. A group of steps is found by any step in it,
 * since it gains steps at both ends. */
function lineNamed(box: HTMLElement, id: string): HTMLElement | undefined {
  const all = [...box.querySelectorAll<HTMLElement>('[data-id]')];
  const step = id.startsWith('step:') ? Number(id.slice(5)) : null;
  return (
    all.find((n) => n.dataset.id === id) ??
    (step === null
      ? undefined
      : all.find((n) => n.dataset.lastStep && Number(n.dataset.id!.slice(5)) <= step && step <= Number(n.dataset.lastStep)))
  );
}

/** Scrolls `box` so the line `a` remembered is back where it was. The place to hold from then on, or null when its lines are gone. */
function putBack(box: HTMLElement, a: Place): Place | null {
  const landed = beginsWith(box) !== a.top;
  for (const line of landed ? [a.whole, a] : [a, a.whole]) {
    const el = line && lineNamed(box, line.id);
    if (!el) continue;
    const drift = el.getBoundingClientRect().top - box.getBoundingClientRect().top - line.off;
    if (drift) box.scrollTop += drift;
    return landed ? lineInView(box) : a;
  }
  return null;
}

/** Moves `box` to `top`; the DOM write lives here, outside the hook, so the compiler sees no mutation of the ref's element. */
function scrollTo(box: HTMLElement, top: number, { smooth }: { smooth: boolean }) {
  if (smooth) box.scrollTo({ top, behavior: 'smooth' });
  else box.scrollTop = top;
}

export function useChatScroll({
  stream,
  content,
  ready,
  agent,
  entry = 'bottom',
  reading,
}: {
  /** The scrolling box. */
  stream: RefObject<HTMLDivElement | null>;
  /** Everything inside it: its size changes are what move the lines. */
  content: RefObject<HTMLDivElement | null>;
  /** The lines are drawn: the entry lands now. */
  ready: boolean;
  agent: string;
  entry?: ChatEntry;
  /** Told whether the reader is above the bottom, so a reconnect keeps the older pages they read. */
  reading?: (above: boolean) => void;
}) {
  const state = useRef<ScrollState>(START);
  const [newer, setNewer] = useState(0);
  const entered = useRef<string | null>(null);
  const glide = useRef(0); // until when our own smooth scroll is under way
  const intent = useRef(false); // the person is driving the scroll (wheel, touch, key, scrollbar)
  const place = useRef<Place | null>(null); // the line a reader above the bottom is on
  const pressed = useRef<{ el: Element; top: number; at: number } | null>(null); // a control just pressed in the lines

  const geometry = (box: HTMLElement): Geometry => ({ lines: box.scrollHeight, view: box.clientHeight, sent: null });

  const dispatch = useCallback(
    (event: ScrollEvent) => {
      const box = stream.current;
      if (!box) return;
      const a = chatScroll({ state: state.current, event, g: geometry(box), entry });
      state.current = a.state;
      setNewer(a.state.newer);
      if (a.to === null) return;
      // A jump while our glide is under way would be overridden by the glide still heading for the old end (a send glides to the
      // end, then its own line lands and the end moves): the glide is aimed at the new place instead.
      const gliding = performance.now() < glide.current;
      if ((a.smooth || gliding) && !matchMedia('(prefers-reduced-motion: reduce)').matches) {
        glide.current = performance.now() + GLIDE_MS;
        intent.current = false;
        scrollTo(box, a.to, { smooth: true });
      } else {
        glide.current = 0;
        scrollTo(box, a.to, { smooth: false });
      }
    },
    [stream, entry],
  );

  // Entering: once per chat, when its lines are first drawn.
  useLayoutEffect(() => {
    if (!ready || entered.current === agent) return;
    entered.current = agent;
    state.current = START;
    place.current = null;
    // Back to a chat read above its bottom: on the line the reader left, as reading on; else entered at the bottom. A chat in a Town
    // window (over the app's layer) is opened to talk to its agent now: always at the bottom.
    const box = stream.current;
    const left = box?.closest('[data-layer-z]') ? undefined : keptScroll.get(`chat:${agent}`);
    const held = box && left && typeof left === 'object' ? putBack(box, { ...left, whole: null, top: beginsWith(box) }) : null;
    if (held) {
      state.current = { mode: 'free', newer: 0 };
      place.current = held;
      return;
    }
    dispatch({ type: 'enter' });
  }, [ready, agent, dispatch, stream]);

  // A commit that changes the lines above the reader (a step folding, a page landing, a card coming) leaves them on the line they were on.
  useLayoutEffect(() => {
    const box = stream.current;
    if (box && state.current.mode === 'free' && place.current) place.current = putBack(box, place.current) ?? place.current;
  });

  // Whatever grows the lines moves nothing the reader is looking at: the bottom stays the bottom, a line above it stays under the reader.
  useEffect(() => {
    const box = stream.current;
    const inner = content.current;
    if (!box || !inner) return;
    const watch = new ResizeObserver(() => {
      // What the person just pressed stays where they pressed it; what it opens comes out below it.
      const p = pressed.current;
      if (p && p.el.isConnected && performance.now() - p.at < PRESS_MS) {
        const drift = p.el.getBoundingClientRect().top - placeFor(p.el, p.top, box);
        intent.current = true; // the person's press: the view is theirs, no longer held at the bottom
        if (drift) box.scrollTop += drift;
        return;
      }
      if (state.current.mode === 'free') {
        if (place.current) place.current = putBack(box, place.current) ?? place.current;
      } else dispatch({ type: 'grew' });
    });
    watch.observe(box);
    watch.observe(inner);
    return () => watch.disconnect();
  }, [stream, content, dispatch]);

  return {
    newer,
    /** A press on an expand button in the lines (ui/Disclosure): it stays put while what it opens grows below it. */
    onPress: (e: { target: EventTarget }) => {
      const el = e.target instanceof Element ? e.target.closest('[aria-expanded]') : null;
      pressed.current = el ? { el, top: el.getBoundingClientRect().top, at: performance.now() } : null;
    },
    /** The next scroll event is the person's if one of these came first. */
    driven: () => void (intent.current = true),
    onScroll: () => {
      const box = stream.current;
      if (!box) return;
      const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < NEAR;
      // Only the person leaves the bottom: a scroll with no input of theirs is our own glide or jump, read after the lines grew again.
      if (!atBottom && !intent.current) return;
      dispatch({ type: 'scrolled', atBottom });
      place.current = atBottom ? null : lineInView(box);
      keptScroll.set(`chat:${agent}`, place.current ?? 'end');
      reading?.(!atBottom);
    },
    /** Entries were added at the end. */
    added: (count: number) => dispatch({ type: 'added', count }),
    /** The person sent. */
    sent: () => dispatch({ type: 'sent' }),
    /** Down to the bottom: the pill, or the way back from a window around an old message. */
    bottom: () => dispatch({ type: 'bottom' }),
    /** Something below the lines took room from the stream or gave it back (a card above the composer): a reader at the bottom stays there. */
    resized: () => dispatch({ type: 'grew' }),
    /** A jump to an old message is leaving the bottom: the view is the reader's from here. */
    leave: () => {
      state.current = { mode: 'free', newer: 0 };
      place.current = null;
    },
  };
}
