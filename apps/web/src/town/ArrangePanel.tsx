// Arranging an office, in a panel at its left: Undo, Redo and Close; the office's layout and the way back to the town's own arrangement;
// then the furniture itself as the town draws it, all of it, one group of it or what a search finds, each named under the pointer. One
// pressed goes with the pointer to the floor, where it shows as it would stand (ArrangeFloor). Escape closes it as Close does.
import { useOfficeReset, useOfficeRestore } from '@handline/app-data';
import { useHello, useKept } from '@handline/app-react';
import { OFFICE_CATALOG } from '@handline/client';
import {
  Archive,
  Armchair,
  Coffee,
  Dices,
  LayoutGrid,
  Monitor,
  Presentation,
  Redo2,
  RotateCcw,
  Search,
  Sprout,
  Undo2,
  X,
  type LucideIcon,
} from 'lucide-react';
import { useEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent } from 'react';
import type { Kind } from '#src/town/arrange.ts';
import { DENSITIES, WORD, type Density } from '#src/town/fit.ts';
import { wholePixels } from '#src/town/gl.ts';
import { useKindPictures, type KindPictures } from '#src/town/kindPictures.ts';
import { ROOM_CSS } from '#src/town/palette.ts';
import { useScreenRatio } from '#src/town/officeView.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import { whyOf, type Arranging } from '#src/town/useArrange.ts';
import { Button } from '#src/ui/Button.tsx';
import { choose } from '#src/ui/choose.tsx';
import { Input } from '#src/ui/Field.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useLayer } from '#src/ui/layers.tsx';

/** How wide the panel is, in layout pixels. */
const PANEL_W = 240;

const TILES = { gridTemplateColumns: 'repeat(3, minmax(0, 1fr))', gridAutoRows: 64 };
const PIXELATED = { imageRendering: 'pixelated' } as const;

const ICONS: Record<Kind['group'], LucideIcon> = {
  Desks: Monitor,
  Lounge: Armchair,
  Storage: Archive,
  Kitchen: Coffee,
  Plants: Sprout,
  'Hang things': Presentation,
};
const GROUPS = [...new Set(OFFICE_CATALOG.map((kind) => kind.group))];

/** A press in the panel leaves the keys to the floor, where they move the picked piece and put down the carried one. */
const leaveKeys = (e: ReactPointerEvent) => {
  e.preventDefault();
  if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
};

/** The office's layout, kept per office in this browser, and what sets an arrangement by hand aside (office.reset) or brings it back
 *  (office.restore). */
export type OfficeShape = {
  density: Density;
  onDensity: (d: Density) => void;
  /** Arranged by hand: drawn as arranged, whatever the layout picked. */
  arranged: boolean;
  /** An arrangement was set aside, which office.restore brings back. */
  aside: boolean;
  /** Another arrangement of a roomy office. */
  onReroll: () => void;
};

/** The panel while `workspace`'s office is arranged; `onClose` ends arranging. */
export function ArrangePanel({
  a,
  workspace,
  shape,
  onClose,
}: {
  a: Arranging;
  workspace: string;
  shape: OfficeShape;
  onClose: () => void;
}) {
  const { leftCover } = useTownShown();
  useLayer({ close: onClose });
  return (
    <div
      className="pointer-events-none absolute top-3 bottom-3 z-10 flex flex-col"
      // Its height is its content's, up to the pane's.
      style={{ left: 12 + leftCover, width: PANEL_W }}
    >
      <div
        data-no-walk
        className="pointer-events-auto flex max-h-full min-h-0 flex-col gap-2 rounded-lg border border-border bg-bg p-2 text-sm"
      >
        <div className="flex shrink-0 items-center gap-0.5 pl-1">
          <span className="flex-1 font-medium">Arrange</span>
          <IconButton label="Undo" disabled={!a.canUndo} busy={a.undoing} onPointerDown={leaveKeys} onClick={a.undo}>
            <Undo2 size={14} />
          </IconButton>
          <IconButton label="Redo" disabled={!a.canRedo} onPointerDown={leaveKeys} onClick={a.redo}>
            <Redo2 size={14} />
          </IconButton>
          <IconButton label="Close" onClick={onClose}>
            <X size={14} />
          </IconButton>
        </div>
        <Layouts a={a} workspace={workspace} shape={shape} />
        <Furniture a={a} />
      </div>
    </div>
  );
}

/** The layouts, and under them what goes back to an arrangement the town makes or the one set aside. */
function Layouts({ a, workspace, shape }: { a: Arranging; workspace: string; shape: OfficeShape }) {
  const { density, onDensity, arranged, aside, onReroll } = shape;
  const owner = useHello()?.role === 'owner';
  const reset = useOfficeReset(workspace);
  const restore = useOfficeRestore(workspace);
  const setAside = () =>
    reset.mutateAsync({ workspace }).then(
      () => a.forget(),
      (e: unknown) => toast(whyOf(e), { tone: 'warning' }),
    );
  const askReset = () =>
    void choose({
      title: 'Reset office',
      choices: [{ value: true, label: 'Reset', variant: 'danger' }],
      run: async () => {
        await reset.mutateAsync({ workspace });
        a.forget();
      },
    });
  // Another layout of an arranged office sets the arrangement aside, which only its owner may.
  const pick = (d: Density) => {
    if (d === density && !arranged) return;
    onDensity(d);
    if (arranged) void setAside();
  };
  const bringBack = () =>
    restore.mutateAsync({ workspace }).then(
      () => a.forget(),
      (e: unknown) => toast(whyOf(e), { tone: 'warning' }),
    );
  const reroll = !arranged && density === 'roomy';
  const back = owner && aside && !arranged;
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <Segmented
        label="Layout"
        fill
        value={density}
        options={DENSITIES}
        word={(d) => WORD[d]}
        disabled={(arranged && !owner) || reset.isPending}
        onChange={pick}
      />
      {(reroll || (owner && arranged) || back) && (
        <div className="flex items-center gap-1">
          {reroll && (
            <Button size="sm" variant="ghost" icon={<Dices />} onClick={onReroll}>
              Another layout
            </Button>
          )}
          {owner && arranged && (
            <Button size="sm" variant="ghost" icon={<RotateCcw />} busy={reset.isPending} onClick={askReset}>
              Reset
            </Button>
          )}
          {back && (
            <Button size="sm" variant="ghost" icon={<Undo2 />} busy={restore.isPending} onClick={() => void bringBack()}>
              Back to my arrangement
            </Button>
          )}
        </div>
      )}
    </div>
  );
}

/** The kinds to put in: one pressed is carried to the floor, put down where it is let go or clicked. */
function Furniture({ a }: { a: Arranging }) {
  const pictures = useKindPictures();
  const [group, setGroup] = useKept<Kind['group'] | null>('arrange:group', null);
  const [find, setFind] = useKept('arrange:find', '');
  // The kind under the pointer, and where over the panel its name goes.
  const box = useRef<HTMLDivElement>(null);
  const [over, setOver] = useState<{ name: string; x: number; y: number } | null>(null);
  const [from, setFrom] = useState<[number, number]>([0, 0]);
  const carried = a.carried && 'kind' in a.carried ? a.carried.kind : null;
  const take = (kind: Kind, e: ReactPointerEvent) => {
    // The floor hears the pointer as it goes over it: the panel does not keep it.
    leaveKeys(e);
    e.currentTarget.releasePointerCapture?.(e.pointerId);
    setOver(null);
    setFrom([e.clientX, e.clientY]);
    a.takeKind(kind);
  };
  const hover = (kind: Kind, e: ReactPointerEvent) => {
    const [r, t] = [e.currentTarget.getBoundingClientRect(), box.current?.getBoundingClientRect()];
    if (!t) return;
    setOver({ name: kind.label, x: r.x + r.width / 2 - t.x, y: r.bottom - t.y });
  };
  // A search looks in every group.
  const asked = find.trim().toLowerCase();
  const shown = OFFICE_CATALOG.filter((kind) =>
    asked ? `${kind.label} ${kind.group}`.toLowerCase().includes(asked) : !group || kind.group === group,
  );
  const tabs = [{ group: null, label: 'All', Icon: LayoutGrid }, ...GROUPS.map((g) => ({ group: g, label: g, Icon: ICONS[g] }))];
  const search = (text: string) => {
    setFind(text);
    // The kind under the pointer may go.
    setOver(null);
  };
  const pick = (to: Kind['group'] | null) => {
    search('');
    setGroup(to);
  };
  // Escape in the search puts down what is carried, else empties it, else leaves it.
  const endSearch = (e: ReactKeyboardEvent<HTMLInputElement>) => {
    if (e.key !== 'Escape') return;
    e.stopPropagation();
    if (carried) a.cancel();
    else if (find) search('');
    else e.currentTarget.blur();
  };
  return (
    <div ref={box} className="relative flex min-h-0 flex-col gap-2">
      <span className="relative shrink-0">
        <Search size={14} className="pointer-events-none absolute top-2 left-2 z-10 text-muted" />
        <Input
          aria-label="Search furniture"
          placeholder="Search"
          className="w-full px-7"
          value={find}
          onChange={(e) => search(e.target.value)}
          onKeyDown={endSearch}
        />
        {find && (
          <IconButton label="Clear" size="sm" className="absolute top-2 right-2" onClick={() => search('')}>
            <X size={12} />
          </IconButton>
        )}
      </span>
      <div className="flex shrink-0 gap-0.5">
        {tabs.map(({ group: g, label, Icon }) => (
          <IconButton
            key={label}
            label={label}
            aria-pressed={!asked && g === group}
            className="aria-pressed:bg-selected aria-pressed:text-fg"
            onPointerDown={leaveKeys}
            onClick={() => pick(g)}
          >
            <Icon size={14} />
          </IconButton>
        ))}
      </div>
      {pictures && (
        <ScrollFade className="grid min-h-0 gap-1.5" style={TILES} onScroll={() => setOver(null)}>
          {shown.map((kind) => (
            <button
              key={kind.id}
              type="button"
              aria-label={kind.label}
              onPointerDown={(e) => take(kind, e)}
              onPointerEnter={(e) => hover(kind, e)}
              onPointerLeave={() => setOver(null)}
              className={`flex items-center justify-center overflow-hidden rounded-md select-none hover:brightness-110 ${
                carried?.id === kind.id ? 'ring-2 ring-accent' : ''
              }`}
              style={{ background: ROOM_CSS.floor }}
            >
              <KindImage kind={kind} pictures={pictures} />
            </button>
          ))}
        </ScrollFade>
      )}
      {over && !carried && (
        <span
          className="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-1/2 rounded-md border border-border bg-bg px-2 py-1 text-xs whitespace-nowrap"
          style={{ left: over.x, top: over.y }}
        >
          {over.name}
        </span>
      )}
      {carried && !a.ghost && pictures && <Carried key={carried.id} kind={carried} pictures={pictures} from={from} />}
    </div>
  );
}

/** A kind as the town draws it, each of its pixels whole ones of the screen; its name while it has no picture. */
function KindImage({ kind, pictures }: { kind: Kind; pictures: KindPictures }) {
  const ratio = useScreenRatio();
  const scale = wholePixels(1, ratio, 'within');
  const p = pictures.get(kind.id)?.tray;
  if (!p) return <span className="text-xs">{kind.label}</span>;
  return <img src={p.src} width={p.w * scale} height={p.h * scale} alt="" draggable={false} className="max-w-none" style={PIXELATED} />;
}

/** What is taken from the panel on its way to the floor, its middle under the pointer, which took it at `from` on the page. */
function Carried({ kind, pictures, from }: { kind: Kind; pictures: KindPictures; from: [number, number] }) {
  const [[x, y], setAt] = useState(from);
  useEffect(() => {
    const move = (e: PointerEvent) => setAt([e.clientX, e.clientY]);
    window.addEventListener('pointermove', move);
    return () => window.removeEventListener('pointermove', move);
  }, []);
  return (
    <div className="pointer-events-none fixed z-20 -translate-x-1/2 -translate-y-1/2" style={{ left: x, top: y }}>
      <KindImage kind={kind} pictures={pictures} />
    </div>
  );
}
