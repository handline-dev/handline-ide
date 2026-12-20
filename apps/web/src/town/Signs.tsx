// What the city shows over each building (signs.ts lays it out for the scale): the whole building to click in, its sign to open its page,
// its counts beside it. Zoomed out, name and counts keep their size on screen on a plate at the roof's edge, and the founder carries a
// tag. The building site's sign is an action: a plate in the accent colour at any scale.
import type { KeyboardEvent, MouseEvent } from 'react';
import type { Founder, Ground } from '#src/town/founder.tsx';
import { AtFeet } from '#src/town/walking.tsx';
import { SIGN_INK, SIGN_PLATE } from '#src/town/palette.ts';
import { DragSpot } from '#src/town/DragSpot.tsx';
import { MoveMark, MovingGroup, type Moving } from '#src/town/reorder.tsx';
import { isPlace } from '#src/town/places.ts';
import { useMenuAt } from '#src/town/CityMenu.tsx';
import type { Box } from '#src/town/people.ts';
import { badgeWidth, platesOf, tagFont, type Measure, type Plate, type Post } from '#src/town/signs.ts';
import type { Door } from '#src/town/street.ts';

/** What the city shows of a building besides its windows: its name, a line under it or in its tooltip, and its counts. `action`: it is
 *  something to do, not a team; `short`: what it reads where there is no room for its name. */
export type Sign = {
  name: string;
  short?: string;
  sub: string;
  /** Its share of Your turn. */
  decisions: number;
  more: number;
  action?: boolean;
  /** What a click on the sign opens: the team's workspace page. */
  page?: string;
  /** Another cluster's, while the town shows several: its name, as the sidebar marks its rows. */
  place?: string;
  /** Faded, building and sign: its cluster does not answer. */
  dim?: boolean;
  /** What the building opens dragged onto a tab bar or a half of the town, when not its page. */
  drags?: string;
};
/** Whether a key pressed on a building goes there, as a click does: Enter or Space, kept from the page. */
function pressed(e: KeyboardEvent): boolean {
  if (e.key !== 'Enter' && e.key !== ' ') return false;
  e.preventDefault();
  return true;
}

/** A count beside a sign, as a pill. */
type Mark = { key: string; text: string; fill: string };

/** A building's counts in the order drawn: its share of Your turn, then its agents past its windows. A stopped agent shows as its red
 *  window, so its sign does not repeat it. */
const marksOf = (sign: Sign): Mark[] =>
  [
    sign.decisions > 0 && { key: 'decisions', text: String(sign.decisions), fill: 'var(--danger)' },
    sign.more > 0 && { key: 'more', text: `+${sign.more}`, fill: 'var(--muted)' },
  ].filter((m) => m !== false);

const widths = new Map<string, number>();
let pen: CanvasRenderingContext2D | null = null;
/** A text's width in the page's bold letters, for each pixel of its height; measured once. */
const measure: Measure = (text) => {
  const known = widths.get(text);
  if (known !== undefined) return known;
  pen ??= document.createElement('canvas').getContext('2d');
  if (!pen) return text.length * 0.6;
  pen.font = `700 100px ${getComputedStyle(document.body).fontFamily}`;
  const w = pen.measureText(text).width / 100;
  widths.set(text, w);
  return w;
};

export function Signs({
  doors,
  signs,
  boxes,
  scale,
  onPick,
  onPage,
  moving = () => undefined,
  arranging = false,
}: {
  doors: Door[];
  signs: Record<string, Sign>;
  boxes: Map<string, Box>;
  scale: number;
  /** A building clicked; `twice` on the second click of a double click. */
  onPick: (door: Door, o: { twice: boolean }) => void;
  /** A sign with a page clicked. */
  onPage: (page: string, title: string) => void;
  /** A workspace's building dragged onto another moves it in the person's order. */
  moving?: (key: string) => Moving | undefined;
  /** The city is being arranged: each building that moves shows it can. */
  arranging?: boolean;
}) {
  const menuAt = useMenuAt();
  // Arranging, a click goes nowhere and opens nothing.
  const [go, open] = arranging ? [() => {}, () => {}] : [onPick, onPage];
  // Zoomed out, the HQ's places (Help, Unread, Tasks, Settings) show no plate: theirs would pile on each other by the HQ's own.
  const plated = scale >= 1 ? doors : doors.filter((d) => !isPlace(d.key));
  const posts = plated.flatMap((d): Post[] => {
    const [s, house, box] = [signs[d.key], boxes.get(`house:${d.key}`), boxes.get(`sign:${d.key}`)];
    if (!s || !house || !box) return [];
    const [roof, marks] = [boxes.get(`eave:${d.key}`)?.y, marksOf(s).map((m) => m.text)];
    return [{ key: d.key, box, room: house.w, row: d.row ?? d.front, roof, name: s.name, short: s.short, sub: s.sub, marks }];
  });
  const plates = new Map(platesOf(posts, scale, measure).map((p) => [p.key, p]));
  return doors.map((d) => {
    const s = signs[d.key];
    const house = boxes.get(`house:${d.key}`);
    const plate = plates.get(d.key);
    if (!s || !house) return null;
    const page = s.page;
    const drags = page ?? s.drags;
    const label = [s.name, s.sub].filter(Boolean).join(' · ');
    const move = moving(d.key);
    return (
      // Tab reaches each building, Enter or Space goes there, as a click does; its name is its tooltip.
      <MovingGroup
        key={d.key}
        moving={move}
        role="button"
        tabIndex={0}
        aria-label={label}
        className="group cursor-pointer outline-none"
        onClick={() => go(d, { twice: false })}
        onDoubleClick={() => go(d, { twice: true })}
        onKeyDown={(e) => pressed(e) && go(d, { twice: false })}
        onContextMenu={() => menuAt(d.key)}
      >
        <title>{s.name}</title>
        <rect
          x={house.x - 1}
          y={house.y - 1}
          width={house.w + 2}
          height={house.h + 2}
          rx={2}
          fill={move?.carried ? SIGN_INK : s.dim ? 'var(--bg)' : 'transparent'}
          fillOpacity={move?.carried ? 0.3 : 0.6}
          stroke={move?.carried ? SIGN_INK : arranging && move ? SIGN_INK : 'transparent'}
          strokeWidth={1.5 / Math.min(1, scale)}
          strokeDasharray={arranging && move && !move.carried ? `${4 / scale} ${3 / scale}` : undefined}
          className="group-hover:stroke-accent group-focus-visible:stroke-accent"
        />
        {drags && <DragSpot box={house} opens={drags} title={s.name} onStart={move?.onPick} onEnd={move?.onEnd} />}
        {arranging && move && <Grip box={house} under={boxes.get(`sign:${d.key}`)} scale={scale} />}
        {move?.side && <MoveMark box={house} side={move.side} scale={scale} />}
        {plate && (
          <g opacity={s.dim ? 0.4 : undefined}>
            <Board plate={plate} marks={marksOf(s)} action={!!s.action} />
            {s.place && <Place plate={plate} text={s.place} />}
          </g>
        )}
        {plate && !page && drags && <DragSpot box={plate} opens={drags} title={s.name} />}
        {plate && page && <PageSpot plate={plate} onOpen={() => open(page, s.name)} />}
      </MovingGroup>
    );
  });
}

/** The handle a building shows while the city is arranged: six dots on a light square, above its sign, as large on screen at any
 *  `scale`. */
function Grip({ box, under, scale }: { box: Box; under?: Box; scale: number }) {
  const size = 18 / scale;
  const [x, y] = [box.x + box.w / 2 - size / 2, (under?.y ?? box.y + box.h) - size - 6 / scale];
  const dots = [-1, 1].flatMap((dx) => [-1, 0, 1].map((dy) => [dx, dy] as const));
  return (
    <g className="pointer-events-none">
      <rect
        x={x}
        y={y}
        width={size}
        height={size}
        rx={size * 0.2}
        fill={SIGN_INK}
        stroke={SIGN_PLATE}
        strokeOpacity={0.3}
        strokeWidth={1 / scale}
      />
      {dots.map(([dx, dy]) => (
        <circle
          key={`${dx}${dy}`}
          cx={x + size / 2 + (dx * size) / 7}
          cy={y + size / 2 + (dy * size) / 4.5}
          r={size / 14}
          fill={SIGN_PLATE}
        />
      ))}
    </g>
  );
}

/** Over a sign with a page: the click that opens it, kept from the building's own. */
function PageSpot({ plate, onOpen }: { plate: Plate; onOpen: () => void }) {
  const stop = (e: MouseEvent) => e.stopPropagation();
  // A double click's second click opens nothing more.
  const open = (e: MouseEvent) => {
    stop(e);
    if (e.detail < 2) onOpen();
  };
  return (
    <rect
      x={plate.x}
      y={plate.y}
      width={plate.w}
      height={plate.h}
      rx={plate.font * 0.25}
      fill="transparent"
      className="hover:stroke-accent"
      strokeWidth={plate.font * 0.12}
      onClick={open}
      onDoubleClick={stop}
    >
      <title>Open page</title>
    </rect>
  );
}

/** A sign: its plate where the building's own is too small or it is an action, its name, the line under it, and its badges in a row
 *  from its right end. */
function Board({ plate, marks, action }: { plate: Plate; marks: Mark[]; action: boolean }) {
  const mid = plate.x + plate.w / 2;
  const ink = action ? 'var(--accent-fg)' : SIGN_INK;
  return (
    <>
      {(action || !plate.drawn) && (
        <rect
          x={plate.x}
          y={plate.y}
          width={plate.w}
          height={plate.h}
          rx={plate.font * 0.25}
          fill={action ? 'var(--accent)' : SIGN_PLATE}
        />
      )}
      <g className="pointer-events-none">
        <text x={mid} y={plate.line + plate.font * 0.35} textAnchor="middle" fontSize={plate.font} fontWeight={700} fill={ink}>
          {plate.name}
        </text>
        {plate.sub && (
          <text
            x={mid}
            y={plate.y + plate.h - plate.subFont * 0.45}
            textAnchor="middle"
            fontSize={plate.subFont}
            fontWeight={500}
            fill={SIGN_INK}
            opacity={0.75}
          >
            {plate.sub}
          </text>
        )}
        <g transform={`translate(${plate.marks.x} ${plate.marks.y}) scale(${plate.marks.scale})`}>
          {marks.map((m, i) => (
            <Badge key={m.key} left={marks.slice(0, i).reduce((n, b) => n + badgeWidth(b.text) + 2, 0)} mark={m} />
          ))}
        </g>
      </g>
    </>
  );
}

/** Whose a building is, as a tag over the middle of its sign and over its counts when they sit there. */
function Place({ plate, text }: { plate: Plate; text: string }) {
  // Its letters a little smaller than the name's.
  const k = (plate.font * 0.8) / 10;
  const top = Math.min(plate.y, plate.marks.y - 8 * plate.marks.scale);
  const [x, y] = [plate.x + plate.w / 2 - (badgeWidth(text) * k) / 2, top - 9 * k];
  return (
    <g className="pointer-events-none" transform={`translate(${x} ${y}) scale(${k})`}>
      <Badge left={0} mark={{ key: 'place', text, fill: SIGN_PLATE }} />
    </g>
  );
}

/** A badge, its left end `left` along the row and its middle on the row's line: a pill. */
const Badge = ({ left, mark: { text, fill } }: { left: number; mark: Mark }) => {
  const w = badgeWidth(text);
  return (
    <>
      <rect x={left} y={-8} width={w} height={16} rx={8} fill={fill} stroke="var(--bg)" strokeWidth={1.5} />
      <text x={left + w / 2} y={3.5} textAnchor="middle" fontSize={10} fontWeight={700} fill="var(--accent-fg)">
        {text}
      </text>
    </>
  );
};

/** The founder's tag zoomed out, under its feet: as large on screen however small the founder is drawn. */
export function YouTag({ founder, ground, scale }: { founder: Founder; ground: Ground; scale: number }) {
  const font = tagFont(scale);
  const [w, h] = [font * 2.7, font * 1.5];
  return (
    <AtFeet ground={() => ground} at={() => founder.get()?.at ?? null} follow={founder.subscribe}>
      <rect x={-w / 2} y={font * 0.2} width={w} height={h} rx={h / 2} fill="var(--accent)" stroke="var(--bg)" strokeWidth={font * 0.12} />
      <text y={font * 0.2 + h / 2 + font * 0.35} textAnchor="middle" fontSize={font} fontWeight={700} fill="var(--accent-fg)">
        You
      </text>
    </AtFeet>
  );
}
