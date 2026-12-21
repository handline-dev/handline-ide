// Where a thing an agent asks to hang will hang: a still of the office round its place, the thing drawn there with an amber ring round it,
// for the card that asks (mode.tsx PlaceStill). Pressed, it opens large. Look only.
import { saidNo, useAgents, useRead, useRequests } from '@handline/app-data';
import { useEffect, useEffectEvent, useMemo, useRef, useState } from 'react';
import { Names, OFFICE_SCALE } from '#src/town/Cast.tsx';
import { useCrowd } from '#src/town/crowd.ts';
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
import { OfficeNow } from '#src/town/spots.ts';
import { hungAt, stillOf, type Hang, type Still } from '#src/town/still.ts';
import { StillLoading, STILL_SIZE } from '#src/town/StillLoading.tsx';
import { inPane, type Pair } from '#src/town/zoom.ts';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, modalText, openModal } from '#src/ui/modal.tsx';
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

/** The office of `still` round the thing, as big as Town shows it, filling the box it is in: its lawn, its names, the ring round the
 *  thing. */
function Round({ still: { src, office, drawn, box } }: { still: Still }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [pw, ph] = useSize(ref, (el) => [el.clientWidth, el.clientHeight] as const, [0, 0] as const);
  const screen = useScreenRatio();
  const scale = wholePixels(OFFICE_SCALE, screen, 'nearest');
  const crowd = useCrowd();
  const evening = useEvening();
  const { floor } = drawn.stage;
  // The thing in the middle, moved the least so the room fills the box it is in, on a whole screen pixel so the pixel art stays sharp.
  const o: Pair = [pw / 2 - (box.x + box.w / 2) * scale, ph / 2 - (box.y + box.h / 2) * scale];
  const at = inPane({ o, size: [drawn.w, drawn.h], pane: [pw, ph], scale, shape: drawn.shape });
  const [left, top] = at.map((v) => Math.round(v * screen) / screen);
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
        <OfficeNow value={office}>
          <Layer drawn={drawn} scale={scale}>
            <Names drawn={drawn} crowd={crowd} scale={scale} hires={false} />
          </Layer>
        </OfficeNow>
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
      </span>
    </span>
  );
}

/** The still small, as a picture's thumbnail is: a skeleton while it is drawn, nothing when it cannot be. */
export function PlaceStill({ hang }: { hang: Hang }) {
  const { still, readers } = useStill(hang);
  const where = hang.where ?? 'Where it hangs';
  const openLarge = (of: Still) =>
    void openModal<void>((close) => (
      <ModalFrame title={where} size="wide" footer={<Button onClick={() => close()}>{modalText.close}</Button>}>
        <div className="overflow-hidden rounded-lg border border-border" style={{ height: `min(65vh, ${of.drawn.h}px)` }}>
          <Round still={of} />
        </div>
      </ModalFrame>
    ));
  return (
    <>
      {readers}
      {still === undefined && <StillLoading />}
      {still && (
        <button
          type="button"
          onClick={() => openLarge(still)}
          title={where}
          className={`${STILL_SIZE} overflow-hidden border border-border outline-none focus-visible:ring-2 focus-visible:ring-accent`}
        >
          <Round still={still} />
        </button>
      )}
    </>
  );
}
