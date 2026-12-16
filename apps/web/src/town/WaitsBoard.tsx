// The HQ's screen: what waits for the founder (waits.ts), the largest thing in the city. The count in a red disc, how many of each kind,
// the first few by title and how many more; a click opens Requests. Close up it fills the screen street.ts builds; zoomed out it is a
// plate over it of the count and the kinds alone, as large on screen at any zoom and over the people.
import { proposalTitle } from '@handline/app-core/requests';
import { useNameOf } from '@handline/app-data';
import type { ReactNode } from 'react';
import { useAllRequests, useTurnByNeed, useTurnCount } from '#src/requests/shared.tsx';
import { leadOf } from '#src/requests/rows.tsx';
import { YOUR_TURN } from '@handline/app-core/shared';
import { useRefs } from '#src/ui/refs.tsx';
import { DragSpot } from '#src/town/DragSpot.tsx';
import { widthOf } from '#src/town/Marks.tsx';
import { cutTo } from '#src/town/marks.ts';
import { SCREEN_IDLE, SCREEN_PLATE, SIGN_INK } from '#src/town/palette.ts';
import type { Box } from '#src/town/people.ts';
import { waitsOf, type Waits } from '#src/town/waits.ts';

/** The plate's unit zoomed out, in pixels on screen: the line under the title is about this tall. */
const PLATE_U = 11;

/** `text` cut with an ellipsis to fit `room` picture pixels at `size` and `weight`: the longest start that fits, found by halving. */
function fit(text: string, { size, weight, room }: { size: number; weight: number; room: number }): string {
  if (widthOf(text, size, weight) <= room) return text;
  // No letter is narrower than a quarter of its height, so nothing longer can fit.
  const most = [...text].slice(0, Math.ceil(room / (size * 0.25))).join('');
  let [lo, hi] = [1, most.length];
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2);
    const short = cutTo(most, mid);
    if (widthOf(short, size, weight) <= room) lo = mid;
    else hi = mid - 1;
  }
  return cutTo(most, lo);
}

/** The Requests tab's Your turn rows, every cluster's, each named as that tab names it; null until this Mac's have been read, or when
 *  they did not load, so the screen stays dark rather than saying nothing waits. */
function useWaits(): Waits | null {
  const all = useAllRequests();
  const nameOf = useNameOf();
  const refs = useRefs();
  const counted = { count: useTurnCount(), by: useTurnByNeed() };
  const own = all?.find((a) => a.cluster === '')?.data;
  if (!all || !own?.loaded || own.failed) return null;
  return waitsOf(
    all.map((a) => a.data.turn),
    counted,
    {
      titleOf: (p) => refs(p.proposal ? proposalTitle(p.proposal, nameOf) : p.title),
      // A proposal has no lead in Requests, where its icon says what it is; the board has no icons.
      leadOf: (p) => (p.task !== null ? `T${p.task}` : leadOf(p) || (p.source === 'proposal' ? 'Proposal' : '')),
    },
  );
}

type FrameProps = { box: Box; u: number; plate: boolean; scale: number; onOpen: () => void; children: ReactNode };

/** The board's frame round `box`: a click on it opens Requests, and it is outlined on hover; `plate`, it has its own dark ground. */
function Frame({ box, u, plate, scale, onOpen, children }: FrameProps) {
  return (
    <g className="group pointer-events-auto cursor-pointer" onClick={onOpen}>
      <title>Open Requests</title>
      <rect
        x={box.x}
        y={box.y}
        width={box.w}
        height={box.h}
        rx={u * 0.4}
        fill={plate ? SCREEN_PLATE : 'transparent'}
        stroke="transparent"
        strokeWidth={1.5 / Math.min(1, scale)}
        className="group-hover:stroke-accent"
      />
      <g className="pointer-events-none" transform={`translate(${box.x} ${box.y})`}>
        {children}
      </g>
      <DragSpot box={box} opens="requests" title="Requests" />
    </g>
  );
}

/** The red disc of the count, grey when nothing waits, and the title beside it; `u` the unit. */
function Head({ waits, u, pad }: { waits: Waits; u: number; pad: number }) {
  const r = u * 1.5;
  const none = waits.count === 0;
  return (
    <>
      <circle cx={pad + r} cy={pad + r} r={r} fill={none ? SCREEN_IDLE : 'var(--danger)'} />
      <text
        x={pad + r}
        y={pad + r + u * 0.62}
        textAnchor="middle"
        fontSize={u * (waits.count > 999 ? 1 : waits.count > 99 ? 1.3 : 1.75)}
        fontWeight={800}
        fill="white"
      >
        {waits.count}
      </text>
      <text x={pad + 2 * r + u * 0.7} y={pad + r + u * 0.5} fontSize={u * 1.45} fontWeight={800} fill={SIGN_INK}>
        {YOUR_TURN}
      </text>
    </>
  );
}

/** Close up: the whole board on the HQ's screen, `box` in the picture. */
export function WaitsBoard({ box, scale, onOpen }: { box: Box; scale: number; onOpen: () => void }) {
  const waits = useWaits();
  if (!waits) return null;
  const parts = waits.summary ? waits.summary.split(' · ') : [];
  const linesAt = (u: number) => wrap(parts, { size: u * 0.95, room: box.w - u * 1.8 });
  // Each line the kinds take beyond the first makes the board's unit smaller, so all of it still fits.
  const first = Math.min(box.h / 12.2, box.w / 15);
  const u = Math.min(box.h / (12.2 + 1.3 * Math.max(0, linesAt(first).length - 1)), box.w / 15);
  const lines = linesAt(u);
  const pad = u * 0.9;
  const font = u * 0.95;
  const line = u * 1.35;
  const sumY = pad + 3 * u + u * 1.3;
  const head = sumY + (lines.length - 1) * u * 1.3 + u * 0.5;
  // The titles line up after the widest task number shown, when any is.
  const leads = waits.top.map((t) => t.lead).filter(Boolean);
  const leadW = leads.length ? Math.max(...leads.map((l) => widthOf(l, font, 600))) + u * 0.6 : 0;
  return (
    <Frame box={box} u={u} plate={false} scale={scale} onOpen={onOpen}>
      <Head waits={waits} u={u} pad={pad} />
      {lines.map((l, i) => (
        <text key={l} x={pad} y={sumY + i * u * 1.3} fontSize={font} fontWeight={600} fill={SIGN_INK} opacity={0.7}>
          {l}
        </text>
      ))}
      {waits.top.map((t, i) => (
        <g key={`${t.lead}:${i}`} transform={`translate(${pad} ${head + i * line + font})`}>
          <text fontSize={font} fontWeight={600} fill={SIGN_INK} opacity={0.6}>
            {t.lead}
          </text>
          <text x={leadW} fontSize={font} fontWeight={600} fill={SIGN_INK}>
            {fit(t.title, { size: font, weight: 600, room: box.w - 2 * pad - leadW })}
          </text>
        </g>
      ))}
      {waits.more > 0 && (
        <text x={pad} y={head + waits.top.length * line + font} fontSize={font * 0.9} fontWeight={600} fill={SIGN_INK} opacity={0.6}>
          {`+${waits.more} more`}
        </text>
      )}
    </Frame>
  );
}

/** `parts` joined with dots into lines no wider than `room` at `size`, as many to a line as fit. */
function wrap(parts: string[], { size, room }: { size: number; room: number }): string[] {
  const lines: string[] = [];
  for (const p of parts) {
    const last = lines.at(-1);
    if (last && widthOf(`${last} · ${p}`, size, 600) <= room) lines[lines.length - 1] = `${last} · ${p}`;
    else lines.push(p);
  }
  return lines;
}

/** Zoomed out: the count, the title and the kinds on a plate as wide as the title, rising from the screen's bottom left so the founder
 *  before the HQ stays in sight, kept inside the picture `w` by `h`. */
export function WaitsPlate({ box, w, h, scale, onOpen }: { box: Box; w: number; h: number; scale: number; onOpen: () => void }) {
  const waits = useWaits();
  if (!waits) return null;
  const u = PLATE_U / scale;
  const pad = u * 0.8;
  const font = u * 0.95;
  const title = pad + 3 * u + u * 0.7 + widthOf(YOUR_TURN, u * 1.45, 800);
  const lines = wrap(waits.summary ? waits.summary.split(' · ') : [], { size: font, room: title - pad });
  const bw = Math.max(title, ...lines.map((l) => pad + widthOf(l, font, 600))) + pad;
  const bh = pad * 2 + 3 * u + lines.length * u * 1.3;
  const at = { x: Math.max(0, Math.min(box.x, w - bw)), y: Math.max(0, Math.min(box.y + box.h - bh, h - bh)), w: bw, h: bh };
  return (
    <Frame box={at} u={u} plate scale={scale} onOpen={onOpen}>
      <Head waits={waits} u={u} pad={pad} />
      {lines.map((l, i) => (
        <text key={l} x={pad} y={pad + 3 * u + (i + 1) * u * 1.3 - u * 0.2} fontSize={font} fontWeight={600} fill={SIGN_INK} opacity={0.7}>
          {l}
        </text>
      ))}
    </Frame>
  );
}
