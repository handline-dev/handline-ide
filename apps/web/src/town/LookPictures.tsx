// The pictures the look editor shows: a person standing, its bust and its head, each cut from what Town draws.
import type { AgentLook } from '@handline/client';
import { useEffect, useRef } from 'react';
import { worn } from '#src/town/dress.ts';
import { founderPose, type Facing } from '#src/town/poses.ts';
import { useNarrow } from '#src/ui/narrow.ts';

/** The rows over any standing head, left out of the preview. */
const ABOVE = 10;
const ZOOM = { wide: 5, narrow: 3 };

/** `look` standing, seen from its `facing`. */
export function Preview({ look, facing }: { look: AgentLook; facing: Facing }) {
  const [cw, ch] = founderPose(look, facing, 0).sheet.cell;
  return <Figure look={look} facing={facing} box={[0, ABOVE, cw, ch - ABOVE]} zoom={useNarrow() ? ZOOM.narrow : ZOOM.wide} />;
}

/** The part of a standing person's cell from over a hat to the waist, as [x, y, w, h]: a kind of top shows with what it wears on the head. */
const BUST = [2, 8, 44, 56] as const;
const BUST_ZOOM = 1.5;

/** `look` from the waist up, toward the viewer. */
export const Bust = ({ look }: { look: AgentLook }) => <Figure look={look} facing="down" box={BUST} zoom={BUST_ZOOM} />;

/** The part of the same cell the head is in, to the shoulders. */
const HEAD = [8, 12, 32, 40] as const;

/** `look`'s head toward the viewer, in its own skin and over a plain top. */
export const Head = ({ look: { head, top, bottom } }: { look: AgentLook }) => (
  <Figure look={{ head, top, bottom }} facing="down" box={HEAD} zoom={BUST_ZOOM} />
);

/** The part `box` of `look`'s standing cell, seen from its `facing`. */
function Figure({ look, facing, box: [x, y, w, h], zoom }: { look: AgentLook; facing: Facing; box: readonly number[]; zoom: number }) {
  const { sheet, col, flip } = founderPose(look, facing, 0);
  return <Crop make={worn} url={sheet.url} look={look} box={[col * sheet.cell[0] + x, y, w, h]} flip={flip} zoom={zoom} />;
}

/** The part `box` of the picture `make` (one of dress.ts) makes of the sheet at `url` for `look`; the last one drawn shows until it is. */
function Crop({
  make,
  url,
  look,
  box: [x, y, w, h],
  zoom,
  flip = false,
}: {
  make: typeof worn;
  url: string;
  look: AgentLook;
  box: readonly number[];
  zoom: number;
  flip?: boolean;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    let live = true;
    make(url, look).then(
      (img) => {
        const g = ref.current?.getContext('2d');
        if (!live || !g) return;
        g.setTransform(flip ? -1 : 1, 0, 0, 1, flip ? w : 0, 0);
        g.clearRect(0, 0, w, h);
        g.drawImage(img, x, y, w, h, 0, 0, w, h);
      },
      (e: unknown) => console.error('look preview', e),
    );
    return () => {
      live = false;
    };
  }, [make, url, look, flip, x, y, w, h]);
  const style = { width: w * zoom, height: h * zoom, imageRendering: 'pixelated' } as const;
  return <canvas ref={ref} width={w} height={h} aria-hidden className="shrink-0" style={style} />;
}
