// Everything that closes, in one stack, top last: Esc and Cmd-W close the top entry, one per press, and Back takes its step back
// (layout/nav.ts). An entry that covers the window also says whether the window moves under it: the shell's drag area ignores z-index,
// so body[data-layer] makes the page's strips no-drag under it, and a layer that drags draws its own `<LayerDragStrip />`.
import { useEffect, useRef, type RefObject } from 'react';
import { isCloseChord } from '#src/layout/tabKeys.ts';

export type Entry = {
  /** Esc and Cmd-W call it; an entry with none only covers, and the keys go to what is under it. */
  close?: () => void;
  /** Back: a step back, close by default. */
  back?: () => void;
  /** Must be answered: Esc, Cmd-W and Back close nothing while it is on top. */
  mustAnswer?: boolean;
  /** Cmd-W passes it by, to what holds the keys (a window beside it); Esc still closes it. */
  escOnly?: boolean;
  /** Covers the whole window: 'drag' moves it from the entry's own strip, 'still' not at all. */
  cover?: 'still' | 'drag';
  /** The entry's element, so a popup inside it does not count as one over it, and a key pressed in it is its own first. */
  root?: RefObject<HTMLElement | null>;
};

const entries: Entry[] = [];
const floors: (() => void)[] = [];
const POPUP = '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]';

const answers = (e: Entry) => !!e.close || !!e.mustAnswer;
const last = (ok: (e: Entry) => boolean) => [...entries].reverse().find(ok);
/** The top entry that answers the keys: one that only covers (Town) lets them through to what is open in it. */
const top = (e?: KeyboardEvent) => last((x) => answers(x) && !(x.escOnly && e && isCloseChord(e)));

/** Whether anything that closes is open. */
export const anyOpen = () => entries.some(answers);
/** Whether something covers the window that is not just a mode of the page (Town): keys meant for the page rest under it. */
export const covered = () => entries.some((e) => e.cover && answers(e));

function setCover() {
  const c = last((e) => !!e.cover);
  if (c) document.body.dataset.layer = c.cover;
  else delete document.body.dataset.layer;
}

/** The top entry's Back; whether there was one to take it. */
export function backTop(): boolean {
  const t = top();
  if (!t) return false;
  if (!t.mustAnswer) (t.back ?? t.close)?.();
  return true;
}

/** A popup the top entry does not hold (a menu or modal opened over it) keeps its own Esc. */
function heldElsewhere(t: Entry, target: EventTarget | null): boolean {
  const popup = target instanceof Element ? target.closest(POPUP) : null;
  if (!popup) return false;
  const root = t.root?.current;
  return !root || !root.contains(popup);
}

const isEsc = (e: KeyboardEvent) => e.key === 'Escape' && !e.isComposing;

function take(e: KeyboardEvent, t: Entry) {
  e.preventDefault();
  e.stopPropagation();
  if (!t.mustAnswer) t.close?.();
}

/** An entry with an element takes a key pressed inside it before anything under it does. */
function onCapture(e: KeyboardEvent) {
  const t = top(e);
  const root = t?.root?.current;
  if (!t || !root || !(e.target instanceof Node) || !root.contains(e.target)) return;
  if ((isEsc(e) || isCloseChord(e)) && !heldElsewhere(t, e.target)) take(e, t);
}

/** Anywhere else, the key reaches the top entry last, after the focused field or popup had its turn. */
function onBubble(e: KeyboardEvent) {
  const esc = isEsc(e) && !e.defaultPrevented;
  const close = !esc && isCloseChord(e);
  if (!esc && !close) return;
  const t = top(e);
  if (t) {
    if (!heldElsewhere(t, e.target)) take(e, t);
    return;
  }
  if (!close) return;
  e.preventDefault();
  // The main window never closes on Cmd-W; a secondary one with nothing to close does.
  if (floors.length) floors.forEach((f) => f());
  else if (window.opener) window.close();
}

let listening = false;
function listen() {
  if (listening) return;
  listening = true;
  addEventListener('keydown', onCapture, { capture: true });
  document.addEventListener('keydown', onBubble);
}

/** Exported for the order test. */
export function pushLayer(entry: Entry): () => void {
  listen();
  entries.push(entry);
  setCover();
  return () => {
    const i = entries.indexOf(entry);
    if (i >= 0) entries.splice(i, 1);
    setCover();
  };
}

/** While `on` (default true), this is an entry of the stack; its callbacks are read when called. */
export function useLayer({ on = true, close, back, mustAnswer, escOnly, cover, root }: Entry & { on?: boolean }) {
  const latest = useRef({ close, back });
  useEffect(() => {
    latest.current = { close, back };
  });
  const closes = !!close;
  const backs = !!back;
  useEffect(() => {
    if (!on) return;
    return pushLayer({
      close: closes ? () => latest.current.close?.() : undefined,
      back: backs ? () => latest.current.back?.() : undefined,
      mustAnswer,
      escOnly,
      cover,
      root,
    });
  }, [on, closes, backs, mustAnswer, escOnly, cover, root]);
}

/** While `on`, Cmd-W with nothing open calls `fn`: the page's own close (a tab). */
export function useFloor(fn: () => void, on = true) {
  const latest = useRef(fn);
  useEffect(() => {
    latest.current = fn;
  });
  useEffect(() => {
    if (!on) return;
    listen();
    const f = () => latest.current();
    floors.push(f);
    return () => void floors.splice(floors.indexOf(f), 1);
  }, [on]);
}

/** A Base UI dialog's onOpenChange: its Esc is left to the stack, and any other dismissal (an outside click) calls `dismiss`. */
export const dismissesBy =
  (dismiss: () => void) => (open: boolean, how: { reason: string; cancel: () => void; allowPropagation: () => void }) => {
    if (how.reason === 'escape-key') {
      how.cancel();
      how.allowPropagation();
    } else if (!open) dismiss();
  };

/** The height of the strip that clears the window buttons. */
export const CONTROLS_STRIP = 'max(40px, calc(var(--controls-top, 6px) + 34px))';

/** The top of a layer that moves the window: where the page's own strip is. Put it first in the layer. */
export function LayerDragStrip({ height = CONTROLS_STRIP, className = 'shrink-0' }: { height?: string; className?: string }) {
  return <div className={`app-drag layer-drag ${className}`} style={{ height }} />;
}
