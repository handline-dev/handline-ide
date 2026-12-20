// What a lit thing of an office is (Spotlight.tsx): the box round it, from the drawing's cast. Pure, for the tests.
import { HAND_R, handAt } from '#src/town/marks.ts';
import { figureSpan, type Box, type Cast } from '#src/town/people.ts';

/** Picture pixels kept clear round what is lit. */
export const SPOT_PAD = 12;
/** A name's height, in picture pixels, under its top. */
const NAME_H = 10;
/** The least of a person lit under the top of its head, in picture pixels, whoever sits across. */
const HEAD_H = 12;

/** Whether boxes `a` and `b` touch or overlap. */
const touch = (a: Box, b: Box) => a.x <= b.x + b.w && b.x <= a.x + a.w && a.y <= b.y + b.h && b.y <= a.y + a.h;

export const hull = (parts: Box[]): Box => {
  const [x0, y0] = [Math.min(...parts.map((p) => p.x)), Math.min(...parts.map((p) => p.y))];
  const [x1, y1] = [Math.max(...parts.map((p) => p.x + p.w)), Math.max(...parts.map((p) => p.y + p.h))];
  return { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
};

/** What `spot` names in the cast (a person's key, or `mine` for the founder's desk): its figure from the top of its head, its name, its
 *  bubble or Your turn hand, and its own end of its desk while it sits at it, as one box; and where the founder stands by it. Neighbours beside it and,
 *  facing us over a desk, the one sitting across stay out. */
export function litOf(cast: Cast, spot: string): { box: Box; at: [number, number] } | null {
  if (spot === 'mine') return cast.mine ? { box: cast.mine, at: cast.mine.at } : null;
  const head = cast.heads.find((h) => h.key === spot);
  const name = cast.names.find((n) => n.person.key === spot);
  // From the top of its head down to its name under it, or to where its seat hides the rest.
  const below = name && !name.up ? name.y : Infinity;
  const body = cast.figures
    .filter((f) => f.person.key === spot)
    .map((f) => {
      const b = figureSpan(f);
      const cut = f.cut;
      const [y0, y1] = [Math.max(b.y, head?.y ?? b.y), Math.min(b.y + b.h, cut ?? Infinity, below)];
      return { ...b, y: y0, h: Math.max(0, y1 - y0) };
    });
  const desk = cast.desks.find((d) => d.person.key === spot);
  const at = (cast.spots.find((s) => s.person.key === spot) ?? desk)?.at;
  if (!body.length || !at) return null;
  const sits = !!desk && body.some((b) => touch(b, desk));
  const label: Box[] = name ? [{ x: name.x, y: name.up ? name.y - NAME_H : name.y, w: 0, h: NAME_H }] : [];
  const bubbles = cast.bubbles.filter((b) => b.key === spot);
  const asks = cast.figures.find((f) => f.person.key === spot && f.person.activity === 'you')?.person;
  const hand = head && asks && handAt(head, !!asks.visit);
  const marks = hand ? [{ x: hand.x - HAND_R, y: hand.y - HAND_R, w: 2 * HAND_R, h: 2 * HAND_R }] : [];
  const lit = hull([...body, ...label, ...bubbles, ...marks]);
  if (!sits) return { box: lit, at };
  // Its own end of the desk, only the columns its body takes; seen from behind, nothing below its seat.
  const [bx0, bx1] = [Math.min(...body.map((b) => b.x)), Math.max(...body.map((b) => b.x + b.w))];
  const facing = !!head && head.y < desk.y;
  const [x0, x1] = [Math.max(desk.x, bx0), Math.min(desk.x + desk.w, bx1)];
  const endY = facing ? desk.y + desk.h : Math.min(desk.y + desk.h, lit.y + lit.h);
  const box = hull([lit, { x: x0, y: desk.y, w: Math.max(0, x1 - x0), h: Math.max(0, endY - desk.y) }]);
  if (!facing) return { box, at };
  // Facing us over the desk, it ends clear of the head of whoever sits across, never above its own head.
  const atDesk = (h: { x: number; y: number }) => h.x >= bx0 && h.x <= bx1 && h.y > desk.y && h.y < box.y + box.h;
  const across = cast.heads.filter((h) => h.key !== spot && atDesk(h));
  const y1 = Math.max(head.y + HEAD_H, Math.min(box.y + box.h, ...across.map((h) => h.y - SPOT_PAD - 2)));
  return { box: { ...box, h: y1 - box.y }, at };
}

/** What a spot names, one key or several. */
export type SpotKeys = string | readonly string[];

/** The box round each thing `spot` lights that is drawn. */
export const litBoxes = (cast: Cast, spot: SpotKeys): Box[] =>
  (typeof spot === 'string' ? [spot] : spot).flatMap((key) => litOf(cast, key)?.box ?? []);
