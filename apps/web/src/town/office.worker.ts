// The offices' worker: lays out and draws every office the page shows (officeWork.ts), off the page's thread. The page says what each
// should show (Ask); the latest ask wins, so a burst of changes draws once, and each answer hands its pictures over without a copy.
import { officeOf, type Input, type Plan, type Shot, type Swing, type Work } from '#src/town/officeWork.ts';

/** What the page wants office `id` to show: drawn from `input` (sent when `sig` changes) at place `stop` (the door's when null), the
 *  door turned `swing`; or `close`, gone. */
export type Ask = { id: number; sig: string; input?: Input; stop: number | null; swing: Swing } | { id: number; close: true };
/** A new drawing, with the plan when it was laid out again; only the front wall drawn again for the door; or why it could not be laid
 *  out or drawn. */
export type Answer = { id: number; plan?: Plan; shot: Shot } | { id: number; wall: ImageBitmap } | { id: number; failed: string };

type Wanted = { sig: string; input: Input; stop: number | null; swing: string; turn: Swing };
type Held = { want: Wanted; work: Work | null; sig: string; stop: number; swing: string; failed?: string };

const held = new Map<number, Held>();
let queued = false;

const post = (answer: Answer, pictures: ImageBitmap[]) => (self as unknown as Worker).postMessage(answer, pictures);

/** Office `id` brought to what it wants: laid out again when that changed, drawn again when the place did, the door when it turned. */
function step(id: number, h: Held) {
  const { want } = h;
  const fresh = !h.work || h.sig !== want.sig;
  if (fresh) {
    h.work?.dispose();
    h.work = null;
    h.sig = want.sig;
    h.work = officeOf(want.input);
  }
  const work = h.work!;
  const stop = work.clamp(want.stop ?? work.plan.start);
  // A new layout's door starts shut: it is turned as wanted whether or not that changed.
  const turned = fresh || h.swing !== want.swing;
  if (turned) work.turn(want.turn);
  h.swing = want.swing;
  if (fresh || stop !== h.stop) {
    h.stop = stop;
    const shot = work.shot(stop);
    post({ id, plan: fresh ? work.plan : undefined, shot }, [shot.room, shot.wall, shot.id, shot.depth, shot.atlas]);
  } else if (turned) {
    const wall = work.wall();
    if (wall) post({ id, wall }, [wall]);
  }
}

function run() {
  queued = false;
  for (const [id, h] of held) {
    // One that failed waits for something new to show; the others are drawn all the same.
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
    h?.work?.dispose();
    held.delete(ask.id);
    return;
  }
  const input = ask.input ?? h?.want.input;
  if (!input) return;
  const want = { sig: ask.sig, input, stop: ask.stop, swing: JSON.stringify(ask.swing), turn: ask.swing };
  if (h) h.want = want;
  else held.set(ask.id, { want, work: null, sig: '', stop: -1, swing: 'null' });
  // Asks that came while drawing are all read before the next drawing starts.
  if (!queued) {
    queued = true;
    setTimeout(run, 0);
  }
};
