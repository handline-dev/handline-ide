// The frame, fitted whole to the pane, with the agent's marks over it; the person's first press or key takes it, and from then their
// pointer, wheel and keys go in. Keys reach a hidden text field, so text an input method makes (Korean, accents) goes in as it is
// committed: a key that types nothing goes as a key event, typed text as text.
import { useScreenInput, type Watched } from '@handline/app-data';
import { SAME_NETWORK_ONLY, type ScreenSource } from '@handline/client';
import {
  useRef,
  type PointerEvent,
  type WheelEvent,
  type KeyboardEvent,
  type ClipboardEvent,
  type SyntheticEvent,
  type ReactNode,
} from 'react';
import { useSize } from '#src/ui/useSize.ts';
import { TYPED } from '#src/ui/windows.ts';
import { Maximize } from 'lucide-react';
import { fitOf, keyOf, mouseOf, toFrame, viewFit } from '#src/tools/screenInput.ts';
import { useScreenZoom } from '#src/tools/screenZoom.ts';
import { SameNetworkOnly } from '#src/tools/SameNetworkOnly.tsx';
import { ScreenMarks } from '#src/tools/ScreenMarks.tsx';

const MOVE_MS = 50; // pointer moves sent at most this often

export function ScreenFrameView({
  agent,
  source,
  watched,
  holds,
  take,
  locked = false,
  watchOnly = false,
  hold,
}: {
  agent: string;
  source: ScreenSource;
  watched: Watched;
  holds: boolean;
  take: () => Promise<unknown>;
  /** Someone else has it: a press here does not take it, only the label's Take over does. */
  locked?: boolean;
  /** Watch only (the chat's enlarged view): a press or key neither takes it nor goes in. */
  watchOnly?: boolean;
  /** Who uses it (AgentHold), over the picture's own area, not the empty pane around it. */
  hold?: ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  const size = useSize(box, (el) => ({ width: el.clientWidth, height: el.clientHeight }), null as { width: number; height: number } | null);
  const lastMove = useRef(0);
  const tookPress = useRef(false); // the press that took it, until its release: none of it goes to the page
  const field = useRef<HTMLTextAreaElement>(null);
  const downs = useRef(new Set<string>()); // keys whose down went as a key event, so only those send their up
  const { frame } = watched;
  const sizes = frame && size ? { w: frame.width, h: frame.height, bw: size.width, bh: size.height } : null;
  const whole = sizes ? fitOf(sizes) : { scale: 1, left: 0, top: 0 };
  const zoom = useScreenZoom({ box, fit: whole, sizes });
  const fit = sizes ? viewFit(zoom.view, whole, sizes) : whole;
  const input = useScreenInput(agent, source);
  // Input from the press that takes it waits for the take, so it lands after it in order.
  const taking = useRef<Promise<unknown> | null>(null);
  // A take that fails drops what waited for it: its refusal is said by the take itself.
  const send = (i: Parameters<typeof input>[0]) =>
    taking.current
      ? void taking.current.then(
          () => input(i),
          () => {},
        )
      : input(i);
  const own = () => {
    if (holds || !frame || locked || watchOnly) return holds;
    taking.current ??= take().finally(() => setTimeout(() => (taking.current = null)));
    return true;
  };
  // A press that takes a page or a window only takes: it is not sent on. One on a simulator goes on after the take, so one click is a
  // tap there, as in a simulator's own window: the hold goes back to the agent soon after the last input.
  const takeOnly = (e: PointerEvent) => {
    const untaken = !holds && !!frame && !locked && !watchOnly;
    if (!untaken || source === 'sim') return false;
    e.preventDefault();
    tookPress.current = true;
    field.current?.focus({ preventScroll: true });
    taking.current ??= take().finally(() => setTimeout(() => (taking.current = null)));
    return true;
  };
  const at = (e: PointerEvent | WheelEvent, clamp = false) => {
    const r = e.currentTarget.getBoundingClientRect();
    return frame ? toFrame({ px: e.clientX - r.left, py: e.clientY - r.top, w: frame.width, h: frame.height, fit, clamp }) : null;
  };
  function pointer(action: 'move' | 'down' | 'up', e: PointerEvent) {
    if (action === 'down' && takeOnly(e)) return;
    if (tookPress.current) {
      if (action === 'up') tookPress.current = false;
      return;
    }
    if (action === 'down' ? !own() : !holds && !taking.current) return;
    // A press beside the picture still gives the keys to the field: on a simulator it may have just taken it.
    if (action === 'down') {
      e.preventDefault(); // the field keeps the focus
      field.current?.focus({ preventScroll: true });
    }
    const p = at(e, action === 'up'); // a release past the edge still lets go of the button
    if (!p) return;
    if (action === 'move') {
      if (e.timeStamp - lastMove.current < MOVE_MS) return;
      lastMove.current = e.timeStamp;
    }
    if (action === 'down') {
      e.currentTarget.setPointerCapture(e.pointerId); // its release comes here even outside the view
    }
    send(mouseOf(action, p, e)); // a touch's down and up are a click
  }
  const sendWheel = (e: WheelEvent<HTMLDivElement>) => {
    // A pinch (a wheel with Ctrl) zooms here, and a scroll first pans a zoomed view.
    if (e.ctrlKey || zoom.pan(e.deltaX, e.deltaY)) return;
    const p = at(e);
    if (!p || !own()) return;
    send({ kind: 'wheel', ...p, dx: Math.round(e.deltaX), dy: Math.round(e.deltaY) });
  };
  const sendKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    // While an input method composes, and for a key that types, the field takes it: its text comes on input.
    const composing = e.nativeEvent.isComposing || e.nativeEvent.keyCode === 229; // 229: Safari's key that ends a composition
    if (composing || e.key === 'Process' || e.key === 'Dead') return;
    if (!e.ctrlKey && !e.metaKey && e.key.length === 1) return;
    if ((!holds && e.metaKey) || !own()) return; // an app shortcut does not take it
    if ((e.metaKey || e.ctrlKey) && e.key === 'v') return; // the paste below sends the text
    e.preventDefault();
    downs.current.add(e.code);
    send(keyOf('down', e));
  };
  const sendUp = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if ((holds || taking.current) && downs.current.delete(e.code)) send(keyOf('up', e));
  };
  // Keys still down when the field loses the focus are let go, so none stays held on the page.
  const letGo = () => {
    for (const code of downs.current) send({ kind: 'key', action: 'up', key: '', code, modifiers: 0 });
    downs.current.clear();
  };
  // What the field holds once nothing composes: the committed text. Read from the field, so a browser that also fires input after the
  // composition ends sends it once.
  const sendText = (e: SyntheticEvent<HTMLTextAreaElement>, { composing }: { composing: boolean }) => {
    const el = e.currentTarget;
    if (composing) return;
    if (el.value && own()) send({ kind: 'text', text: el.value });
    el.value = '';
  };
  const sendPaste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    e.preventDefault();
    const text = e.clipboardData.getData('text');
    if (text && own()) send({ kind: 'text', text });
  };
  return (
    <div className="relative flex min-h-0 min-w-0 flex-1">
      <div
        ref={box}
        aria-label="Screen"
        className={`relative min-h-0 min-w-0 flex-1 touch-none overflow-hidden bg-surface outline-none ${holds ? 'cursor-default' : ''}`}
        onPointerMove={(e) => pointer('move', e)}
        onPointerDown={(e) => pointer('down', e)}
        onPointerUp={(e) => pointer('up', e)}
        onContextMenu={(e) => holds && e.preventDefault()}
        onWheel={sendWheel}
        onMouseDown={(e) => frame && e.preventDefault()}
      >
        <textarea
          ref={field}
          {...(holds && { [TYPED]: '' })}
          tabIndex={frame ? 0 : -1}
          aria-label="Type on the screen"
          autoComplete="off"
          autoCorrect="off"
          autoCapitalize="off"
          spellCheck={false}
          className="pointer-events-none absolute top-0 left-0 size-px resize-none opacity-0"
          onKeyDown={sendKey}
          onKeyUp={sendUp}
          onBlur={letGo}
          onInput={(e) => sendText(e, { composing: e.nativeEvent.isComposing })}
          onCompositionEnd={(e) => sendText(e, { composing: false })}
          onPaste={sendPaste}
        />
        {frame && (
          <img
            alt=""
            draggable={false}
            src={`data:image/jpeg;base64,${frame.data}`}
            className="pointer-events-none absolute select-none"
            style={{ left: fit.left, top: fit.top, width: frame.width * fit.scale, height: frame.height * fit.scale }}
          />
        )}
        {!frame && (
          <span className="absolute inset-0 grid place-items-center text-xs text-muted">
            {watched.failed === SAME_NETWORK_ONLY ? <SameNetworkOnly /> : watched.failed || (watched.ended ? 'Closed' : '')}
          </span>
        )}
        {frame && !holds && <ScreenMarks action={watched.action} fit={fit} />}
      </div>
      {hold && frame && (
        <div className="pointer-events-none absolute inset-0 overflow-hidden">
          <div
            className="absolute"
            style={{ left: fit.left, top: fit.top, width: frame.width * fit.scale, height: frame.height * fit.scale }}
          >
            {hold}
          </div>
        </div>
      )}
      {frame && zoom.view.z > 1 && (
        <button
          type="button"
          title="Fit"
          onClick={zoom.reset}
          className="absolute right-2 bottom-2 flex h-7 items-center gap-1.5 rounded-md border border-border bg-bg px-2 text-xs text-muted tabular-nums hover:text-fg"
        >
          <Maximize size={14} aria-hidden />
          {`${Math.round(zoom.view.z * 100)}%`}
        </button>
      )}
    </div>
  );
}
