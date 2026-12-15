import { Menu as M } from '@base-ui/react/menu';
import { useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';
import { effortLabel } from '@handline/app-core/shared';

const step: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1 };

/** The effort as one row of a model menu: a slider with a stop per level the model takes, and the level's word. Pointing at a stop, or
 * Left and Right, names its level; a click or Enter takes it. */
export function EffortRow<L extends string>({
  levels,
  value,
  onPick,
}: {
  levels: readonly L[];
  value: string | null;
  onPick: (level: L) => void;
}) {
  const track = useRef<HTMLSpanElement>(null);
  const [pointed, setPointed] = useState<number | null>(null);
  const [pressed, setPressed] = useState(false);
  const own = value === null ? -1 : levels.findIndex((l) => l === value);
  const at = pressed && pointed !== null ? pointed : own;
  const place = (i: number) => (levels.length > 1 ? (i / (levels.length - 1)) * 100 : 0);
  /** A stop's index kept on the track. */
  const held = (i: number) => {
    const least = Math.max(0, i);
    return Math.min(levels.length - 1, least);
  };
  const point = (e: PointerEvent) => {
    const box = track.current!.getBoundingClientRect();
    const near = Math.round(((e.clientX - box.left) / box.width) * (levels.length - 1));
    setPointed(held(near));
  };
  const press = (e: PointerEvent) => {
    point(e);
    setPressed(true);
  };
  const leave = () => {
    setPointed(null);
    setPressed(false);
  };
  /** A lifted finger leaves before its click comes, which takes the stop it pressed. */
  const pointerLeave = (e: PointerEvent) => {
    if (e.pointerType === 'mouse') leave();
  };
  const keys = (e: KeyboardEvent) => {
    const by = step[e.key];
    if (!by) return;
    e.preventDefault();
    e.stopPropagation();
    setPressed(true);
    setPointed(held((pointed ?? own) + by));
  };
  const take = () => {
    if (pointed !== null && pointed !== own) onPick(levels[pointed]);
  };
  const word = effortLabel(levels[pointed ?? own] ?? value ?? '');
  return (
    <M.Item
      onClick={take}
      onKeyDown={keys}
      onBlur={leave}
      closeOnClick={pointed !== null && pointed !== own}
      aria-label={`Effort: ${word}`}
      className="flex h-7 cursor-default items-center gap-3 rounded-sm px-2 text-sm text-fg outline-none select-none focus-visible:bg-hover"
    >
      <span className="text-muted">Effort</span>
      <span
        onPointerMove={point}
        onPointerDown={press}
        onPointerLeave={pointerLeave}
        className="flex h-7 w-32 touch-none items-center px-1.5"
      >
        <span ref={track} className="relative h-0.5 w-full rounded-full bg-border">
          {at > 0 && <span className="absolute inset-y-0 left-0 rounded-full bg-accent" style={{ width: `${place(at)}%` }} />}
          {levels.map((l, i) => (
            <span
              key={l}
              title={effortLabel(l)}
              style={{ left: `${place(i)}%` }}
              className={`absolute top-1/2 -translate-1/2 rounded-full ${
                i === at ? 'size-3 bg-accent' : `size-2 border bg-bg ${i === pointed ? 'border-accent' : 'border-muted'}`
              }`}
            />
          ))}
        </span>
      </span>
      <span className="ml-auto w-18 text-right whitespace-nowrap">{word}</span>
    </M.Item>
  );
}
