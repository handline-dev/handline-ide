// The HQ's screen: what waits for the founder (waits.ts), the largest thing in the city. The count in a red disc, the first few by title
// and how many more; a click opens Requests. Close up it fills the screen street.ts builds; zoomed out it is a plate over it of the count
// and the title alone, as large on screen at any zoom and over the people.
import { useProposalWords } from '@handline/app-data';
import type { ReactNode } from 'react';
import { useAllRequests, useTurnCount } from '#src/requests/shared.tsx';
import { leadOf } from '#src/requests/rows.tsx';
import { useShareAsks } from '#src/requests/ShareAskRows.tsx';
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

/** `text` cut in the middle, its start and its end kept, to fit `room`: for rows whose starts read the same. */
function fitMiddle(text: string, { size, weight, room }: { size: number; weight: number; room: number }): string {
  if (widthOf(text, size, weight) <= room) return text;
  const letters = [...text.trim()];
  const made = (keep: number) => {
    const head = Math.ceil(keep / 2);
    return `${letters.slice(0, head).join('').trimEnd()}…${letters
      .slice(letters.length - (keep - head))
      .join('')
      .trimStart()}`;
  };
  let [lo, hi] = [2, letters.length - 1];
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2);
    if (widthOf(made(mid), size, weight) <= room) lo = mid;
    else hi = mid - 1;
  }
  return made(lo);
}

/** The Requests tab's Your turn rows, every cluster's, each named as that tab names it; null until this Mac's have been read, or when
 *  they did not load, so the screen stays dark rather than saying nothing waits. */
function useWaits(): Waits | null {
  const all = useAllRequests();
  const words = useProposalWords();
  const refs = useRefs();
  const count = useTurnCount();
  const asks = useShareAsks();
  const own = all?.find((a) => a.cluster === '')?.data;
  if (!all || !own?.loaded || own.failed) return null;
  return waitsOf(
    all.map((a) => a.data.turn),
    count,
    {
      titleOf: (p) => refs(p.proposal ? words.title(p.proposal) : p.title),
      // A proposal has no lead in Requests, where its icon says what it is; the board has no icons.
      leadOf: (p) => (p.task !== null ? `T${p.task}` : leadOf(p) || (p.source === 'proposal' ? 'Proposal' : '')),
      // An ask has no task either: the word says what it is, as for a proposal.
      first: asks.map((a) => ({ lead: 'Device', title: `Share ${a.name}` })),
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
  const u = Math.min(box.h / 12.2, box.w / 15);
  const pad = u * 0.9;
  const font = u * 0.95;
  const line = u * 1.35;
  const head = pad + 3 * u + u * 0.8;
  // The titles line up after the widest task number shown, when any is.
  const leads = waits.top.map((t) => t.lead).filter(Boolean);
  const leadW = leads.length ? Math.max(...leads.map((l) => widthOf(l, font, 600))) + u * 0.6 : 0;
  const cutting = { size: font, weight: 600, room: box.w - 2 * pad - leadW };
  // Rows cut to the same start would read alike: those are cut in the middle, where they differ.
  const cut = waits.top.map((t) => `${t.lead}|${fit(t.title, cutting)}`);
  const titles = waits.top.map((t, i) =>
    cut.indexOf(cut[i]) !== i || cut.lastIndexOf(cut[i]) !== i ? fitMiddle(t.title, cutting) : fit(t.title, cutting),
  );
  return (
    <Frame box={box} u={u} plate={false} scale={scale} onOpen={onOpen}>
      <Head waits={waits} u={u} pad={pad} />
      {waits.top.map((t, i) => (
        <g key={`${t.lead}:${i}`} transform={`translate(${pad} ${head + i * line + font})`}>
          <text fontSize={font} fontWeight={600} fill={SIGN_INK} opacity={0.6}>
            {t.lead}
          </text>
          <text x={leadW} fontSize={font} fontWeight={600} fill={SIGN_INK}>
            {titles[i]}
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

/** Zoomed out: the count and the title on a plate, rising from the screen's bottom left so the founder
 *  before the HQ stays in sight, kept inside the picture `w` by `h`. */
export function WaitsPlate({ box, w, h, scale, onOpen }: { box: Box; w: number; h: number; scale: number; onOpen: () => void }) {
  const waits = useWaits();
  if (!waits) return null;
  const u = PLATE_U / scale;
  const pad = u * 0.8;
  const bw = pad + 3 * u + u * 0.7 + widthOf(YOUR_TURN, u * 1.45, 800) + pad;
  const bh = pad * 2 + 3 * u;
  const at = { x: Math.max(0, Math.min(box.x, w - bw)), y: Math.max(0, Math.min(box.y + box.h - bh, h - bh)), w: bw, h: bh };
  return (
    <Frame box={at} u={u} plate scale={scale} onOpen={onOpen}>
      <Head waits={waits} u={u} pad={pad} />
    </Frame>
  );
}
