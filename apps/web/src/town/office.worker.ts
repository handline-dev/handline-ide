// The offices' worker: lays out every office the page shows (officeWork.ts), off the page's thread. The page says what each should show
// (Ask); the latest ask wins, so a burst of changes lays out once, and each answer hands its arrays over without a copy.
import { officeOf, type Input, type Plan, type Shot, type Work } from '#src/town/officeWork.ts';

/** What the page wants office `id` to show: laid out from `input` (sent when `sig` changes), placed from place `stop` (the door's when
 *  null); or `close`, gone. */
export type Ask = { id: number; sig: string; input?: Input; stop: number | null } | { id: number; close: true };
/** Where things fall from a place, with the plan when it was laid out again; or why it could not be laid out. */
export type Answer = { id: number; plan?: Plan; shot: Shot } | { id: number; failed: string };

type Wanted = { sig: string; input: Input; stop: number | null };
type Held = { want: Wanted; work: Work | null; sig: string; stop: number; failed?: string };

const held = new Map<number, Held>();
let queued = false;

/** The arrays a plan hands over. */
const arraysOf = (plan: Plan) =>
  [plan.inside, plan.front.geometry].flatMap((g) => Object.values(g.attributes).map((a) => a.array.buffer as ArrayBuffer));

const post = (answer: Answer, moved: ArrayBuffer[]) => (self as unknown as Worker).postMessage(answer, moved);

/** Office `id` brought to what it wants: laid out again when that changed, placed again when the place did. */
function step(id: number, h: Held) {
  const { want } = h;
  const fresh = !h.work || h.sig !== want.sig;
  if (fresh) {
    h.work = officeOf(want.input);
    h.sig = want.sig;
  }
  const work = h.work!;
  const stop = work.clamp(want.stop ?? work.plan.start);
  if (!fresh && stop === h.stop) return;
  h.stop = stop;
  const plan = fresh ? work.plan : undefined;
  post({ id, plan, shot: work.shot(stop) }, plan ? arraysOf(plan) : []);
}

function run() {
  queued = false;
  for (const [id, h] of held) {
    // One that failed waits for something new to show; the others are laid out all the same.
    if (h.failed === h.want.sig) continue;
    try {
      step(id, h);
    } catch (e) {
      h.failed = h.want.sig;
      post({ id, failed: e instanceof Error ? e.message : String(e) }, []);
    }
  }
}

self.onmessage = ({ data: ask }: MessageEvent<Ask>) => {
  const h = held.get(ask.id);
  if ('close' in ask) {
    held.delete(ask.id);
    return;
  }
  const input = ask.input ?? h?.want.input;
  if (!input) return;
  const want = { sig: ask.sig, input, stop: ask.stop };
  if (h) h.want = want;
  else held.set(ask.id, { want, work: null, sig: '', stop: -1 });
  // Asks that came while laying out are all read before the next starts.
  if (!queued) {
    queued = true;
    setTimeout(run, 0);
  }
};
