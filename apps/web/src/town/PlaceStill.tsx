// Where a thing an agent asks to hang will hang: a still of the office round its place, the thing drawn there with an amber ring round it,
// for the card that asks (mode.tsx PlaceStill). Pressed, it opens large in place. Look only.
import { saidNo, useAgents, useRead, useRequests } from '@handline/app-data';
import { Maximize2, Minimize2 } from 'lucide-react';
import { useEffect, useEffectEvent, useMemo, useRef, useState } from 'react';
import { OFFICE_SCALE } from '#src/town/Cast.tsx';
import { useEvening } from '#src/town/daylight.ts';
import { wholePixels } from '#src/town/gl.ts';
import { useHungArt } from '#src/town/hungArt.tsx';
import { Lawn } from '#src/town/Lawn.tsx';
import { Layer } from '#src/town/Layer.tsx';
import { townOf, type House } from '#src/town/model.ts';
import { useKeptOffice } from '#src/town/officeKept.ts';
import { useScreenRatio } from '#src/town/officeView.tsx';
import { EVENING_YARD, lawnAt, NAME_INK } from '#src/town/palette.ts';
import { SLAB } from '#src/town/room.ts';
import { hungAt, stillOf, type Hang, type Still } from '#src/town/still.ts';
import { StillLoading, stillSize } from '#src/town/StillLoading.tsx';
import { useSize } from '#src/ui/useSize.ts';

/** How long the still waits for the pictures on the office's easels; one that does not come leaves its easel bare. */
const ART_MS = 3_000;
/** The office is read from the daemon. */
const READ = true;
/** How far the ring stands off the thing, in layout pixels. */
const RING_GAP = 4;
/** A dark line either side of the ring, so it reads on a floor near its own colour. */
const RING_EDGE = `0 0 0 1px ${NAME_INK}, inset 0 0 0 1px ${NAME_INK}`;

/** `workspace`'s house as Town has it now; undefined till it is read, null when there is none or it cannot be read. */
function useHouse(workspace: string): House | null | undefined {
  const teams = useRead('workspaces.list', {});
  const all = useAgents();
  const [workspaces, agents] = [teams.data?.workspaces, all.data?.agents];
  const refused = saidNo(teams) || saidNo(all);
  const seats = useRead('agents.list', {}).data?.agents;
  const { turn, workspaces: counts } = useRequests();
  return useMemo(() => {
    if (!workspaces || !agents) return refused ? null : undefined;
    return townOf({ workspaces, agents, seats, turn, counts }).houses.find((h) => h.key === workspace) ?? null;
  }, [workspace, workspaces, agents, refused, seats, turn, counts]);
}

/** The still of the office with `hang` at its place, drawn again when the office, the place or the theme changes, not as its people come
 *  and go; undefined while it is drawn, null when it cannot be. `readers` read the pictures in it, to be drawn anywhere. */
function useStill(hang: Hang) {
  const house = useHouse(hang.workspace);
  const { arranged, held } = useKeptOffice(hang.workspace, READ);
  const layout = held?.layout ?? null;
  const at = useMemo(() => layout && hungAt(layout, hang), [layout, hang]);
  const { art, all, readers } = useHungArt(at?.layout ?? null);
  const [late, setLate] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setLate(true), ART_MS);
    return () => clearTimeout(timer);
  }, []);
  const evening = useEvening() > 0.5 ? 1 : 0;
  const place = JSON.stringify(hang.place);
  const [made, setMade] = useState<{ place: string; still: Still | null } | null>(null);
  const houseNow = useEffectEvent(() => house);
  const ready = !!house && (all || late);
  useEffect(() => {
    const now = houseNow();
    if (!ready || !at || !now) return;
    let wanted = true;
    const put = (still: Still | null) => wanted && setMade({ place, still });
    stillOf({ house: now, at, art, evening }, () => wanted).then(put, (e: unknown) => {
      console.error('still of an office', e);
      put(null);
    });
    return () => void (wanted = false);
  }, [ready, at, place, art, evening]);
  // Read, the office is not there, or has no such place.
  const none = house === null || (arranged !== undefined && !at);
  return { still: none ? null : made?.place === place ? made.still : undefined, readers };
}

/** Where on the picture's height the thing stands. */
const SPOT_AT = 0.45;

/** The thing's name the way the page is known: its title, else the file's name, else its address without the scheme. */
function nameOf(hang: Hang): string {
  return hang.title?.trim() || hang.file?.name || hang.ref.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '');
}

/** The site an address is on; empty for a picture or a file. */
function siteOf(hang: Hang): string {
  if (hang.kind !== 'link' && hang.kind !== 'page') return '';
  try {
    return new URL(hang.ref).hostname.replace(/^www\./, '');
  } catch {
    return '';
  }
}

/** The office of `still` round the thing, filling the box it is in, the thing centred with its ring and `label` above it; nobody is
 *  drawn in it. `near`: seen from further off, for a thumbnail. */
function Round({ still: { src, drawn, box }, label, near }: { still: Still; label: string; near: boolean }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [pw, ph] = useSize(ref, (el) => [el.clientWidth, el.clientHeight] as const, [0, 0] as const);
  const screen = useScreenRatio();
  const whole = wholePixels(OFFICE_SCALE, screen, 'nearest');
  const scale = near ? whole / 2 : whole;
  const evening = useEvening();
  const { floor } = drawn.stage;
  // The thing at the middle, a little above the centre so the room under it shows, on a whole screen pixel so the pixel art stays sharp.
  const o = [pw / 2 - (box.x + box.w / 2) * scale, ph * (near ? 0.6 : SPOT_AT) - (box.y + box.h / 2) * scale] as const;
  const [left, top] = o.map((v) => Math.round(v * screen) / screen);
  return (
    <span
      ref={ref}
      className="pointer-events-none relative block size-full overflow-hidden"
      style={{ backgroundColor: lawnAt(evening, EVENING_YARD) }}
    >
      <span className="absolute block" style={{ left, top }}>
        <Layer drawn={drawn} scale={scale}>
          <Lawn w={floor.cols * floor.cell} d={floor.rows * floor.cell} y={-SLAB} toPixel={drawn.ground.toPixel} dusk={EVENING_YARD} />
        </Layer>
        <img
          src={src}
          alt=""
          className="absolute top-0 left-0 max-w-none"
          style={{ width: drawn.w * scale, height: drawn.h * scale, imageRendering: 'pixelated' }}
        />
        <span
          className="absolute block rounded-md border-2 border-waiting"
          style={{
            left: box.x * scale - RING_GAP,
            top: box.y * scale - RING_GAP,
            width: box.w * scale + 2 * RING_GAP,
            height: box.h * scale + 2 * RING_GAP,
            boxShadow: RING_EDGE,
          }}
        />
        <span
          className="absolute z-10 flex max-w-60 -translate-x-1/2 -translate-y-full items-center gap-1.5 rounded-md bg-fg px-2 py-0.5 text-xs whitespace-nowrap text-bg"
          style={{ left: (box.x + box.w / 2) * scale, top: box.y * scale - RING_GAP - 4 }}
        >
          <span className="size-2.5 shrink-0 rounded-xs bg-accent" />
          <span className="truncate">{label}</span>
        </span>
      </span>
    </span>
  );
}

/** The still of the place a thing will hang: small, as a picture's thumbnail is, to press and enlarge in place to the card's width; a
 *  skeleton while it is drawn, nothing when it cannot be. `large`: the choice, kept by the card. */
export function PlaceStill({ hang, large, onToggle }: { hang: Hang; large: boolean; onToggle: () => void }) {
  const { still, readers } = useStill(hang);
  const name = nameOf(hang);
  const site = siteOf(hang);
  return (
    <>
      {readers}
      {still === undefined && <StillLoading large={large} />}
      {still && !large && (
        <button
          type="button"
          onClick={onToggle}
          aria-label="Enlarge"
          title={hang.where ?? 'Where it hangs'}
          className={`${stillSize(false)} group relative shrink-0 overflow-hidden border border-border outline-none focus-visible:ring-2 focus-visible:ring-accent`}
        >
          <Round still={still} label={name} near />
          <span className="absolute top-1 right-1 grid size-6 place-items-center rounded-md bg-bg/80 text-fg">
            <Maximize2 size={12} aria-hidden />
          </span>
        </button>
      )}
      {still && large && (
        <div className={`${stillSize(true)} relative overflow-hidden border border-border`}>
          <Round still={still} label={site && hang.title?.trim() ? `${name} · ${site}` : name} near={false} />
          {hang.where && <span className="absolute bottom-2 left-2 rounded-md bg-bg/80 px-2 py-1 text-xs text-fg">{hang.where}</span>}
          <button
            type="button"
            onClick={onToggle}
            aria-label="Shrink"
            className="absolute right-2 bottom-2 grid size-7 place-items-center rounded-md bg-bg/80 text-fg outline-none focus-visible:ring-2 focus-visible:ring-accent"
          >
            <Minimize2 size={12} aria-hidden />
          </button>
        </div>
      )}
    </>
  );
}
