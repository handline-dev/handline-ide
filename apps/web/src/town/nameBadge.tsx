// The Helper badge before a helper's name in an office, as the app's tabs and chat put one before a helper's name: a small dark plate
// with a light rim, as tall as the name. A permanent agent's name has none.
import { NAME_HALO, NAME_INK } from '#src/town/palette.ts';

const WORD = 'Helper';
/** As shares of the name's size: the badge's text, the room on each side of it, the gap to the name, and its rim (1px at an 11px name). */
const [TEXT, PAD, GAP, RIM] = [9 / 11, 3 / 11, 4 / 11, 1 / 11];

let measurer: { ctx: CanvasRenderingContext2D | null; family: string } | null = null;
/** How wide a text is drawn at `font` picture pixels, in the names' weight. */
export function textWidth(text: string, font: number): number {
  measurer ??= { ctx: document.createElement('canvas').getContext('2d'), family: getComputedStyle(document.body).fontFamily };
  if (!measurer.ctx) return text.length * font * 0.62;
  measurer.ctx.font = `600 ${font}px ${measurer.family}`;
  return measurer.ctx.measureText(text).width;
}

const badgeWidth = (font: number) => textWidth(WORD, font * TEXT) + 2 * font * PAD;
/** The room the badge and its gap take before a name of `font`. */
export const badgeLead = (font: number) => badgeWidth(font) + font * GAP;
/** Where the badge goes before `name`, the two centred together on 0. */
export const badgeAt = (name: string, font: number) => `translate(${-(badgeLead(font) + textWidth(name, font)) / 2} 0)`;

/** The badge before `name`, a name `font` tall whose top is at `top`, the two centred together on 0. */
export function HelperBadge({ name, top, font }: { name: string; top: number; font: number }) {
  const [w, rim] = [badgeWidth(font), font * RIM];
  // As tall as the name and level with its letters, which sit low in their line.
  const y = top + font * 0.14;
  return (
    <g data-badge transform={badgeAt(name, font)} className="pointer-events-none">
      <rect
        x={rim / 2}
        y={y + rim / 2}
        width={w - rim}
        height={font - rim}
        fill={NAME_INK}
        stroke={NAME_HALO}
        strokeWidth={rim}
        shapeRendering="crispEdges"
      />
      <text
        x={w / 2}
        y={y + font / 2}
        dominantBaseline="central"
        textAnchor="middle"
        fontSize={font * TEXT}
        fontWeight={600}
        fill={NAME_HALO}
      >
        {WORD}
      </text>
    </g>
  );
}
