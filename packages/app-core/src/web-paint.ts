// A web tab drawn from its offscreen page (apps/electron/src/web-paint/): what the window asks of the page, the input it gives it
// and what the page says back. Pure types, shared by the shell and the web app.

/** Sizes are the page's own CSS pixels. */
export type WebPaintAct =
  | { act: 'open'; tab: string; url: string; width: number; height: number; partition?: string }
  | { act: 'show'; tab: string }
  | { act: 'hide'; tab: string }
  | { act: 'size'; tab: string; width: number; height: number }
  | { act: 'go'; tab: string; to: 'back' | 'forward' | 'reload' | 'stop' }
  | { act: 'load'; tab: string; url: string }
  | { act: 'close'; tab: string };

export type WebPaintModifier = 'shift' | 'control' | 'alt' | 'meta' | 'isAutoRepeat' | 'capsLock';

/** One input event, at the page's own CSS pixels. `compose` is a step of an input method's composition (Korean), `commit` its end;
 * `files` is a drag of files from Finder, with the File objects of the drag's dataTransfer: the shell reads their paths itself, so only
 * files the person dragged reach the page. */
export type WebPaintInput =
  | {
      type: 'mouseDown' | 'mouseUp' | 'mouseMove' | 'mouseEnter' | 'mouseLeave';
      x: number;
      y: number;
      button?: 'left' | 'middle' | 'right';
      clickCount?: number;
      modifiers?: WebPaintModifier[];
    }
  | { type: 'mouseWheel'; x: number; y: number; deltaX: number; deltaY: number; modifiers?: WebPaintModifier[] }
  | { type: 'keyDown' | 'keyUp' | 'char'; keyCode: string; modifiers?: WebPaintModifier[] }
  | { type: 'compose'; text: string; start: number; end: number }
  | { type: 'commit'; text: string }
  | { type: 'files'; phase: 'enter' | 'over' | 'drop' | 'cancel'; x: number; y: number; files: readonly object[] };

/** What a shown page says: its address and state, its cursor, a right-click in it, a link it opens as a new tab, and its end. */
export type WebPaintNotice =
  | {
      kind: 'state';
      tab: string;
      url: string;
      title: string;
      canBack: boolean;
      canForward: boolean;
      loading: boolean;
      favicon: string | null;
    }
  | { kind: 'cursor'; tab: string; cursor: string }
  | { kind: 'menu'; tab: string; x: number; y: number; link: string; selection: string; editable: boolean; media: string }
  | { kind: 'open'; tab: string; url: string }
  | { kind: 'gone'; tab: string; why: string };
