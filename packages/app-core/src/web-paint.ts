// A web tab drawn from its offscreen page (apps/electron/src/web-paint/): what the window asks of the page, the input it gives it
// and what the page says back. Pure types, shared by the shell and the web app.

/** A box in the window, in the app page's CSS pixels. */
type WebPaintBox = { x: number; y: number; width: number; height: number };

/** An edit the app menu or its key does in the page, as a browser's Edit menu does. */
type WebPaintEdit = 'copy' | 'cut' | 'paste' | 'selectAll' | 'undo' | 'redo';

/** What a browser does by a key the page left alone: find in the page, the address bar, back and forward, zoom. */
type WebPaintBrowserAct = 'find' | 'address' | 'back' | 'forward' | 'zoom-in' | 'zoom-out' | 'zoom-reset';

/** Sizes are the page's own CSS pixels. `box`: where the window draws the page now (null: nowhere) and whether the person's keys go to
 * it, both the page's then, not the window's own. `covered`: the press just made in that box fell on something the app draws over the
 * page, so it was the window's own. `choose` answers the page's dropdown (null: closed unpicked). */
export type WebPaintAct =
  | { act: 'open'; tab: string; url: string; width: number; height: number; partition?: string }
  | { act: 'show'; tab: string }
  | { act: 'hide'; tab: string }
  | { act: 'size'; tab: string; width: number; height: number }
  | { act: 'box'; tab: string; box: WebPaintBox | null; focused: boolean }
  | { act: 'covered'; tab: string }
  | { act: 'go'; tab: string; to: 'back' | 'forward' | 'reload' | 'stop' }
  | { act: 'load'; tab: string; url: string }
  | { act: 'find'; tab: string; text: string; forward: boolean; fresh: boolean }
  | { act: 'stopFind'; tab: string }
  | { act: 'edit'; tab: string; edit: WebPaintEdit }
  | { act: 'zoom'; tab: string; to: 'in' | 'out' | 'reset' }
  | { act: 'choose'; tab: string; index: number | null }
  | { act: 'close'; tab: string };

/** What an open or a show answers: the page's id, by which the window names it to the shell's other web tab calls. */
export type WebPaintOpened = { ok: true; id: number };

export type WebPaintModifier = 'shift' | 'control' | 'alt' | 'meta' | 'isAutoRepeat' | 'capsLock';

/** One input event, at the page's own CSS pixels. `compose` is a step of an input method's composition (Korean), `commit` its end;
 * a key's `act` is done on the tab unless the page prevents the key; `files` is a drag from Finder, with the File objects of its
 * dataTransfer: the shell reads their paths itself, so only files the person dragged reach the page. */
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
  | { type: 'keyDown'; keyCode: string; modifiers?: WebPaintModifier[]; act?: WebPaintBrowserAct }
  | { type: 'keyUp' | 'char'; keyCode: string; modifiers?: WebPaintModifier[] }
  | { type: 'compose'; text: string; start: number; end: number }
  | { type: 'commit'; text: string }
  | { type: 'files'; phase: 'enter' | 'over' | 'drop' | 'cancel'; x: number; y: number; files: readonly object[] };

/** One choice of a page's dropdown; `group` is the label of the group it is in. */
type WebPaintOption = { label: string; disabled: boolean; group: string };

/** What a shown page says: its state, a navigation (`main`: a new document, not a move inside the page), its title, a main-frame load
 * that never came, a find's count, a dropdown it opens (at its box, in the page's CSS pixels; the window draws the menu, which a
 * texture does not carry), its cursor, and its end. */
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
  | { kind: 'navigated'; tab: string; url: string; main: boolean }
  | { kind: 'title'; tab: string; title: string }
  | { kind: 'failed'; tab: string; url: string; code: number; text: string }
  | { kind: 'found'; tab: string; active: number; count: number }
  | { kind: 'select'; tab: string; box: WebPaintBox; options: WebPaintOption[]; selected: number }
  | { kind: 'cursor'; tab: string; cursor: string }
  | { kind: 'gone'; tab: string; why: string };
