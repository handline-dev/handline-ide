// The kinds to put in an office as the town draws them (Arrange.tsx, ArrangeTray.tsx), each drawn by the office's own pass (live.ts):
// smaller for the tray, and as it will stand on the floor of the office being arranged.
import { OFFICE_CATALOG, OFFICE_SQUARE } from '@handline/client';
import { useEffect, useState } from 'react';
import * as THREE from 'three';
import '#src/town/kept.ts';
import type { Kind } from '#src/town/arrange.ts';
import { disposeTargets, liveOf, rendererOf, targetsOf, type Live } from '#src/town/live.ts';
import { drawPiece, type Piece } from '#src/town/pieces.ts';
import { boxAround } from '#src/town/projected.ts';
import { pen, type Block, type Room } from '#src/town/room.ts';
import { geometryOf } from '#src/town/scene3d.ts';
import { EDIT_PITCH, viewOf, type View } from '#src/town/view.ts';

/** A picture, in its own pixels: `at`, the middle of its footprint's front edge in it. */
export type Picture = { src: string; w: number; h: number; at: [number, number] };
/** A kind in the tray, and on the floor in the office's picture pixels. */
export type KindPicture = { tray: Picture; floor: Picture };
export type KindPictures = ReadonlyMap<string, KindPicture>;

/** How big a kind is in the tray beside how big it stands in the office, and the most it is there wide or high, in pixels. */
const TRAY_SIZE = 0.9;
const TRAY_MOST = 64;
/** The most a picture is wide or high with the room round it, in pixels. */
const CANVAS = 256;

/** A kind standing alone in a room of its own size; `front`, the middle of its footprint's front edge there, in metres. */
function aloneOf(kind: Kind) {
  const { blocks, put } = pen({ people: [], dark: new Set(), places: [], decisions: 0 });
  drawPiece(put, { kind: kind.piece, args: structuredClone(kind.args) as unknown as Piece['args'] }, OFFICE_SQUARE);
  const at = [0, 2].map((a) => Math.min(...blocks.map((b) => b.from[a])));
  const by = [-at[0], 0, -at[1]];
  const moved = blocks.map((b): Block => ({
    ...b,
    from: b.from.map((v, i) => v + by[i]) as Block['from'],
    to: b.to.map((v, i) => v + by[i]) as Block['to'],
  }));
  const [w, wallH, d] = [0, 1, 2].map((a) => Math.max(...moved.map((b) => b.to[a])));
  const room: Pick<Room, 'blocks' | 'w' | 'd' | 'wallH'> = { blocks: moved, w, d, wallH };
  const { x0, x1, z1 } = kind.bounds;
  return { room, front: [(x0 + x1) / 2 + by[0], z1 + by[2]] as [number, number] };
}

/** What `live` draws through `view`, read back and cut out; null with nothing drawn. */
async function pictureOf(drawing: { renderer: THREE.WebGLRenderer; target: THREE.WebGLRenderTarget; live: Live }, view: View) {
  const { w, h } = view;
  drawing.live.draw(view);
  // Its rows come from the bottom one up.
  const all = new Uint8Array(w * h * 4);
  await drawing.renderer.readRenderTargetPixelsAsync(drawing.target, 0, 0, w, h, all);
  const at = (x: number, y: number) => ((h - 1 - y) * w + x) * 4;
  let [x0, y0, x1, y1] = [w, h, 0, 0];
  for (let y = 0; y < h; y++)
    for (let x = 0; x < w; x++)
      if (all[at(x, y) + 3]) [x0, y0, x1, y1] = [Math.min(x0, x), Math.min(y0, y), Math.max(x1, x + 1), Math.max(y1, y + 1)];
  if (x1 <= x0) throw new Error('nothing was drawn');
  const cut = document.createElement('canvas');
  [cut.width, cut.height] = [x1 - x0, y1 - y0];
  const g = cut.getContext('2d');
  if (!g) throw new Error('no 2d canvas');
  const data = g.createImageData(cut.width, cut.height);
  for (let y = y0; y < y1; y++) {
    const [from, to] = [at(x0, y), at(x1, y)];
    data.data.set(all.subarray(from, to), (y - y0) * cut.width * 4);
  }
  g.putImageData(data, 0, 0);
  return { src: cut.toDataURL(), w: cut.width, h: cut.height, left: x0, top: y0 };
}

/** Every kind drawn on `renderer`, one after another. */
async function drawnBy(renderer: THREE.WebGLRenderer): Promise<KindPictures> {
  const targets = targetsOf(CANVAS, CANVAS);
  const out = new Map<string, KindPicture>();
  let first: Live | null = null;
  for (const kind of OFFICE_CATALOG) {
    const { room, front } = aloneOf(kind);
    const near = viewOf(room);
    const live = liveOf({ renderer, room, geometry: geometryOf(room), view: near, targets });
    if (!first) await live.compile(near, () => true);
    const through = async (view: View): Promise<Picture> => {
      const { left, top, ...cut } = await pictureOf({ renderer, target: targets.shaded, live }, view);
      const [x, y] = view.toPixel(front[0], 0, front[1]);
      return { ...cut, at: [x - left, y - top] };
    };
    const { w, h } = boxAround(room.blocks, near.toPixel);
    const tray = await through(viewOf(room, { s: near.s * Math.min(TRAY_SIZE, TRAY_MOST / Math.max(w, h)) }));
    const floor = await through(viewOf({ ...room, pitch: EDIT_PITCH }, { s: near.s }));
    out.set(kind.id, { tray, floor });
    // The first is kept to the end: three.js lets a program go with the last thing that uses it.
    if (first) live.dispose();
    first ??= live;
  }
  first?.dispose();
  disposeTargets(targets);
  return out;
}

async function drawn(): Promise<KindPictures> {
  const renderer = rendererOf(1, 1);
  // three.js only draws into textures, which take it unconverted.
  renderer.outputColorSpace = THREE.LinearSRGBColorSpace;
  // A graphics context the page took away answers nothing.
  const lost = new Promise<never>((_, reject) =>
    renderer.domElement.addEventListener('webglcontextlost', () => reject(new Error('the graphics context was lost'))),
  );
  try {
    return await Promise.race([drawnBy(renderer), lost]);
  } finally {
    renderer.dispose();
    // Let go of the context itself: the page keeps only a few.
    renderer.forceContextLoss();
  }
}

let made: Promise<KindPictures> | null = null;

/** Every kind's pictures by its id, drawn the first time they are asked for. */
function kindPictures(): Promise<KindPictures> {
  made ??= drawn();
  made.catch(() => (made = null));
  return made;
}

/** Every kind's pictures by its id; null while they are drawn, none when they cannot be. */
export function useKindPictures(): KindPictures | null {
  const [pictures, setPictures] = useState<KindPictures | null>(null);
  useEffect(() => {
    let live = true;
    kindPictures().then(
      (all) => live && setPictures(all),
      (e: unknown) => {
        console.error('kind pictures', e);
        if (live) setPictures(new Map());
      },
    );
    return () => {
      live = false;
    };
  }, []);
  return pictures;
}
