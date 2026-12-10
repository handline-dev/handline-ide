// What an agent just changed in an office, told on its picture for a while: the pieces it changed outlined on the floor, and over them
// (over the agent, for one it took away) a bubble with who, what, what they said of it, and Undo.
import { useDirectory, useNameOf, useRead } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import type { Office, OfficeChange, OfficeChanged } from '@handline/client';
import { Undo2 } from 'lucide-react';
import { use, useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from 'react';
import { footprintOf, type Rect } from '#src/town/arrange.ts';
import { rowsOf, whatOf, type Row } from '#src/town/changes.ts';
import { RoomPlacing } from '#src/town/Followed.tsx';
import type { Drawn } from '#src/town/office.ts';
import { useNewest, useOfficeNow } from '#src/town/spots.ts';
import type { Box } from '#src/town/people.ts';
import { boxAround } from '#src/town/projected.ts';
import { useUndo } from '#src/town/useUndo.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { Button } from '#src/ui/Button.tsx';

/** How long it is told, longer while the pointer rests on the bubble. */
const TOLD_MS = 12_000;
/** A change heard of later than this (the app was away) is the history's to tell. */
const FRESH_MS = 30_000;
/** How far the bubble keeps from what it must not cross, and how far under it its tail reaches, in px. */
const EDGE = 8;
const TAIL = 8;

/** The change an agent just made in `workspace`'s office, for a while, with the change an undo of it names (changes.ts Row); null with none, or once it is taken back. */
function useTold(workspace: string, kept: boolean): { change: OfficeChange; undo: number; what: string } | null {
  const { client } = useStore();
  const { agents } = useDirectory();
  const [id, setId] = useState<number | null>(null);
  const hear = useEffectEvent((e: { type: string; at: string; data?: unknown }) => {
    if (e.type !== 'office.changed' || Date.now() - Date.parse(e.at) > FRESH_MS) return;
    const c = e.data as OfficeChanged;
    if (c.workspace === workspace && typeof c.change === 'number' && agents.some((a) => a.key === c.by)) setId(c.change);
  });
  useEffect(() => client.onEvent((e) => hear(e)), [client]);
  useEffect(() => {
    if (id === null || kept) return;
    const t = setTimeout(() => setId(null), TOLD_MS);
    return () => clearTimeout(t);
  }, [id, kept]);
  const all = useRead('office.changes', { workspace }, { enabled: id !== null }).data?.changes ?? [];
  const change = all.find((c) => c.id === id);
  if (!change) return null;
  // An agent's own undo has no row of its own in the history; it stands till undone itself.
  const row = rowsOf(all).find((r) => r.change.id === id);
  const ownUndo = change.undone_by === null ? change.id : null;
  const undo = row ? undoOf(row) : ownUndo;
  return undo === null ? null : { change, undo, what: whatOf(change, all) };
}

const undoOf = (row: Row) => ('undo' in row ? row.undo : null);

/** Told over the office as `held` holds it, drawn `scale` page pixels to a picture pixel; `undoes`: whoever looks may take it back. */
export function Told({ held, scale, undoes }: { held: Office; scale: number; undoes: boolean }) {
  const [over, setOver] = useState(false);
  const told = useTold(held.workspace, over);
  if (!told) return null;
  return <Bubble key={told.change.id} {...told} held={held} scale={scale} undoes={undoes} onOver={setOver} />;
}

function Bubble({
  change,
  undo,
  what,
  held,
  scale,
  undoes,
  onOver,
}: {
  change: OfficeChange;
  undo: number;
  what: string;
  held: Office;
  scale: number;
  undoes: boolean;
  onOver: (over: boolean) => void;
}) {
  const nameOf = useNameOf(held.workspace);
  const taking = useUndo(held.workspace);
  const { leftCover, rightCover } = useTownShown();
  const office = useOfficeNow();
  const placing = use(RoomPlacing);
  const marks = useRef<SVGSVGElement>(null);
  const anchor = useRef<HTMLDivElement>(null);
  const { layout } = held;
  const changed = layout?.pieces.filter((p) => change.pieces?.some((c) => c.id === p.id)) ?? [];
  const prints = layout ? changed.map((p) => footprintOf(layout, p)) : [];
  // Put outside React renders, in the frame the room moves: the bubble by what it points at, kept in what the pane shows of the town.
  const put = (drawn: Drawn) => {
    const boxes = prints.map((r, i) => standing(drawn, r, changed[i].id));
    marks.current?.querySelectorAll('rect').forEach((el, i) => {
      const b = boxes[i];
      if (b) Object.entries({ x: b.x, y: b.y, width: b.w, height: b.h }).forEach(([k, v]) => el.setAttribute(k, String(v * scale)));
    });
    const [el, at, placed] = [anchor.current, overOf(drawn, boxes[0], change.by), placing?.get()];
    if (!el) return;
    el.style.display = at && placed?.pane ? '' : 'none';
    const bubble = el.firstElementChild;
    if (!at || !placed?.pane || !(bubble instanceof HTMLElement)) return;
    const [x, y] = [at[0] * scale, at[1] * scale];
    const [shownX, shownY] = [placed.at[0] + x + placed.lean.skew * y + placed.lean.shift, placed.at[1] + y];
    const [side, tall] = [bubble.offsetWidth / 2 + EDGE, bubble.offsetHeight + EDGE + TAIL];
    const dx = within(shownX, leftCover + side, placed.pane[0] - rightCover - side) - shownX;
    const dy = within(shownY, tall, placed.pane[1] - EDGE) - shownY;
    Object.assign(el.style, { left: `${x + dx}px`, top: `${y + dy}px` });
    el.style.setProperty('--tail', `${-dx}px`);
    // What it points at is out of view: it points nowhere.
    el.toggleAttribute('data-away', dy !== 0 || Math.abs(dx) > side - EDGE - 2 * TAIL);
  };
  useNewest(office, put);
  const putNow = useEffectEvent(() => {
    const drawn = office?.shown();
    if (drawn) put(drawn);
  });
  useLayoutEffect(() => placing?.subscribe(() => putNow()), [placing]);
  // Gone while the pointer rested on it: nothing rests on the next one.
  useEffect(() => () => onOver(false), [onOver]);
  return (
    <>
      <svg ref={marks} className="pointer-events-none absolute inset-0 size-full overflow-visible">
        {changed.map((p) => (
          <rect key={p.id} rx={4} className="fill-warning/10 stroke-warning" strokeWidth={2} />
        ))}
      </svg>
      <div ref={anchor} className="group absolute z-10">
        <div
          data-no-walk
          role="status"
          className="absolute bottom-2 flex w-max max-w-64 -translate-x-1/2 flex-col gap-1 rounded-lg border border-border bg-bg px-3 py-2 text-sm"
          onPointerEnter={() => onOver(true)}
          onPointerLeave={() => onOver(false)}
        >
          <span className="break-words">
            <span className="font-medium">{nameOf(change.by)}</span> {what}
          </span>
          {change.said && <span className="break-words text-muted">“{change.said}”</span>}
          {undoes && (
            <Button size="sm" icon={<Undo2 />} className="self-start" busy={taking.busy !== null} onClick={() => void taking.undo(undo)}>
              Undo
            </Button>
          )}
          <span
            aria-hidden
            className="absolute -bottom-1.25 left-1/2 size-2.5 -translate-x-1/2 rotate-45 border-r border-b border-border bg-bg group-data-[away]:hidden"
            style={{ marginLeft: 'var(--tail)' }}
          />
        </div>
      </div>
    </>
  );
}

/** The box in picture pixels round piece `id`, which stands on `r`. */
const standing = ({ ground, plan }: Drawn, r: Rect, id: string): Box =>
  boxAround([{ from: [r.x0, 0, r.z0], to: [r.x1, plan.tall.get(id) ?? 0, r.z1] }], ground.toPixel);

/** The picture pixel the bubble points at in `drawn`: the top of the piece in `box`, or the head of the agent `by` when that is gone;
 *  null for one who is not there either. */
function overOf({ cast }: Drawn, box: Box | undefined, by: string): [number, number] | null {
  if (box) return [box.x + box.w / 2, box.y];
  const head = cast.heads.find((h) => h.key === by);
  return head ? [head.x, head.y] : null;
}

const within = (v: number, min: number, max: number) => Math.max(min, Math.min(max, v));
