// A figure walking on a drawn room's floor (the founder, or an agent on its way somewhere): its frame from a sheet of walking frames, at
// the screen's own resolution, drawn with the other people (spritePass.ts) and hidden where the room stands nearer.
import { useEffectEvent, useLayoutEffect, useRef, type ReactNode } from 'react';
import type { Ground } from '#src/town/founder.tsx';
import { NAME_HALO, NAME_INK } from '#src/town/palette.ts';
import { badgeLead, HelperBadge } from '#src/town/nameBadge.tsx';
import { OVER_CHAIR, type Box } from '#src/town/people.ts';
import type { Spot } from '#src/town/walk.ts';
import { byRow, onlyBy, UNDER, type Sprite } from '#src/town/cover.ts';
import type { Sheet, Sitting } from '#src/town/look.ts';
import { SHEET } from '#src/town/sheet.ts';
import { OVER_DESK } from '#src/town/poses.ts';
import { DESK_TOP } from '#src/town/furniture.ts';
import { ACROSS_SEAT } from '#src/town/room.ts';

/** The box of a cell of `sheet` with its feet at floor spot `at`; a cell keeps one empty row under the feet. */
export function boxOn(ground: Pick<Ground, 'toPixel' | 'sprite'>, sheet: Sheet, [x, z]: Spot): Box {
  const [fx, fy] = ground.toPixel(x, 0, z);
  const k = (ground.sprite * SHEET.walk) / (sheet.tall ?? SHEET.walk);
  const [w, h] = [sheet.cell[0] * k, sheet.cell[1] * k];
  return { x: fx - w / 2, y: fy + k - h, w, h };
}

/** Cell `col` of `sheet` standing at `at`, mirrored when `flip`, hidden by whatever of the room stands nearer, a wall see-through
 *  when `see` (the founder). `sit` draws it sitting in `chair` (`head`: how far down its cell the head starts), nothing of it under a seat
 *  `seat` metres high, hidden only by its chair. */
export function walkerSprite(
  key: string,
  ground: Ground,
  { sheet, at, col, flip, sit, see }: { sheet: Sheet; at: Spot; col: number; flip: boolean; sit?: Sitting; see?: boolean },
): Sprite {
  const [x, z] = at;
  const stood = boxOn(ground, sheet, at);
  const [cw, ch] = sheet.cell;
  if (sit?.down) {
    // Across its desk, its body as high over the desk's far edge as a seated agent's facing us, the desk hiding what is under that edge.
    const edge = ground.toPixel(x, DESK_TOP, z + ACROSS_SEAT)[1];
    const y = edge - (stood.h / ch) * OVER_DESK;
    // Its own chair, under and behind it, never hides it, as for an agent sitting there.
    const rule = { ...byRow({ toPixel: ground.toPixel, depthOf: ground.depthOf, at: [x, z + 0.1], less: 0.05 }), seat: sit.chair };
    return { key, url: sheet.url, cell: { x: col * cw, y: 0, w: cw, h: ch }, box: { ...stood, y }, flip, at, shown: edge - y, rule };
  }
  const top = sit ? (ground.boxOf?.(sit.chair)?.y ?? null) : null;
  // Seated, head and shoulders over the chair's back as a seated agent's are.
  const box = sit && top !== null ? { ...stood, y: top - OVER_CHAIR - stood.h * sit.head } : stood;
  return {
    key,
    url: sheet.url,
    cell: { x: col * cw, y: 0, w: cw, h: ch },
    box,
    flip,
    at,
    // Seated, only what is over the seat is drawn, and only its own chair hides it: the desk and screen behind never do.
    shown: sit ? ground.toPixel(x, sit.seat, z)[1] - box.y : undefined,
    rule: sit ? onlyBy(sit.chair) : { ...byRow({ toPixel: ground.toPixel, depthOf: ground.depthOf, at }), skip: UNDER, see },
  };
}

/** `children`, drawn about (0, 0), kept under a walker's feet on the ground `ground` gives now, moved at each step outside React renders:
 *  `at` says where it stands now (null hides them), `follow` hears it or the ground move. */
export function AtFeet({
  ground,
  at,
  follow,
  children,
}: {
  ground: () => Pick<Ground, 'toPixel'> | null;
  at: () => Spot | null;
  follow: (l: () => void) => () => void;
  children: ReactNode;
}) {
  const ref = useRef<SVGGElement>(null);
  const where = useEffectEvent(at);
  const on = useEffectEvent(ground);
  useLayoutEffect(() => {
    const put = () => {
      const el = ref.current;
      const [p, g] = [where(), on()];
      if (!el) return;
      el.style.display = p && g ? '' : 'none';
      if (!p || !g) return;
      const [x, y] = g.toPixel(p[0], 0, p[1]);
      el.setAttribute('transform', `translate(${x} ${y})`);
    };
    put();
    return follow(put);
  });
  return (
    <g ref={ref} className="pointer-events-none">
      {children}
    </g>
  );
}

/** A walker's name, to go under its feet (AtFeet), as each agent's name is; a helper's with its badge before it. */
export function WalkerName({ text, size, halo, helper }: { text: string; size: number; halo: number; helper?: boolean }) {
  return (
    <>
      <text
        x={helper ? badgeLead(size) / 2 : 0}
        y={1 + size}
        textAnchor="middle"
        fontSize={size}
        fontWeight={600}
        fill={NAME_INK}
        stroke={NAME_HALO}
        strokeWidth={halo}
        paintOrder="stroke"
      >
        {text}
      </text>
      {helper && <HelperBadge name={text} top={1} font={size} />}
    </>
  );
}
