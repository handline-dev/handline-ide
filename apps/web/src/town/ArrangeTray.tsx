// What to put in an office being arranged, at its bottom: the furniture itself as the town draws it, all of it, one group of it or what a
// search finds, each named under the pointer; one pressed goes with the pointer to the floor, where it shows as it would stand
// (ArrangeFloor). It stays one size however much furniture there is.
import { OFFICE_CATALOG } from '@handline/client';
import { Archive, Armchair, Coffee, LayoutGrid, Monitor, Presentation, Search, Sprout, X, type LucideIcon } from 'lucide-react';
import { useEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent } from 'react';
import type { Kind } from '#src/town/arrange.ts';
import { wholePixels } from '#src/town/gl.ts';
import { useKindPictures, type KindPictures } from '#src/town/kindPictures.ts';
import { ROOM_CSS } from '#src/town/palette.ts';
import { useScreenRatio } from '#src/town/officeView.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import type { Arranging } from '#src/town/useArrange.ts';
import { Input } from '#src/ui/Field.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

/** How much of the pane's bottom the tray takes, with its margins, in layout pixels, and how wide it is. */
export const TRAY_H = 252;
const TRAY_W = 760;

const TILES = { gridTemplateColumns: 'repeat(auto-fill, minmax(66px, 1fr))', gridAutoRows: 74 };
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

/** A press in the tray leaves the keys to the floor, where they move the picked piece and put down the carried one. */
const leaveKeys = (e: ReactPointerEvent) => {
  e.preventDefault();
  if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
};

/** The kinds to put in: one pressed is carried to the floor, put down where it is let go or clicked. */
export function ArrangeTray({ a }: { a: Arranging }) {
  const pictures = useKindPictures();
  const { leftCover, rightCover } = useTownShown();
  const [group, setGroup] = useState<Kind['group'] | null>(null);
  const [find, setFind] = useState('');
  // The kind under the pointer, and where over the tray its name goes.
  const tray = useRef<HTMLDivElement>(null);
  const [over, setOver] = useState<{ name: string; x: number; y: number } | null>(null);
  const [from, setFrom] = useState<[number, number]>([0, 0]);
  const carried = a.carried && 'kind' in a.carried ? a.carried.kind : null;
  const take = (kind: Kind, e: ReactPointerEvent) => {
    // The floor hears the pointer as it goes over it: the tray does not keep it.
    leaveKeys(e);
    e.currentTarget.releasePointerCapture?.(e.pointerId);
    setOver(null);
    setFrom([e.clientX, e.clientY]);
    a.takeKind(kind);
  };
  const hover = (kind: Kind, e: ReactPointerEvent) => {
    const [r, t] = [e.currentTarget.getBoundingClientRect(), tray.current?.getBoundingClientRect()];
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
    <>
      <div
        className="pointer-events-none absolute bottom-3 z-10 flex justify-center"
        // Clear of the zoom buttons on the right.
        style={{ left: 56 + leftCover, right: 56 + rightCover }}
      >
        <div
          ref={tray}
          data-no-walk
          className="pointer-events-auto relative flex min-w-0 flex-col rounded-lg border-2"
          style={{ width: TRAY_W, height: TRAY_H - 24, borderColor: ROOM_CSS.edge }}
        >
          <div
            className="flex shrink-0 items-center gap-1 rounded-t-md border-b-2 p-1"
            style={{ background: ROOM_CSS.wall, borderColor: ROOM_CSS.edge }}
          >
            <div className="flex min-w-0 flex-1 gap-1 overflow-x-auto">
              {tabs.map(({ group: g, label, Icon }) => (
                <IconButton
                  key={label}
                  label={label}
                  aria-pressed={!asked && g === group}
                  style={{ color: ROOM_CSS.edge, background: !asked && g === group ? ROOM_CSS.floor : undefined }}
                  onPointerDown={leaveKeys}
                  onClick={() => pick(g)}
                >
                  <Icon size={16} />
                </IconButton>
              ))}
            </div>
            <span className="relative w-40" style={{ color: ROOM_CSS.edge }}>
              <Search size={14} className="pointer-events-none absolute top-2 left-2 z-10 text-muted" />
              <Input
                aria-label="Search furniture"
                placeholder="Furniture"
                className="px-7"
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
          </div>
          <div className="flex min-h-0 flex-1 rounded-b-md" style={{ background: ROOM_CSS.floor }}>
            {pictures && (
              <ScrollFade className="grid flex-1 p-2" style={TILES} onScroll={() => setOver(null)}>
                {shown.map((kind) => (
                  <button
                    key={kind.id}
                    type="button"
                    aria-label={kind.label}
                    onPointerDown={(e) => take(kind, e)}
                    onPointerEnter={(e) => hover(kind, e)}
                    onPointerLeave={() => setOver(null)}
                    className={`flex items-end justify-center rounded-md pb-1.5 select-none ${carried?.id === kind.id ? 'bg-bg/40' : 'hover:bg-bg/25'}`}
                  >
                    <KindImage kind={kind} pictures={pictures} />
                  </button>
                ))}
              </ScrollFade>
            )}
          </div>
          {over && !carried && (
            <span
              className="pointer-events-none absolute -translate-x-1/2 -translate-y-1/2 rounded-md border border-border bg-bg px-2 py-1 text-xs whitespace-nowrap"
              style={{ left: over.x, top: over.y }}
            >
              {over.name}
            </span>
          )}
        </div>
      </div>
      {carried && !a.ghost && pictures && <Carried key={carried.id} kind={carried} pictures={pictures} from={from} />}
    </>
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

/** What is taken from the tray on its way to the floor, its middle under the pointer, which took it at `from` on the page. */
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
