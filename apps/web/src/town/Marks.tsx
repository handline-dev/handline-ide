// What an office shows over its people (marks.ts, pops.ts decide): a pause sign on hold, an hourglass at rest on another's task, the
// Your turn hand on one that asks the viewer, a red warning on a fault, a task's steps as a
// bar, and a speech bubble while one speaks. Vector in picture pixels, so it stays crisp at any size; takes no click; none while walking.
import { useRef } from 'react';
import { useMe } from '@handline/app-react';
import { useWalking, type Crowd } from '#src/town/crowd.ts';
import { HAND_R, handAt, markOf, stepsOf, type At, type Mark } from '#src/town/marks.ts';
import type { Person } from '#src/town/model.ts';
import type { Drawn } from '#src/town/office.ts';
import { NAME_HALO, NAME_INK, NAME_MUTED, STEP_DONE, STEP_LEFT } from '#src/town/palette.ts';
import { POP_MS, usePops, type Pop } from '#src/town/pops.ts';
import { useElapsed, type Cheering } from '#src/town/cheers.ts';
import { Cheer, CHEER_CSS } from '#src/town/Cheer.tsx';
import { useSpots } from '#src/town/spots.ts';
import { STATE } from '#src/ui/taskLook.tsx';

let pen: CanvasRenderingContext2D | null | undefined;
let family = '';
/** How wide `text` is drawn `size` picture pixels tall at `weight`, in the page's own font; a guess where nothing can measure. Measured
 *  at that very size: a font spaces its letters wider the smaller it is set, and the picture's text is set small and drawn enlarged. */
export function widthOf(text: string, size: number, weight: number): number {
  if (pen === undefined) pen = document.createElement('canvas').getContext('2d');
  if (!pen) return text.length * size * 0.62;
  family ||= getComputedStyle(document.body).fontFamily;
  pen.font = `${weight} ${size}px ${family}`;
  return pen.measureText(text).width;
}

/** A pause sign in a round badge, in a quiet colour: waiting by design. */
function Paused() {
  return (
    <>
      <circle r={4.8} fill={NAME_HALO} stroke={NAME_MUTED} strokeWidth={0.9} />
      <path d="M-1.6 -2.2V2.2M1.6 -2.2V2.2" stroke={NAME_MUTED} strokeWidth={1.5} strokeLinecap="round" />
    </>
  );
}

/** An hourglass in a round badge, in the quiet colour of the pause sign: at rest until another's task is done. */
function Waiting() {
  return (
    <>
      <circle r={4.8} fill={NAME_HALO} stroke={NAME_MUTED} strokeWidth={0.9} />
      <path d="M-2 -2.6H2M-2 2.6H2M-1.5 -2.6L1.5 2.6M1.5 -2.6L-1.5 2.6" stroke={NAME_MUTED} strokeWidth={1.1} strokeLinecap="round" />
    </>
  );
}

/** The task pill's Your turn, a hand on the waiting colour: it asks the viewer something, or rests until a task on them is done. */
function YourTurn() {
  const Hand = STATE.waiting.icon;
  return (
    <>
      <circle r={HAND_R} fill="var(--warning)" stroke={NAME_INK} strokeWidth={0.7} />
      <Hand x={-5} y={-5} size={10} strokeWidth={2.4} color={NAME_HALO} />
    </>
  );
}

/** A red warning triangle: stopped on a fault. */
function Warning() {
  const d = 'M0 -4.8L5.2 3.9H-5.2Z';
  return (
    <>
      <path d={d} fill={NAME_HALO} stroke={NAME_HALO} strokeWidth={2.6} strokeLinejoin="round" />
      <path d={d} fill="var(--danger)" stroke="var(--danger)" strokeWidth={1.2} strokeLinejoin="round" />
      <path d="M0 -2.1V1" stroke={NAME_HALO} strokeWidth={1.3} strokeLinecap="round" />
      <circle cy={2.7} r={0.75} fill={NAME_HALO} />
    </>
  );
}

/** A person's mark beside the head whose top's middle is `head`, or over it for one standing in line (`inLine`). */
function StateMark({ mark, head, inLine }: { mark: Mark; head: At; inLine: boolean }) {
  const at = mark === 'you' ? handAt(head, inLine) : { x: head.x + 9, y: head.y };
  return (
    <g className="pointer-events-none" transform={`translate(${at.x} ${at.y})`}>
      {mark === 'held' ? <Paused /> : mark === 'error' ? <Warning /> : mark === 'you' ? <YourTurn /> : <Waiting />}
    </g>
  );
}

/** The steps done of a person's task as a thin bar with the count beside it, centred over (x, y). */
function Steps({ steps, x, y }: { steps: { text: string; part: number }; x: number; y: number }) {
  // One light pill holds the bar and the count, so both read over a lit screen as over the floor.
  const [bar, tall, size, pad] = [13, 2.4, 4.8, 1.6];
  const [w, h] = [pad + bar + 1.4 + widthOf(steps.text, size, 700) + pad, size + 1.6];
  return (
    <g className="pointer-events-none" transform={`translate(${x - w / 2} ${y - h})`}>
      <rect width={w} height={h} rx={h / 2} fill={NAME_HALO} stroke={NAME_INK} strokeWidth={0.7} />
      <rect x={pad} y={(h - tall) / 2} width={bar} height={tall} rx={tall / 2} fill={STEP_LEFT} />
      {steps.part > 0 && (
        <rect x={pad} y={(h - tall) / 2} width={Math.max(tall, bar * steps.part)} height={tall} rx={tall / 2} fill={STEP_DONE} />
      )}
      <text x={pad + bar + 1.4} y={h / 2 + size * 0.36} fontSize={size} fontWeight={700} fill={NAME_INK}>
        {steps.text}
      </text>
    </g>
  );
}

const POP_CSS = '@keyframes town-pop{0%{opacity:0;translate:0 1.5px}5%{opacity:1;translate:0 0}85%{opacity:1}100%{opacity:0}}';

/** A speech bubble saying `pop.text` over the head at `head`, its tail to the head, kept inside a picture `w` wide, drawn about the head;
 *  it fades as its time ends. */
function Speech({ pop, head, w, scale }: { pop: Pop; head: At; w: number; scale: number }) {
  // Drawn late (after a cheer, or once its person sits), it fades on time.
  const skip = useElapsed(pop.at);
  const size = Math.min(10 / scale, 6);
  const [bw, bh] = [widthOf(pop.text, size, 600) + size * 1.2, size * 1.7];
  const x = Math.min(Math.max(head.x - bw / 2, 2), Math.max(2, w - bw - 2));
  const y = Math.max(1, head.y - 6 - bh);
  const tail = Math.min(Math.max(head.x, x + bh / 2 + 1), x + bw - bh / 2 - 1);
  return (
    <g
      className="pointer-events-none"
      transform={`translate(${-head.x} ${-head.y})`}
      style={{ animation: `town-pop ${POP_MS}ms ease-out ${-skip}ms forwards` }}
    >
      <rect x={x} y={y} width={bw} height={bh} rx={bh / 2} fill={NAME_HALO} stroke={NAME_INK} strokeWidth={0.8} />
      <path
        d={`M${tail - 1.6} ${y + bh - 0.5} L${tail} ${head.y - 1.5} L${tail + 1.6} ${y + bh - 0.5}`}
        fill={NAME_HALO}
        stroke={NAME_INK}
        strokeWidth={0.8}
        strokeLinejoin="round"
      />
      <text x={x + bw / 2} y={y + bh / 2 + size * 0.35} textAnchor="middle" fontSize={size} fontWeight={600} fill={NAME_INK}>
        {pop.text}
      </text>
    </g>
  );
}

/** Over the people of an office, once they sit: the mark of each one on hold, stopped, waiting or asking, the steps of the task of each one at
 *  work, a speech bubble while it speaks (in place of the steps while it shows), and a cheer over each one that just finished
 *  a task (in place of everything else). `people` is the newest, those standing in line among them. */
export function Marks(props: MarkProps) {
  const me = useMe();
  const pops = usePops();
  return <MarksOf {...props} me={me} pops={pops} />;
}

type MarkProps = {
  drawn: Drawn;
  crowd: Crowd;
  people: readonly Person[];
  scale: number;
  cheers: Cheering;
};

/** Marks as `me`, the person viewing, sees them, with `pops` speaking: for a page that has neither of the app's stores. */
export function MarksOf({ drawn, crowd, people, scale, cheers, me, pops }: MarkProps & { me: string; pops: readonly Pop[] }) {
  const walking = useWalking(crowd);
  const byKey = new Map(people.map((p) => [p.key, p]));
  const seated = drawn.cast.heads.filter((h) => !walking.has(h.key));
  // Each drawn about its head, which passing a place moves outside React renders.
  const root = useRef<SVGGElement>(null);
  useSpots(root, (d) => new Map(d.cast.heads.map((h) => [h.key, h])));
  const over = (h: Drawn['cast']['heads'][number]) => {
    const cheer = cheers.get(h.key);
    if (cheer) return <Cheer key={`${h.key}:${cheer}`} x={0} y={0} began={cheer} />;
    const p = byKey.get(h.key);
    const mark = p && markOf(p, me);
    if (mark) return <StateMark key={h.key} mark={mark} head={{ x: 0, y: 0 }} inLine={!!p.visit} />;
    const steps = p?.activity === 'working' && stepsOf(p.steps);
    if (!steps || pops.some((pop) => pop.key === h.key)) return null;
    return <Steps key={h.key} steps={steps} x={0} y={-3} />;
  };
  return (
    <g ref={root}>
      <style>{POP_CSS + CHEER_CSS}</style>
      {seated.map((h) => (
        <g key={h.key} data-at={h.key}>
          {over(h)}
        </g>
      ))}
      {pops.map((pop) => {
        const head = !cheers.has(pop.key) && seated.find((h) => h.key === pop.key);
        return (
          head && (
            <g key={`${pop.key}:${pop.at}`} data-at={head.key}>
              <Speech pop={pop} head={head} w={drawn.w} scale={scale} />
            </g>
          )
        );
      })}
    </g>
  );
}
