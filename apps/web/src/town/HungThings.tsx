// What hangs in an office, over its picture: the title over each thing, and what takes a click on a screen or an easel with something on
// it. A click walks the founder up to it, which opens it nearby (NearWindow.tsx); a right-click opens, moves, takes down or locks it.
import { useHello, useMe } from '@handline/app-react';
import type { Office } from '@handline/client';
import { Lock, Move, SquareArrowOutUpRight, X } from 'lucide-react';
import { useRef, useState } from 'react';
import { Label, nameSize } from '#src/town/Cast.tsx';
import type { Founder } from '#src/town/founder.tsx';
import { Hanging, hangsOn } from '#src/town/Hanging.tsx';
import { hungIn, isBoard, type Hung } from '#src/town/hung.ts';
import { textWidth } from '#src/town/nameBadge.tsx';
import { cut, lineUp } from '#src/town/names.ts';
import { BESIDE, facingTo, hungKey } from '#src/town/near.ts';
import type { Drawn } from '#src/town/office.ts';
import type { Box } from '#src/town/people.ts';
import { useSpots } from '#src/town/spots.ts';
import { look, padded, pinChord } from '#src/town/Targets.tsx';
import { useHang } from '#src/town/useHang.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { dragsOpen } from '#src/ui/dnd.tsx';
import { ContextMenu, MenuItem } from '#src/ui/Menu.tsx';
import { useNarrow } from '#src/ui/narrow.ts';

/** What hangs in the office `held` as drawn, and going up to one: the founder walks to the free square before it and faces it; `again`,
 *  the one last gone to, comes up again there if it was shut. One with no free square before it opens where the founder is. `pinned`: the piece whose panel is open (Hanging.tsx). */
export function useHung({ held, drawn, founder }: { held: Office | null; drawn: Drawn; founder: Founder }) {
  const [pinned, pin] = useState<string | null>(null);
  const { show } = useTownShown();
  const [again, setAgain] = useState<{ key: string } | null>(null);
  // Something hangs only in an office arranged; one drawn as the town fits it has none.
  const layout = held?.arranged && !drawn.plan.offer ? held.layout : null;
  const hung = held && layout ? hungIn({ workspace: held.workspace, layout, floor: drawn.ground.floor }) : [];
  const goTo = (h: Hung) => {
    pin(null);
    if (!h.at.length) return show(h.opens, h.title);
    const face = () => {
      const me = founder.get();
      if (me) founder.turn(facingTo(me.at, h.where));
    };
    setAgain({ key: hungKey(h) });
    const me = founder.get();
    const there = me && !me.moving && h.at.some((s) => Math.hypot(s[0] - me.at[0], s[1] - me.at[1]) <= BESIDE);
    if (there) face();
    else founder.go(h.at[0], face);
  };
  /** A press on `piece` of the picture: true where it opens its panel or goes up to what hangs on it. */
  const press = (piece: string | null) => {
    const h = hung.find((x) => x.piece === piece);
    const takes = !!piece && hangsOn(held, piece, drawn.plan.offer);
    if (h && !isBoard(h)) goTo(h);
    else pin(takes ? piece : null);
    return !!h || takes;
  };
  return { drawn, hung, again, goTo, press, pinned, close: () => pin(null) };
}
export type HangingNow = ReturnType<typeof useHung>;

type Tall = Drawn['plan']['tall'];

/** Where `h`, standing `tall` metres high, falls on the picture. */
function boxOf(d: Drawn, h: Hung, tall: number): Box {
  const [x0, y0] = d.ground.toPixel(h.foot.x0, tall, h.foot.z1);
  const [x1, y1] = d.ground.toPixel(h.foot.x1, 0, h.foot.z1);
  return { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
}

/** The most a title takes over a thing, in its letters' heights. */
const TITLE_W = 9;

/** The title over each thing hung, as the people's names are written; none over a board of several. */
export function HungTitles({ hung, tall, scale }: { hung: readonly Hung[]; tall: Tall; scale: number }) {
  const root = useRef<SVGGElement>(null);
  const font = nameSize(scale);
  const width = (text: string) => textWidth(text, font);
  const titled = hung.filter((h) => h.one).map((h) => ({ h, text: cut(h.title, TITLE_W * font, width) }));
  useSpots(root, (d) => {
    const labels = titled.map(({ h, text }) => {
      const b = boxOf(d, h, tall.get(h.piece) ?? 1);
      return { item: h.piece, x: b.x + b.w / 2, y: b.y - font * 1.3, text, up: true };
    });
    return new Map(lineUp(labels, font, width).map((l) => [l.item, { x: l.x, y: l.y }]));
  });
  return (
    <g ref={root}>
      {titled.map(({ h, text }) => (
        <g key={h.piece} data-at={h.piece}>
          <Label font={font} text={text} />
        </g>
      ))}
    </g>
  );
}

/** Each screen and easel with something on it, to click (a board's click is the picture's own), and the open panel of a piece. Over
 *  the other targets, so one standing before a desk, or with the founder before it, still takes the click. */
export function HungThings({
  held,
  hanging: { drawn, hung, goTo, pinned, close },
  people,
  scale,
  onArrange,
  pick,
}: {
  held: Office;
  hanging: HangingNow;
  people: readonly { key: string; name: string }[];
  scale: number;
  /** Opens arranging; none for one who may not. `pick` picks a piece in it. */
  onArrange?: () => void;
  pick: (piece: string) => void;
}) {
  const root = useRef<HTMLDivElement>(null);
  const { tall } = drawn.plan;
  const things = hung.filter((h) => !isBoard(h));
  const { show, pin, shows } = useTownShown();
  const owner = useHello()?.role === 'owner';
  const me = useMe();
  const narrow = useNarrow();
  const hang = useHang(held.workspace);
  const move = (piece: string) => {
    onArrange?.();
    pick(piece);
  };
  useSpots(root, (d) => new Map(things.map((h) => [h.piece, padded(boxOf(d, h, tall.get(h.piece) ?? 1))])), scale);
  return (
    <div ref={root} className="pointer-events-none absolute inset-0">
      {things.map((h) => {
        const mine = held.may.hang && !!h.one && (owner || h.one.by === me);
        const items = (
          <>
            <MenuItem icon={<SquareArrowOutUpRight size={14} />} onClick={() => show(h.opens, h.title)}>
              Open
            </MenuItem>
            {onArrange && (owner || !h.lock) && (
              <MenuItem icon={<Move size={14} />} onClick={() => move(h.piece)}>
                Move
              </MenuItem>
            )}
            {mine && (
              <MenuItem icon={<X size={14} />} onClick={() => void hang.unhang(h.piece, h.one!.id)}>
                Take down
              </MenuItem>
            )}
            {owner && held.may.hang && (
              <MenuItem icon={<Lock size={14} />} checked={h.lock} onClick={() => void hang.lock(h.piece, !h.lock)}>
                Lock
              </MenuItem>
            )}
          </>
        );
        return (
          <ContextMenu key={h.piece} items={items} disabled={narrow}>
            <button
              type="button"
              title={h.title}
              data-at={h.piece}
              className={look(shows(h.opens))}
              onClick={(e) => (pinChord(e) ? pin(h.opens, h.title) : goTo(h))}
              {...dragsOpen(h.opens, h.title)}
            />
          </ContextMenu>
        );
      })}
      {pinned && (
        <Hanging key={pinned} held={held} piece={pinned} people={people} toPixel={drawn.ground.toPixel} scale={scale} onClose={close} />
      )}
    </div>
  );
}
