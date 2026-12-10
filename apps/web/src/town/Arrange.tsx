// Arranging an office: the bar's Editing mark, Undo, Reset and Done; on the floor the piece picked and where what is carried would stand,
// green where it fits and red with why not; over the picked piece its name and Remove; at the bottom the kinds to put in by groups.
import { useWrite } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import {
  Archive,
  Armchair,
  BookOpen,
  Check,
  CircleAlert,
  Coffee,
  GlassWater,
  Image,
  Leaf,
  LibraryBig,
  Library,
  Monitor,
  Move,
  Pencil,
  Presentation,
  Printer,
  RectangleHorizontal,
  Refrigerator,
  RotateCcw,
  Shirt,
  Sofa,
  Sprout,
  Table2,
  Trash2,
  Tv,
  Undo2,
  type LucideIcon,
} from 'lucide-react';
import type { PointerEvent as ReactPointerEvent } from 'react';
import { desksOf, footprintOf, groupsOf, labelOf, type Kind, type Rect } from '#src/town/arrange.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import { InBar } from '#src/town/TownBar.tsx';
import type { Arranging } from '#src/town/useArrange.ts';
import { Button } from '#src/ui/Button.tsx';
import { choose } from '#src/ui/choose.tsx';

type ToPixel = (x: number, y: number, z: number) => [number, number];

/** How high over the floor the picked piece's bar stands, in metres: above a desk's screen. */
const OVER_M = 1.4;

/** The bar while arranging: the mark on the left, the actions on the right. */
export function ArrangeBar({
  a,
  workspace,
  layout,
  people,
  onDone,
}: {
  a: Arranging;
  workspace: string;
  layout: OfficeLayout;
  people: number;
  onDone: () => void;
}) {
  const owner = useHello()?.role === 'owner';
  const reset = useWrite('office.reset');
  const askReset = () =>
    void choose({
      title: 'Reset office',
      choices: [{ value: true, label: 'Reset', variant: 'danger' }],
      run: async () => {
        await reset.mutateAsync({ workspace });
        a.forget();
      },
    });
  return (
    <>
      <InBar side="left">
        <span className="flex h-6 items-center gap-1 rounded-md bg-accent/10 px-2 text-xs font-medium text-accent">
          <Pencil size={12} />
          Editing
        </span>
        <span className="text-xs whitespace-nowrap text-muted">
          Desks {desksOf(layout)} · People {people}
        </span>
      </InBar>
      <InBar side="right">
        <Button size="sm" icon={<Undo2 />} disabled={!a.canUndo} busy={a.undoing} onClick={() => void a.undo()}>
          Undo
        </Button>
        {owner && (
          <Button size="sm" icon={<RotateCcw />} onClick={askReset}>
            Reset
          </Button>
        )}
        <Button size="sm" variant="primary" icon={<Check />} onClick={onDone}>
          Done
        </Button>
      </InBar>
    </>
  );
}

const cornersOf = (r: Rect, toPixel: ToPixel) =>
  [
    [r.x0, r.z0],
    [r.x1, r.z0],
    [r.x1, r.z1],
    [r.x0, r.z1],
  ]
    .map(([x, z]) => toPixel(x, 0, z).join(','))
    .join(' ');

/** On the floor, in the picture's pixels: the picked piece's footprint, and where what is carried would stand. */
export function ArrangeFloor({ a, layout, toPixel }: { a: Arranging; layout: OfficeLayout; toPixel: ToPixel }) {
  const picked = !a.carried && layout.pieces.find((p) => p.id === a.picked);
  const refused = !!a.fit?.why;
  // Asked and not yet answered, it is neither green nor red.
  const tone = !a.fit ? 'fill-accent/15 stroke-accent' : refused ? 'fill-danger/30 stroke-danger' : 'fill-success/30 stroke-success';
  return (
    <g className="pointer-events-none">
      {picked && (
        <polygon
          points={cornersOf(footprintOf(layout, picked), toPixel)}
          className="fill-accent/15 stroke-accent"
          strokeWidth={2}
          vectorEffect="non-scaling-stroke"
        />
      )}
      {a.ghost && (
        <polygon
          points={cornersOf(a.ghost, toPixel)}
          className={tone}
          strokeWidth={2}
          strokeDasharray={refused ? '4 3' : undefined}
          vectorEffect="non-scaling-stroke"
        />
      )}
    </g>
  );
}

/** Over the floor, in page pixels `scale` to a picture pixel: the picked piece's name and Remove above it, or under what is carried why it
 *  does not fit. */
export function ArrangeOver({ a, layout, toPixel, scale }: { a: Arranging; layout: OfficeLayout; toPixel: ToPixel; scale: number }) {
  const picked = !a.carried && layout.pieces.find((p) => p.id === a.picked);
  const at = (x: number, z: number, y = 0) => toPixel(x, y, z).map((v) => v * scale);
  if (a.ghost && a.fit?.why) {
    const [x, y] = at((a.ghost.x0 + a.ghost.x1) / 2, a.ghost.z1);
    return (
      <div
        className="pointer-events-none absolute flex -translate-x-1/2 translate-y-1.5 items-center gap-1.5 rounded-md border border-danger/40 bg-bg px-2 py-1 text-xs whitespace-nowrap text-danger"
        style={{ left: x, top: y }}
      >
        <CircleAlert size={12} />
        {a.fit.why}
      </div>
    );
  }
  if (!picked) return null;
  const r = footprintOf(layout, picked);
  // Over the piece's top: what stands on the floor reaches up from its footprint.
  const [x, y] = at((r.x0 + r.x1) / 2, r.z0, OVER_M);
  return (
    <div
      data-no-walk
      className="absolute flex -translate-x-1/2 -translate-y-full items-center gap-1 rounded-md border border-border bg-bg p-1 text-xs"
      style={{ left: x, top: y - 6 }}
    >
      <span className="flex items-center gap-1.5 px-1.5 font-medium">
        <Move size={12} className="text-muted" />
        {labelOf(picked.kind)}
      </span>
      {a.removable(picked.id) && (
        <Button size="sm" variant="ghost" className="text-danger" icon={<Trash2 />} busy={a.changing} onClick={() => a.remove(picked.id)}>
          Remove
        </Button>
      )}
    </div>
  );
}

const ICONS: Record<string, LucideIcon> = {
  desk: Monitor,
  sofa: Sofa,
  armchair: Armchair,
  coffeeTable: Coffee,
  rug: RectangleHorizontal,
  table: Table2,
  bookcase: LibraryBig,
  cabinet: Archive,
  lowShelf: Library,
  lowBookcase: BookOpen,
  fridge: Refrigerator,
  cooler: GlassWater,
  printer: Printer,
  plant: Sprout,
  smallPlant: Leaf,
  coatRack: Shirt,
  bin: Trash2,
  board: Presentation,
  easel: Image,
  screen: Tv,
};

/** How much of the pane's bottom the tray takes, with its margin, in layout pixels. */
export const TRAY_H = 112;

/** The kinds to put in, by groups: one pressed is carried to the floor, put down where it is let go or clicked. */
export function ArrangeTray({ a }: { a: Arranging }) {
  const carrying = a.carried && 'kind' in a.carried ? a.carried.kind.id : null;
  const take = (k: Kind) => (e: ReactPointerEvent) => {
    // The floor hears the pointer as it goes over it: the tray does not keep it, nor the keys that move what is put down.
    e.preventDefault();
    e.currentTarget.releasePointerCapture?.(e.pointerId);
    a.takeKind(k);
  };
  return (
    <div
      data-no-walk
      className="absolute bottom-3 left-1/2 z-10 flex max-w-full -translate-x-1/2 items-end gap-3 overflow-x-auto rounded-lg border border-border bg-bg px-3 py-2"
    >
      {groupsOf().map(({ group, kinds }) => (
        <div key={group} className="flex shrink-0 flex-col gap-1">
          <span className="text-xs text-muted">{group}</span>
          <div className="flex gap-1">
            {kinds.map((k) => {
              const Icon = ICONS[k.id] ?? Move;
              return (
                <button
                  key={k.id}
                  type="button"
                  onPointerDown={take(k)}
                  className={`flex w-14 flex-col items-center gap-1 rounded-md border px-0 py-1.5 text-xs leading-tight select-none ${carrying === k.id ? 'border-accent bg-accent/10' : 'border-border hover:bg-hover'}`}
                >
                  <Icon size={16} className="text-muted" />
                  <span className="line-clamp-2 h-8 w-full text-center">{k.label}</span>
                </button>
              );
            })}
          </div>
        </div>
      ))}
    </div>
  );
}
