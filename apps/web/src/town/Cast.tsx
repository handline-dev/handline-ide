// The people in an office's picture (Inside.tsx): each seated or standing where its place is, or walking to a new one (crowd.ts), and the
// founder among them, all drawn back to front so whoever is nearer covers whoever is behind; the names under them; the bubbles of those
// with mail for the founder.
import { useRead } from '@handline/app-data';
import type { AgentLook } from '@handline/client';
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import { holds, useWalking, type Crowd, type Mover, type Movers } from '#src/town/crowd.ts';
import { founderBox, founderSprite, type Founder, type Walker } from '#src/town/founder.tsx';
import type { Door } from '#src/town/moves.ts';
import { lineUp } from '#src/town/names.ts';
import type { Drawn, Office } from '#src/town/office.ts';
import { useNewest, useOfficeNow, useSpots } from '#src/town/spots.ts';
import { touches } from '#src/town/officeShape.ts';
import { NAME_HALO, NAME_INK } from '#src/town/palette.ts';
import { shadowAt, type Box, type Cast, type Figure } from '#src/town/people.ts';
import { PEOPLE, hashOf } from '@handline/app-core/look';
import { visitTag } from '#src/town/visitors.ts';
import { MAIL_BUBBLE } from '#src/town/sheet.ts';
import { STANDING, walking } from '#src/town/poses.ts';
import { worn } from '#src/town/dress.ts';
import { outlineDots } from '#src/town/outline.ts';
import { AtFeet, boxOn, walkerSprite, WalkerName } from '#src/town/walking.tsx';
import type { Cheering } from '#src/town/cheers.ts';
import { useLook } from '#src/town/look.ts';
import type { Sprite } from '#src/town/cover.ts';
import { useOfficeGL } from '#src/town/OfficePicture.tsx';
import { NEAR_PX, PERSON_PX } from '#src/town/view.ts';
import { badgeAt, badgeLead, HelperBadge, textWidth } from '#src/town/nameBadge.tsx';

const PIXEL = { imageRendering: 'pixelated' } as const;

/** Everyone in the office, the founder among them, back to front in the office's picture (OfficePicture.tsx), each hidden where the room
 *  stands nearer. Each step of a walk is drawn outside React renders, in the frame it was taken. Draws nothing on the page itself. */
export function People({
  founder,
  crowd,
  cheers,
}: {
  founder: Founder;
  crowd: Crowd;
  /** Those celebrating a finished task, who hop where they are. */
  cheers: Cheering;
}) {
  const gl = useOfficeGL();
  const look = useLook();
  const office = useOfficeNow();
  useLayoutEffect(() => {
    if (!gl || !office) return;
    const put = () => {
      const drawn = office.shown();
      if (!drawn) return;
      const [me, movers] = [founder.get(), crowd.get()];
      gl.set({ sprites: castOf({ drawn, me, movers, cheers, look }), shadows: shadowsOf(drawn, me, movers) });
    };
    put();
    const offs = [founder.subscribe(put), crowd.subscribe(put), office.subscribe(put)];
    return () => offs.forEach((off) => off());
  }, [gl, office, founder, crowd, cheers, look]);
  return null;
}

/** Everyone's sprite, back to front: the seated, those walking and the founder (`me`) in `look`. */
function castOf({
  drawn,
  me,
  movers,
  cheers,
  look,
}: {
  drawn: Drawn;
  me: Walker | null;
  movers: Movers;
  cheers: Cheering;
  look: AgentLook;
}) {
  const mine = founderSprite(me, drawn.ground, look);
  const items = [
    ...drawn.cast.figures
      .filter((f) => !movers.has(f.person.key))
      .map((f) => ({ z: f.z, sprites: figureSprites(f, cheers.get(f.person.key)) })),
    ...[...movers].map(([key, m]) => ({ z: m.at[1], sprites: [moverSprite(drawn, key, m)] })),
  ].sort((a, b) => a.z - b.z);
  // Those up to `behind` are behind the founder.
  const behind = me ? items.filter((i) => i.z <= me.at[1]).length : 0;
  return [...items.slice(0, behind).flatMap((i) => i.sprites), ...(mine ? [mine] : []), ...items.slice(behind).flatMap((i) => i.sprites)];
}

/** Everyone of `drawn` where it has them, nobody walking and the founder not there: a still of the office (still.ts). */
export const seatedOf = (drawn: Drawn) => ({
  sprites: [...drawn.cast.figures].sort((a, b) => a.z - b.z).flatMap((f) => figureSprites(f)),
  shadows: drawn.cast.shadows,
});

/** The shadow under each one standing or walking where its figure is drawn now: a walker's under its feet on the way, not waiting where
 *  it goes; none under the founder seated. */
function shadowsOf(drawn: Drawn, me: Walker | null, movers: Movers) {
  const { toPixel } = drawn.ground;
  return [
    ...drawn.cast.shadows.filter((s) => !movers.has(s.key)),
    ...[...movers.values()].map((m) => shadowAt(toPixel, m.at)),
    ...(me && !me.seated ? [shadowAt(toPixel, me.at)] : []),
  ];
}

/** The names under the people and the desks, over everyone, so nobody standing by a desk hides its name; and each walker's under its
 *  feet, moved at each step. */
export function Names({
  drawn,
  crowd,
  scale,
  hires = true,
}: {
  drawn: Drawn;
  crowd: Crowd;
  scale: number;
  /** The empty desk says Hire. */
  hires?: boolean;
}) {
  const walking = useWalking(crowd);
  const font = nameSize(scale);
  const office = useOfficeNow();
  const labels = (d: Drawn) => labelsOf(d, walking, font).filter((l) => hires || l.item.key !== 'hire');
  const root = useRef<SVGGElement>(null);
  // Lined up again from each place the camera passes, outside React renders: where each goes, and how much of it fits.
  useNewest(office, (d) => {
    const lined = new Map(linedNames(d, { walking, font, hires }).map((l) => [l.item.key, l]));
    for (const el of root.current?.querySelectorAll<SVGGElement>('[data-at]') ?? []) {
      const l = lined.get(el.dataset.at ?? '');
      el.style.display = l ? '' : 'none';
      if (!l) continue;
      el.setAttribute('transform', `translate(${l.x} ${l.y})`);
      // The text node React made, so React's own updates still reach it.
      const text = el.querySelector('text')?.firstChild;
      if (text && text.nodeValue !== l.text) text.nodeValue = l.text;
      el.querySelector('[data-badge]')?.setAttribute('transform', badgeAt(l.text, font));
    }
  });
  const follow = (l: () => void) => {
    const offs = [crowd.subscribe(l), ...(office ? [office.subscribe(l)] : [])];
    return () => offs.forEach((off) => off());
  };
  return (
    <g ref={root}>
      {[...walking].map((key) => (
        <AtFeet
          key={`walk:${key}`}
          ground={() => office?.shown()?.ground ?? null}
          at={() => crowd.get().get(key)?.at ?? null}
          follow={follow}
        >
          <WalkerName text={crowd.get().get(key)?.name ?? key} size={font} halo={font * HALO} helper={crowd.get().get(key)?.helper} />
        </AtFeet>
      ))}
      {labels(drawn).map((l) => (
        <g key={l.item.key} data-at={l.item.key}>
          <Label font={font} text={l.text} fill={l.item.fill} helper={!!l.lead} />
        </g>
      ))}
    </g>
  );
}

/** A name where it falls, `lead` the room its Helper badge takes before it (lineUp). */
type NameLabel = Parameters<typeof lineUp<{ key: string; fill: string }>>[0][number];

/** The names of `drawn` lined up as they are drawn (names.ts), `font` picture pixels tall, each keyed `name:<agent>`; those walking left out. */
export const linedNames = (d: Drawn, { walking, font, hires = true }: { walking: ReadonlySet<string>; font: number; hires?: boolean }) =>
  lineUp(
    labelsOf(d, walking, font).filter((l) => hires || l.item.key !== 'hire'),
    font,
    (t) => textWidth(t, font),
  );

/** The names of `drawn` where they fall, those walking left out: theirs move with them. */
function labelsOf({ cast: { names, hire, mine } }: Drawn, walking: ReadonlySet<string>, font: number): NameLabel[] {
  return [
    ...names
      .filter((n) => !walking.has(n.person.key))
      .map((n) => {
        const text = n.person.visit ? visitTag(n.person.visit) : (n.person.tag ?? n.person.name);
        return {
          item: { key: `name:${n.person.key}`, fill: NAME_INK },
          x: n.x,
          y: n.up ? n.y - font : n.y,
          up: n.up,
          lead: n.person.helper ? badgeLead(font) : undefined,
          // A visitor's page shows in its own office.
          after: n.person.pages?.length && !n.person.visit ? font * (GLOBE + GLOBE_GAP) : 0,
          text,
          // A visitor squeezed in line keeps its own name, cutting its office's: those are who wait.
          tail: n.person.visit ? text.slice((n.person.team ?? '').length) : undefined,
        };
      }),
    // In the accent colour: something to do, not somebody.
    ...(hire ? [{ item: { key: 'hire', fill: 'var(--accent)' }, x: hire.name[0], y: hire.name[1], text: '+ Hire' }] : []),
    ...(mine ? [{ item: { key: 'you', fill: NAME_INK }, x: mine.name[0], y: mine.name[1], text: 'You' }] : []),
  ];
}

/** One walking to a new place, or over to a teammate with a paper, in its frame of the walk. */
function moverSprite(drawn: Drawn, key: string, m: Mover): Sprite {
  const pose = walking(m.facing, m.walked, m.errand && holds(m.errand) ? 'paper' : undefined);
  const until = walking(m.facing, m.walked).sheet.url;
  return { ...walkerSprite(key, drawn.ground, { sheet: pose.sheet, at: m.at, col: pose.col, flip: pose.flip }), look: m.look, until };
}

/** A placed person in its pose, sitting or standing still, down to its `cut`; hopping from `cheer` while it
 *  cheers, its chair staying put. Each starts its frames at its own one, so a room does not move in step, yet all of a pose change frame
 *  at once, so the office is drawn again once a frame. */
function figureSprites({ person, look, box, pose, cut, rule, glow, x, z }: Figure, cheer?: number): Sprite[] {
  const f = pose.frames;
  // One that plays its frames now and then starts anywhere in its stretch, so two of them do not play together.
  const steps = f ? f.n + (f.idle ? Math.round(f.idle / f.ms) : 0) : 0;
  const phase = f ? (hashOf(person.key) % steps) * f.ms : 0;
  return [
    {
      key: person.key,
      url: pose.sheet.url,
      look,
      cell: { x: pose.col * pose.sheet.cell[0], y: 0, w: pose.sheet.cell[0], h: pose.sheet.cell[1] },
      box,
      flip: pose.flip,
      frames: pose.frames && { ...pose.frames, phase },
      shown: cut === undefined ? undefined : cut - box.y,
      hop: cheer,
      rule,
      glow,
      at: [x, z],
      back: pose.name.endsWith('-back'),
    },
  ];
}

/** The bubbles over those with mail for the founder, once they sit. */
export function Bubbles({ drawn, crowd }: { drawn: Drawn; crowd: Crowd }) {
  const walking = useWalking(crowd);
  const root = useRef<SVGGElement>(null);
  useSpots(root, (d) => new Map(d.cast.bubbles.map((b) => [b.key, b])));
  return (
    <g ref={root} className="pointer-events-none">
      {drawn.cast.bubbles
        .filter((b) => !walking.has(b.key))
        .map((b) => (
          <g key={b.key} data-at={b.key}>
            <image href={MAIL_BUBBLE} width={b.w} height={b.h} style={PIXEL} />
          </g>
        ))}
    </g>
  );
}

/** Whether anyone, the founder or a person walking, reaches into the front wall, which then goes see-through: renders only when that
 *  changes. */
export function useSeeThrough(office: Office, founder: Founder, crowd: Crowd): boolean {
  const follow = (l: () => void) => {
    const offs = [founder.subscribe(l), crowd.subscribe(l), office.subscribe(l)];
    return () => offs.forEach((off) => off());
  };
  return useSyncExternalStore(follow, () => {
    const [d, me] = [office.shown(), founder.get()];
    if (!d) return false;
    const reaches = (b: Box) => touches(d.front.top, b);
    const movers = crowd.get();
    // One walking reaches into it from where it is now, not from where it goes.
    return (
      d.front.people.some((key) => !movers.has(key)) ||
      (!!me && reaches(founderBox(d.ground, me.at))) ||
      [...movers.values()].some((m) => reaches(boxOn(d.ground, STANDING.sheet, m.at)))
    );
  });
}

/** How near the door one walking opens it: about half a second's walk. */
const NEAR = 0.5;

/** Which way someone near the door walks through it now: `in`, `out`, or nobody. */
export function useThroughDoor(crowd: Crowd, door: Door | undefined): 'in' | 'out' | null {
  return useSyncExternalStore(crowd.subscribe, () => {
    const near = (at: [number, number]) => !!door && Math.abs(at[0] - door.inside[0]) < NEAR && at[1] > door.inside[1] - NEAR;
    const m = [...crowd.get().values()].find((m) => near(m.at));
    if (!m) return null;
    return m.leaving ? 'out' : 'in';
  });
}

/** The globe right of the name of one with a web page open (Globes.tsx): its size and its space from the name, in name heights. */
export const [GLOBE, GLOBE_GAP] = [14 / 11, 4 / 11];
/** A name's size in picture pixels: 11px on screen. */
export const nameSize = (scale: number) => 11 / scale;
/** The size an office is drawn at, whatever the pane: a person NEAR_PX tall. */
export const OFFICE_SCALE = NEAR_PX / PERSON_PX;

/** A name's halo, for its size. */
const HALO = 2.5 / 11;

/** A name under a person or desk, centred on 0 with its top at 0, `font` picture pixels tall, in the names' ink unless `fill` gives
 *  another; a helper's with its badge before it, after it in the page so the name is the first text. */
export function Label({ font, text, fill = NAME_INK, helper }: { font: number; text: string; fill?: string; helper?: boolean }) {
  return (
    <>
      <text
        x={helper ? badgeLead(font) / 2 : 0}
        y={font}
        textAnchor="middle"
        fontSize={font}
        fontWeight={600}
        fill={fill}
        stroke={NAME_HALO}
        strokeWidth={font * HALO}
        paintOrder="stroke"
        className="pointer-events-none"
      >
        {text}
      </text>
      {helper && <HelperBadge name={text} top={0} font={font} />}
    </>
  );
}

/** The dotted outline's grid, in sheet pixels: a dot is a cell of it. */
const DOT = 2;
/** The standing figure's dotted outline as an image, once made. */
let outline: Promise<string> | null = null;

/** The standing figure's dotted outline, drawn from its sheet once it is made. */
function outlineOf(): Promise<string> {
  if (!outline) {
    outline = worn(STANDING.sheet.url, PEOPLE[0]).then(dotted);
    outline.catch(() => {
      outline = null;
    });
  }
  return outline;
}

/** The dotted outline of the standing figure on its sheet, as an image url. */
function dotted(sheet: HTMLCanvasElement): string {
  const [cw, ch] = STANDING.sheet.cell;
  const read = Object.assign(document.createElement('canvas'), { width: cw, height: ch }).getContext('2d')!;
  read.drawImage(sheet, -STANDING.col * cw, 0);
  const rgba = read.getImageData(0, 0, cw, ch).data;
  const alpha = Array.from({ length: cw * ch }, (_, i) => rgba[i * 4 + 3]);
  const out = Object.assign(document.createElement('canvas'), { width: Math.ceil(cw / DOT), height: Math.ceil(ch / DOT) });
  const pen = out.getContext('2d')!;
  pen.fillStyle = NAME_INK;
  for (const [x, y] of outlineDots({ alpha, w: cw, h: ch, step: DOT })) pen.fillRect(x, y, 1, 1);
  return out.toDataURL();
}

/** The HQ's dotted person, before the empty sofa where the next agent pinned would sit; none while there is no team to hire into, as in Targets.tsx. */
export function JoinOutline({ join }: { join: NonNullable<Cast['join']> }) {
  const [url, setUrl] = useState<string | null>(null);
  const root = useRef<SVGGElement>(null);
  useSpots(root, (d) => new Map(d.cast.join ? [['join', d.cast.join.cell]] : []));
  useEffect(() => {
    let live = true;
    outlineOf().then(
      (u) => live && setUrl(u),
      () => {},
    );
    return () => {
      live = false;
    };
  }, []);
  const teams = useRead('workspaces.list', {}).data?.workspaces.length ?? 0;
  if (!url || !teams) return null;
  const [cw, ch] = STANDING.sheet.cell;
  // The grid's last cells reach past the cell: the image is drawn that much bigger, at the sheet's scale.
  const [gw, gh] = [Math.ceil(cw / DOT) * DOT, Math.ceil(ch / DOT) * DOT];
  const k = join.cell.w / cw;
  return (
    <g ref={root} className="pointer-events-none">
      <g data-at="join">
        <image href={url} width={gw * k} height={gh * k} style={PIXEL} />
      </g>
    </g>
  );
}
