// Hanging a site, a page, a picture or a file on an office's floor in one step: "Hang here…" in the floor's and the office's menus opens a
// panel with one field (HangField.tsx), and a file or a link dragged over the floor outlines the squares it would stand on and hangs there
// once let go. Each thing gets a stand of its own (stand.ts), and all of one go are one change of the office, with one undo.
import { X } from 'lucide-react';
import { use, useRef, useState, type DragEvent, type MouseEvent, type ReactNode, type RefObject } from 'react';
import { cornersOf, type ToPixel } from '#src/town/Arrange.tsx';
import type { Rect } from '#src/town/arrange.ts';
import { RoomPlacing } from '#src/town/Followed.tsx';
import type { Ground } from '#src/town/founder.tsx';
import { HangField } from '#src/town/HangField.tsx';
import type { OfficeLayout } from '#src/town/offer.ts';
import { kindOfFile, PIN_KINDS, refOf, type PinKind } from '#src/town/pins.ts';
import { placesOf } from '#src/town/stand.ts';
import { kindOfThing, useHang, type Thing } from '#src/town/useHang.ts';
import type { Spot } from '#src/town/walk.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { isTabDrag } from '#src/ui/dnd.tsx';
import { useDropTarget } from '#src/ui/dropTarget.tsx';
import { carriesFiles, readDropped } from '#src/ui/fileDrop.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useLayer } from '#src/ui/layers.tsx';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** Where in the office: the pointer in the pane and the pixel of the picture under it. */
type Pointed = { pane: [number, number]; pixel: [number, number] };
/** One opening of the panel: the floor point the thing goes to, null for the daemon to pick, and the pointer in the pane. */
type Asked = { id: number; near: Spot | null; pointer: [number, number] | null };
let nextId = 1;

const LINKS = 'text/uri-list';
const carriesLink = (e: DragEvent) => e.dataTransfer.types.includes(LINKS);

/** What a drag held over the floor would hang as; the browser tells no more than the files' types till it is let go. */
const kindsHeld = (e: DragEvent): PinKind[] =>
  carriesFiles(e) ? [...e.dataTransfer.items].flatMap((i) => (i.kind === 'file' ? [kindOfFile(i.type)] : [])) : ['link'];

/** What was let go: its files, or its links when it has none. */
async function thingsIn(data: DataTransfer): Promise<Thing[]> {
  if (!data.types.includes('Files'))
    return data
      .getData(LINKS)
      .split(/\r?\n/)
      .flatMap((line) => refOf(line) ?? []);
  const dropped = await readDropped(data);
  return dropped.flatMap((d) => (d.kind === 'file' ? d.files.map((f) => f.file) : []));
}

/** Hanging on the floor of `workspace`'s office as it is kept, `layout`; null for one who may not hang there. `ground`: that layout's as
 *  it is drawn now; undefined while something else is drawn, when the daemon picks each place. */
export function useHangHere({
  workspace,
  layout,
  ground,
}: {
  workspace: string;
  layout: OfficeLayout | null;
  ground: () => Ground | undefined;
}) {
  const h = useHang(workspace);
  const [asked, ask] = useState<Asked | null>(null);
  // The floor taken by what is held over it, and by what was let go and is on its way.
  const [over, setOver] = useState<Rect[]>([]);
  const [going, setGoing] = useState<Rect[][]>([]);
  const pressed = useRef<Pointed | null>(null);
  // Shut by arranging, or a window grown narrow, it does not come back after.
  if (!layout && asked) ask(null);

  const placesFor = (kinds: PinKind[], near: Spot | null) => {
    const g = ground();
    return g && layout && near ? placesOf({ layout, floor: g.floor, entry: g.entry, near, kinds, held: going.flat() }) : [];
  };
  const hangUp = async (things: Thing[], near: Spot | null) => {
    const places = placesFor(things.map(kindOfThing), near);
    const on = places.flatMap((p) => (p ? [p.on] : []));
    setGoing((all) => [...all, on]);
    const ok = await h.hangUp(
      things,
      places.map((p) => p?.at),
    );
    setGoing((all) => all.filter((other) => other !== on));
    return ok;
  };
  const floorAt = (at: Pointed | null) => (at && ground()?.toFloor(...at.pixel)) ?? null;
  const letGo = async (e: DragEvent, near: Spot | null) => {
    const files = carriesFiles(e);
    try {
      const things = await thingsIn(e.dataTransfer);
      if (things.length) await hangUp(things, near);
      else toast(files ? 'A folder cannot hang' : 'Only a web link hangs', { tone: 'warning' });
    } catch (failed) {
      toastFailed('Not hung', failed);
    }
  };
  const open = (at: Pointed | null) => ask({ id: nextId++, near: floorAt(at), pointer: at && at.pane });
  return {
    asked,
    /** Opens the panel for the daemon to pick the place, or for where the last right-click was. */
    open: layout ? () => open(null) : undefined,
    openThere: layout ? () => open(pressed.current) : undefined,
    close: () => ask(null),
    /** What the panel opened as `id` asked for hangs: it closes, not one opened since. */
    done: (id: number) => ask((now) => (now?.id === id ? null : now)),
    /** A right-click in the office. */
    point: (at: Pointed | null) => {
      pressed.current = at;
    },
    takes: !!layout,
    hold: (e: DragEvent, at: Pointed | null) => {
      const now = placesFor(kindsHeld(e), floorAt(at)).flatMap((p) => (p ? [p.on] : []));
      setOver((was) => (JSON.stringify(was) === JSON.stringify(now) ? was : now));
    },
    leave: () => setOver([]),
    drop: (e: DragEvent, at: Pointed | null) => void letGo(e, floorAt(at)),
    outlined: [...going.flat(), ...over],
    hangUp,
  };
}
export type HangingHere = ReturnType<typeof useHangHere>;

/** What takes a drop of its own: a person (dropOn.tsx) or a panel over the picture. */
const OWN_DROP = '[data-takes-files], [data-no-walk]';
const onFloor = (e: DragEvent) => !(e.target instanceof Element && e.target.closest(OWN_DROP));

/** The office's picture and what is over it (`children`), drawn at `scale` in `pane`, where a right-click says where the panel hangs and
 *  files and links are taken, over a desk or a board too: they go to the free place nearest it. */
export function HangArea({
  here,
  pane,
  scale,
  children,
}: {
  here: HangingHere;
  pane: RefObject<HTMLElement | null>;
  scale: number;
  children: ReactNode;
}) {
  const placing = use(RoomPlacing);
  const at = (e: { clientX: number; clientY: number }): Pointed | null => {
    const [placed, box] = [placing?.get(), pane.current?.getBoundingClientRect()];
    if (!placed || !box) return null;
    const [x, y] = [e.clientX - box.left, e.clientY - box.top];
    const { at: room, lean } = placed;
    const down = y - room[1];
    return { pane: [x, y], pixel: [(x - room[0] - lean.skew * down - lean.shift) / scale, down / scale] };
  };
  const { handlers } = useDropTarget({
    accepts: (e) => here.takes && !isTabDrag(e) && (carriesFiles(e) || carriesLink(e)) && onFloor(e),
    dropEffect: 'copy',
    onOver: (e) => here.hold(e, at(e)),
    onLeave: here.leave,
    onDrop: (e) => here.drop(e, at(e)),
  });
  return (
    <div className="contents" onContextMenuCapture={(e: MouseEvent) => here.point(at(e))} {...handlers}>
      {children}
    </div>
  );
}

/** The squares on the floor that what is held over it, or on its way, takes. */
export function HangOutlines({ on, toPixel }: { on: readonly Rect[]; toPixel: ToPixel }) {
  if (!on.length) return null;
  const squares = on.map((r) => `M${cornersOf(r, toPixel)}Z`).join('');
  return <path d={squares} className="fill-accent/30 stroke-accent" strokeWidth={2} vectorEffect="non-scaling-stroke" />;
}

/** The panel's size and how far it keeps from the pane's edges, in px. */
const [PANEL_W, PANEL_H, EDGE] = [288, 136, 12];

/** The panel at the right-click that asked for it, or under the office's name, inside what the pane (`pane`, its size) shows of the town. */
export function HangHere({ here, asked, pane: [w, h] }: { here: HangingHere; asked: Asked; pane: readonly [number, number] }) {
  const { leftCover, rightCover } = useTownShown();
  useLayer({ close: here.close });
  const [x, y] = asked.pointer ?? [0, 0];
  const left = Math.max(leftCover + EDGE, Math.min(x, w - rightCover - PANEL_W - EDGE));
  const top = Math.max(EDGE, Math.min(y, h - PANEL_H - EDGE));
  return (
    <section
      data-no-walk
      aria-label="Hang here"
      className="absolute z-20 flex flex-col gap-2 rounded-lg border border-border bg-bg p-3 text-sm"
      style={{ left, top, width: PANEL_W }}
    >
      <div className="flex items-center justify-between">
        <span className="font-medium">Hang here</span>
        <IconButton label="Close" onClick={here.close}>
          <X size={14} />
        </IconButton>
      </div>
      <HangField
        takes={PIN_KINDS}
        several
        keep="hang:here"
        onHang={(things) => here.hangUp(things, asked.near)}
        onDone={() => here.done(asked.id)}
      />
    </section>
  );
}
