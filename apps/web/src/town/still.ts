// A still of an office with a thing drawn where it will hang (PlaceStill.tsx): laid out once by the offices' worker, drawn once by a graphics
// context of its own (officeGL.ts) and kept as a picture. One is drawn at a time and its context let go, so many cards hold none.
import type { Proposal } from '@handline/client';
import { footprintOf } from '#src/town/arrange.ts';
import { nextPiece, withOp } from '#src/town/laid.ts';
import type { House } from '#src/town/model.ts';
import { screenKind } from '#src/town/monitors.tsx';
import { officeStore, workerPort, type Drawn, type Office } from '#src/town/office.ts';
import { officeGLOf } from '#src/town/officeGL.ts';
import { wallRowsOf } from '#src/town/OfficePicture.tsx';
import { touches } from '#src/town/officeShape.ts';
import { STOP } from '#src/town/officeWork.ts';
import type { Art, OfficeLayout } from '#src/town/offer.ts';
import type { Box } from '#src/town/people.ts';
import { boxAround } from '#src/town/projected.ts';

/** What an agent asks to hang, with the place the daemon has for it. */
export type Hang = NonNullable<Proposal['hang']>;

/** An office with the thing hung in it, and the piece it hangs on. */
export type HungAt = { layout: OfficeLayout; piece: string };

/** The still: the office's picture `src`, a picture pixel to an image pixel, and the `box` round the piece in it; `office`, for what is
 *  drawn over it. */
export type Still = { src: string; office: Office; drawn: Drawn; box: Box };

/** `layout` with the thing hung at its place: on the piece it names, or on the new stand it gets; null with no such place in it. */
export function hungAt(layout: OfficeLayout, { place, kind, ref, title }: Pick<Hang, 'place' | 'kind' | 'ref' | 'title'>): HungAt | null {
  if (!place) return null;
  // Whose it is and when it was hung is not drawn.
  const by = { me: '', at: 0 };
  const { stand, at } = place;
  const stood = stand && at ? withOp(layout, { op: 'place', kind: stand, at }, by) : layout;
  const piece = place.piece ?? nextPiece(layout);
  if (!stood.pieces.some((p) => p.id === piece)) return null;
  return { piece, layout: withOp(stood, { op: 'hang', piece, pin: { kind, ref, title } }, by) };
}

/** The longest a still waits to be laid out, and then for the people's pictures: past that, it is taken without those that have not come. */
const WAIT_MS = 8_000;

/** The office laid out once for `input`, seen from across `x` metres. */
function laidOut(input: Parameters<Office['want']>[0], x: number): Promise<{ office: Office; drawn: Drawn }> {
  const office = officeStore(workerPort(), { stop: Math.round(x / STOP) });
  return new Promise((resolve, reject) => {
    office.want(input);
    const close = office.open();
    const timer = setTimeout(() => {
      close();
      reject(new Error('the office was not laid out in time'));
    }, WAIT_MS);
    office.subscribe(() => {
      clearTimeout(timer);
      close();
      const drawn = office.laid();
      if (drawn) resolve({ office, drawn });
      else reject(new Error(office.failed() ?? 'not laid out'));
    });
  });
}

/** `drawn` drawn whole, as an image. */
function imageOf({ drawn, house, box, evening }: { drawn: Drawn; house: House; box: Box; evening: number }): Promise<string> {
  const { w, h, front } = drawn;
  const canvas = document.createElement('canvas');
  const kinds = new Map(house.people.map((p) => [p.key, screenKind(p.motion, { page: !!p.pages?.length })]));
  let [resolve, reject] = [(_src: string) => {}, (_why: Error) => {}];
  const image = new Promise<string>((done, failed) => ([resolve, reject] = [done, failed]));
  let late = false;
  const gl = officeGLOf(canvas, {
    lost: () => reject(new Error('the graphics context was lost')),
    // Read in the task that drew it, while the canvas still holds it.
    drawn: (whole) => (whole || late) && resolve(canvas.toDataURL()),
  });
  gl.set({
    plan: drawn.plan,
    eye: drawn.lean.eye,
    scale: 1,
    ratio: 1,
    origin: [0, 0],
    canvas: [w, h],
    // Nobody is drawn: the thing is what the still is of, and no one stands over it.
    sprites: [],
    shadows: [],
    screens: drawn.screens.map((s) => ({ ...s, kind: kinds.get(s.key) ?? 'scroll', frame: 0 })),
    // The front wall hides neither who sits behind it nor the thing.
    seeThrough: front.people.length > 0 || touches(front.top, box),
    wallRows: wallRowsOf(drawn),
    evening,
  });
  let timer: ReturnType<typeof setTimeout>;
  const wait = () => {
    timer = setTimeout(() => {
      // Nothing is drawn in a window out of sight: it waits as long again from when it is back.
      if (document.hidden) return document.addEventListener('visibilitychange', wait, { once: true });
      late = true;
      gl.set({});
      // Nothing to take even now: its room was never ready.
      setTimeout(() => reject(new Error('the office was not drawn in time')));
    }, WAIT_MS);
  };
  wait();
  return image.finally(() => {
    clearTimeout(timer);
    document.removeEventListener('visibilitychange', wait);
    gl.dispose();
  });
}

let last: Promise<unknown> = Promise.resolve();

/** `run` once every still asked for before it is drawn. */
function inTurn<T>(run: () => Promise<T>): Promise<T> {
  const mine = last.then(run);
  last = mine.catch(() => null);
  return mine;
}

/** The still of `house`'s office with the thing hung `at`; null when it is no longer `wanted` by its turn. */
export function stillOf(
  { house, at: { layout, piece }, art, evening }: { house: House; at: HungAt; art: Art; evening: number },
  wanted: () => boolean,
): Promise<Still | null> {
  return inTurn(async () => {
    if (!wanted()) return null;
    const foot = footprintOf(
      layout,
      layout.pieces.find((p) => p.id === piece)!,
    );
    const input = { house, dark: '', density: 'roomy', layout: 0, arranged: { version: 0, layout }, art } as const;
    const { office, drawn } = await laidOut(input, (foot.x0 + foot.x1) / 2);
    const tall = drawn.plan.tall.get(piece) ?? 0;
    const box = boxAround([{ from: [foot.x0, 0, foot.z0], to: [foot.x1, tall, foot.z1] }], drawn.ground.toPixel);
    return { src: await imageOf({ drawn, house, box, evening }), office, drawn, box };
  });
}
