// The frame, fitted whole to the pane, with the agent's marks over it; the person's first press or key takes it, and from then their
// pointer, wheel and keys go in.
import { useScreenInput, type Watched } from '@handline/app-data';
import type { ScreenSource } from '@handline/client';
import { useRef, type PointerEvent, type WheelEvent, type KeyboardEvent, type ClipboardEvent } from 'react';
import { useSize } from '#src/ui/useSize.ts';
import { fitOf, keyOf, mouseOf, toFrame } from '#src/tools/screenInput.ts';
import { ScreenMarks } from '#src/tools/ScreenMarks.tsx';

const MOVE_MS = 50; // pointer moves sent at most this often

export function ScreenFrameView({
  agent,
  source,
  watched,
  holds,
  take,
  glow,
}: {
  agent: string;
  source: ScreenSource;
  watched: Watched;
  holds: boolean;
  take: () => Promise<unknown>;
  /** The driver's colour token, drawn as an edge around the picture itself; null for none. */
  glow: 'accent' | 'warning' | null;
}) {
  const box = useRef<HTMLDivElement>(null);
  const size = useSize(box, (el) => ({ width: el.clientWidth, height: el.clientHeight }), null as { width: number; height: number } | null);
  const lastMove = useRef(0);
  const { frame } = watched;
  const input = useScreenInput(agent, source);
  // Input from the press that takes it waits for the take, so it lands after it in order.
  const taking = useRef<Promise<unknown> | null>(null);
  const send = (i: Parameters<typeof input>[0]) => (taking.current ? void taking.current.then(() => input(i)) : input(i));
  const own = () => {
    if (holds || !frame) return holds;
    taking.current ??= take().finally(() => setTimeout(() => (taking.current = null)));
    return true;
  };
  const at = (e: PointerEvent | WheelEvent, clamp = false) => {
    const r = e.currentTarget.getBoundingClientRect();
    return frame
      ? toFrame({ px: e.clientX - r.left, py: e.clientY - r.top, w: frame.width, h: frame.height, bw: r.width, bh: r.height, clamp })
      : null;
  };
  function pointer(action: 'move' | 'down' | 'up', e: PointerEvent) {
    if (action === 'down' ? !own() : !holds && !taking.current) return;
    const p = at(e, action === 'up'); // a release past the edge still lets go of the button
    if (!p) return;
    if (action === 'move') {
      if (e.timeStamp - lastMove.current < MOVE_MS) return;
      lastMove.current = e.timeStamp;
    }
    if (action === 'down') {
      (e.currentTarget as HTMLElement).focus();
      e.currentTarget.setPointerCapture(e.pointerId); // its release comes here even outside the view
    }
    send(mouseOf(action, p, e)); // a touch's down and up are a click
  }
  const fit = frame && size ? fitOf({ w: frame.width, h: frame.height, bw: size.width, bh: size.height }) : { scale: 1, left: 0, top: 0 };
  const sendWheel = (e: WheelEvent<HTMLDivElement>) => {
    const p = at(e);
    if (!p || !own()) return;
    send({ kind: 'wheel', ...p, dx: Math.round(e.deltaX), dy: Math.round(e.deltaY) });
  };
  const sendKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.nativeEvent.isComposing || (!holds && e.metaKey) || !own()) return; // an app shortcut does not take it
    if ((e.metaKey || e.ctrlKey) && e.key === 'v') return; // the paste below sends the text
    e.preventDefault();
    send(keyOf('down', e));
  };
  const sendPaste = (e: ClipboardEvent<HTMLDivElement>) => {
    const text = e.clipboardData.getData('text');
    if (holds && text) send({ kind: 'text', text });
  };
  return (
    <div
      ref={box}
      tabIndex={frame ? 0 : -1}
      aria-label="Screen"
      className={`relative min-h-0 min-w-0 flex-1 touch-none overflow-hidden bg-surface outline-none ${holds ? 'cursor-default' : ''}`}
      onPointerMove={(e) => pointer('move', e)}
      onPointerDown={(e) => pointer('down', e)}
      onPointerUp={(e) => pointer('up', e)}
      onContextMenu={(e) => holds && e.preventDefault()}
      onWheel={sendWheel}
      onKeyDown={sendKey}
      onKeyUp={(e) => (holds || taking.current) && send(keyOf('up', e))}
      onPaste={sendPaste}
    >
      {frame && (
        <img
          alt=""
          draggable={false}
          src={`data:image/jpeg;base64,${frame.data}`}
          className="pointer-events-none absolute select-none"
          style={{ left: fit.left, top: fit.top, width: frame.width * fit.scale, height: frame.height * fit.scale }}
        />
      )}
      {frame && glow && (
        <div
          aria-hidden
          className={`pointer-events-none absolute border-2 ${glow === 'warning' ? 'border-warning' : 'border-accent'}`}
          style={{
            left: fit.left,
            top: fit.top,
            width: frame.width * fit.scale,
            height: frame.height * fit.scale,
            boxShadow: `inset 0 0 28px color-mix(in oklab, var(--color-${glow}) 30%, transparent)`,
          }}
        />
      )}
      {!frame && (
        <span className="absolute inset-0 grid place-items-center text-xs text-muted">
          {watched.failed || (watched.ended ? 'Closed' : '')}
        </span>
      )}
      {frame && !holds && <ScreenMarks action={watched.action} fit={fit} />}
    </div>
  );
}
