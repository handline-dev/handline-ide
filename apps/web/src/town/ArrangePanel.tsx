// Arranging an office, in a panel at its left that its grip moves, the town's left window slid out meanwhile: Undo, Redo and Close; the
// office's layout, one the town makes or the one arranged by hand; then the furniture itself as the town draws it, all of it, one group of it or what a search finds, each named under the pointer. One
// pressed goes with the pointer to the floor, where it shows as it would stand (ArrangeFloor). Escape closes it as Close does.
import { useOfficeReset, useOfficeRestore, wasSaid } from '@handline/app-data';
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
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type PointerEvent as ReactPointerEvent,
} from 'react';
import type { Kind } from '#src/town/arrange.ts';
import { DENSITIES, WORD, type Density } from '#src/town/fit.ts';
import { wholePixels } from '#src/town/gl.ts';
import { useKindPictures, type KindPictures } from '#src/town/kindPictures.ts';
import { ROOM_CSS } from '#src/town/palette.ts';
import { useScreenRatio } from '#src/town/officeView.tsx';
import { useMovedPanel } from '#src/town/panelGrip.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import { whyOf, type Arranging } from '#src/town/useArrange.ts';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useLayer } from '#src/ui/layers.tsx';

/** How wide the panel is, in layout pixels. */
const PANEL_W = 272;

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
  /** The office stays as the daemon keeps it, not a layout just picked: Custom was picked, or setting the arrangement aside failed. */
  onKept: () => void;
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
  const { clearLeft } = useTownShown();
  useLayer({ close: onClose });
  useLayoutEffect(() => {
    clearLeft(true);
    return () => clearLeft(false);
  }, [clearLeft]);
  const box = useRef<HTMLDivElement>(null);
  const { by, grip } = useMovedPanel('arrange', box);
  return (
    <div className="pointer-events-none absolute inset-3 z-10">
      <div
        ref={box}
        data-no-walk
        // Its height is its content's, up to the pane's. Placed by left and top: a transform would place its fixed children by it.
        className="pointer-events-auto absolute flex max-h-full min-h-0 flex-col gap-2 rounded-lg border border-border bg-bg p-2 pt-3 text-sm"
        style={{ left: by.x, top: by.y, width: PANEL_W }}
      >
        {grip}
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

/** A layout the town makes, or the arrangement made by hand. */
type Choice = Density | 'mine';
const MINE = [...DENSITIES, 'mine'] as const;
const wordOf = (c: Choice) => (c === 'mine' ? 'Custom' : WORD[c]);

/** The layouts, Custom among them while an arrangement by hand is there or set aside, and under them Shuffle on Roomy or Reset on Custom. */
function Layouts({ a, workspace, shape }: { a: Arranging; workspace: string; shape: OfficeShape }) {
  const { density, onDensity, arranged, aside, onReroll, onKept } = shape;
  const owner = useHello()?.role === 'owner';
  const reset = useOfficeReset(workspace);
  const restore = useOfficeRestore(workspace);
  const held: Choice = arranged ? 'mine' : density;
  // The choice pressed shows at once, until the office as read has it.
  const [pressed, setPressed] = useState<Choice | null>(null);
  if (pressed && pressed === held) setPressed(null);
  const value = pressed ?? held;
  const after = (sent: Promise<unknown>) =>
    sent.then(
      () => a.forget(),
      (e: unknown) => {
        setPressed(null);
        onKept();
        if (!wasSaid(e)) toast(whyOf(e), { tone: 'warning' });
      },
    );
  // Custom brings the arrangement set aside back; another layout of an arranged office sets it aside. Both are only its owner's.
  const pick = (c: Choice) => {
    if (c === value) return;
    if (c === 'mine') {
      onKept();
      setPressed(c);
      return void after(restore.mutateAsync({ workspace }));
    }
    onDensity(c);
    // Brought back and not read yet, it is arranged all the same.
    if (!arranged && pressed !== 'mine') return setPressed(null);
    setPressed(c);
    void after(reset.mutateAsync({ workspace }));
  };
  const mine = arranged || (owner && aside);
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <Segmented<Choice>
        label="Layout"
        fill
        value={value}
        options={mine ? MINE : DENSITIES}
        word={wordOf}
        disabled={(arranged && !owner) || reset.isPending || restore.isPending}
        onChange={pick}
      />
      {value === 'roomy' && (
        <Button size="sm" variant="ghost" icon={<Dices />} className="self-start" onClick={onReroll}>
          Shuffle
        </Button>
      )}
      {value === 'mine' && arranged && owner && (
        <Button size="sm" variant="ghost" icon={<RotateCcw />} className="self-start" busy={reset.isPending} onClick={() => pick(density)}>
          Reset
        </Button>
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
