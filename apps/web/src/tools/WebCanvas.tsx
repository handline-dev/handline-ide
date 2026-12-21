// A web tab's page where its tab shows it: drawn on a canvas inside the pane (the shell paints each frame of the page on it), so the
// pane's blur and fade and the app's menus reach it. The person's mouse, wheel and keys go to the page; an input method's letters
// (Korean) are composed in a hidden field at the last press and given to the page step by step; files dropped from Finder too.
import type { WebSize } from '@handline/app-core/shared';
import {
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type CompositionEvent,
  type DragEvent,
  type FormEvent,
  type KeyboardEvent,
  type MouseEvent,
  type WheelEvent,
} from 'react';
import { shell } from '#src/shell.ts';
import { sized } from '#src/tools/webBox.ts';
import { WebDrive } from '#src/tools/WebDrive.tsx';
import { browserKey, buttonOf, charOf, keyCodeOf, keyRoute, modifiersOf, type PaintInput, wheelOf } from '#src/tools/webInput.ts';
import { paintAct, paintCursor, paintId, subscribePaint } from '#src/tools/webPaint.ts';
import { placeCanvas, seenCanvas } from '#src/tools/webPlace.ts';
import { webSizes } from '#src/tools/webSizes.ts';
import { WebSelect } from '#src/tools/WebSelect.tsx';
import { TYPED } from '#src/ui/windows.ts';

/** The shell's cursor names that CSS spells otherwise, or has none for: its `pointer` is the arrow. */
const CURSORS: Record<string, string> = {
  pointer: 'default',
  hand: 'pointer',
  nodrop: 'no-drop',
  'drag-drop-none': 'no-drop',
  'drag-drop-copy': 'copy',
  'drag-drop-link': 'alias',
  'drag-drop-move': 'move',
  custom: 'default',
  null: 'default',
};
/** Under the page, as a browser draws one that sets no background; the page's own background still covers it. */
const PAGE_WHITE = 'white';
const cssCursor = (c: string) => CURSORS[c] ?? (c && CSS.supports('cursor', c) ? c : 'default');

export function WebCanvas({ tab, size, hidden }: { tab: string; size: WebSize | null; hidden: boolean }) {
  const wrap = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const [slot, setSlot] = useState({ width: 0, height: 0 });
  const [caret, setCaret] = useState({ x: 0, y: 0 });
  const cursor = useSyncExternalStore(subscribePaint, () => paintCursor(tab));
  const give = (e: PaintInput) => shell()?.webPaintInput?.(tab, e);
  useEffect(() => {
    const el = wrap.current!;
    const ro = new ResizeObserver(() => setSlot({ width: Math.floor(el.clientWidth), height: Math.floor(el.clientHeight) }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  useEffect(() => placeCanvas(tab, canvas.current!, field.current!), [tab]);
  const box = sized({ left: 0, top: 0, ...slot }, size);
  // Told again when the page is opened anew (a crash, another machine), which lays it out at the size it was opened with.
  const id = useSyncExternalStore(subscribePaint, () => paintId(tab));
  useEffect(() => {
    // Only the canvas the person sees sizes the page: another of the tab (a pane kept under another) is not drawn.
    if (box.width < 1 || box.height < 1 || id === null || seenCanvas(tab) !== canvas.current) return;
    webSizes.pane(tab, slot.width, slot.height);
    paintAct(tab, { act: 'size', width: box.width, height: box.height });
  }, [tab, id, box.width, box.height, slot.width, slot.height]);

  const at = (e: { clientX: number; clientY: number }) => {
    const r = canvas.current!.getBoundingClientRect();
    return { x: Math.round(e.clientX - r.left), y: Math.round(e.clientY - r.top) };
  };
  const mouse = (type: 'mouseDown' | 'mouseUp' | 'mouseMove' | 'mouseEnter' | 'mouseLeave', e: MouseEvent) =>
    give({ type, ...at(e), button: buttonOf(e.button), clickCount: e.detail || 1, modifiers: modifiersOf(e) });
  const down = (e: MouseEvent<HTMLCanvasElement>) => {
    e.preventDefault(); // no selection in the app, and the focus goes to the page's field, not the canvas
    canvas.current?.setPointerCapture?.((e.nativeEvent as PointerEvent).pointerId ?? 1);
    setCaret(at(e));
    field.current?.focus({ preventScroll: true });
    mouse('mouseDown', e);
  };
  const wheel = (e: WheelEvent) => give({ type: 'mouseWheel', ...at(e), ...wheelOf(e, box), modifiers: modifiersOf(e) });

  const key = (type: 'keyDown' | 'keyUp', e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return; // the input method has it: composition events give its letters
    const route = keyRoute(e);
    if (route === 'app') return; // the app's own key, as in a browser
    if (route !== 'page') {
      e.preventDefault();
      if (type === 'keyDown') paintAct(tab, route === 'reload' ? { act: 'go', to: 'reload' } : { act: 'edit', edit: route.edit });
      return;
    }
    const browser = browserKey(e);
    const keyCode = keyCodeOf(browser?.key ?? e.key);
    if (!keyCode) return;
    const mods = modifiersOf({ ...e, capsLock: e.getModifierState('CapsLock') });
    // The page has a browser key (back, forward, zoom) first, and the shell acts by it when the page leaves it alone. Any other Cmd or
    // Ctrl key goes on to the app menu too (Quit, Minimize); every other key is the page's alone.
    if (browser || (!e.metaKey && !e.ctrlKey)) e.preventDefault();
    give(type === 'keyDown' && browser ? { type, keyCode, modifiers: mods, act: browser.act } : { type, keyCode, modifiers: mods });
    const text = type === 'keyDown' ? charOf(e) : null;
    if (text) give({ type: 'char', keyCode: text, modifiers: mods });
  };
  const composing = useRef(false);
  const clear = () => setTimeout(() => field.current && !composing.current && (field.current.value = ''));
  const composed = (e: CompositionEvent<HTMLTextAreaElement>) => {
    composing.current = false;
    if (e.data) give({ type: 'commit', text: e.data });
    clear();
  };
  const typed = (e: FormEvent<HTMLTextAreaElement>) => {
    const text = e.currentTarget.value;
    if (composing.current || !text) return;
    give({ type: 'commit', text }); // typed by no key: an emoji picked, a dictation
    clear();
  };
  const edit = (edit: 'copy' | 'cut' | 'paste') => (e: { preventDefault(): void }) => {
    e.preventDefault(); // the app menu's Edit item, clicked while the page has the keys
    paintAct(tab, { act: 'edit', edit });
  };
  const files = (e: DragEvent) => {
    if (!e.dataTransfer.types.includes('Files')) return;
    e.preventDefault();
    e.stopPropagation(); // the page's drop, not the app's
    if (e.type !== 'drop') return;
    const dropped = [...e.dataTransfer.files];
    for (const phase of ['enter', 'over', 'drop'] as const) give({ type: 'files', phase, ...at(e), files: dropped });
  };
  return (
    <div ref={wrap} className={`absolute inset-0 grid place-items-center overflow-hidden ${hidden ? 'invisible' : ''}`}>
      <div className="relative" style={{ width: box.width, height: box.height }}>
        <canvas
          ref={canvas}
          data-web-paint={tab}
          className="block size-full"
          style={{ cursor: cssCursor(cursor), background: PAGE_WHITE }}
          onMouseDown={down}
          onMouseUp={(e) => mouse('mouseUp', e)}
          onMouseMove={(e) => mouse('mouseMove', e)}
          onMouseEnter={(e) => mouse('mouseEnter', e)}
          onMouseLeave={(e) => mouse('mouseLeave', e)}
          onContextMenu={(e) => e.preventDefault()}
          onWheel={wheel}
          onDragEnter={files}
          onDragOver={files}
          onDrop={files}
        />
        <textarea
          ref={field}
          {...{ [TYPED]: '' }}
          aria-label="Page"
          tabIndex={-1}
          className="pointer-events-none absolute size-px resize-none overflow-hidden border-0 p-0 opacity-0"
          style={{ left: caret.x, top: caret.y }}
          onKeyDown={(e) => key('keyDown', e)}
          onKeyUp={(e) => key('keyUp', e)}
          onCompositionStart={() => (composing.current = true)}
          onCompositionUpdate={(e) => give({ type: 'compose', text: e.data, start: e.data.length, end: e.data.length })}
          onCompositionEnd={composed}
          onInput={typed}
          onCopy={edit('copy')}
          onCut={edit('cut')}
          onPaste={edit('paste')}
        />
        <div className="pointer-events-none absolute inset-0">
          <WebDrive tab={tab} />
        </div>
        <WebSelect tab={tab} canvas={canvas} />
      </div>
    </div>
  );
}
