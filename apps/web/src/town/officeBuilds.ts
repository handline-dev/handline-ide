// The office's room and front wall made ready to draw for each plan: the next compiled while the last is still shown, then swapped in.
import type * as THREE from 'three';
import { FLAGS_W } from '#src/town/cover.ts';
import { dataTextureOf } from '#src/town/gl.ts';
import { disposeTargets, liveOf, targetsOf, type Live, type Targets } from '#src/town/live.ts';
import type { Plan } from '#src/town/officeWork.ts';
import { WALL_T } from '#src/town/room.ts';
import type { Indoor } from '#src/town/scene3d.ts';
import { largestTilted, viewOf, type View } from '#src/town/view.ts';

/** A plan made ready to draw, and where the camera and the door were when it was last drawn by three.js. */
export type Built = {
  plan: Plan;
  inside: Live;
  front: Live;
  flags: WebGLTexture;
  targets: { inside: Targets; front: Targets };
  view: View;
  eye: number | null;
  swing: string | null;
  rows: string | null;
  evening: number | null;
  pitch: number | null;
  grid: number | null;
  off: string;
  /** The step of the working screens' beat its lights were drawn at (monitors.tsx BEAT_MS); null steady. */
  beat: number | null;
};

/** No piece off from where the plan has it (Built off). */
const NONE_OFF = '[]';

/** The plans `renderer` makes ready; `shown` hears when one is swapped in; nothing more is made once `gone`. */
export function buildsOf({ renderer, gone, shown }: { renderer: THREE.WebGLRenderer; gone: () => boolean; shown: () => void }) {
  const gl = renderer.getContext() as WebGL2RenderingContext;
  /** What is drawn, and what is being made ready to take its place. */
  let [built, next] = [null as Built | null, null as Built | null];
  let ended = false;

  /** What the room and its front wall draw into, kept while the picture keeps its size. */
  let kept: { w: number; h: number; inside: Targets; front: Targets } | null = null;
  const targetsFor = (w: number, h: number) => {
    if (kept?.w === w && kept.h === h) return kept;
    // The last are let go with whatever still draws into them (drop), once it has given way.
    kept = { w, h, inside: targetsOf(w, h), front: targetsOf(w, h) };
    return kept;
  };
  const drop = (b: Built | null) => {
    if (!b) return;
    b.inside.dispose();
    b.front.dispose();
    gl.deleteTexture(b.flags);
    if (b.targets !== kept) {
      disposeTargets(b.targets.inside);
      disposeTargets(b.targets.front);
    }
  };
  /** The room and its front wall for `plan`, shown once the graphics card has compiled them, the last shown till then. */
  const build = (plan: Plan, eye: number) => {
    const view = viewOf({ ...plan.frame, eye });
    // Big enough for the camera tilted down to arrange the office, and every pitch on the way.
    const size = largestTilted(plan.frame);
    const targets = targetsFor(size.w, size.h);
    const indoor: Indoor = [-WALL_T, -WALL_T, plan.frame.w + WALL_T, plan.frame.d];
    const inside = liveOf({ renderer, room: { blocks: [] }, geometry: plan.inside, view: size, targets: targets.inside, indoor });
    const { geometry, blocks, doors } = plan.front;
    const front = liveOf({ renderer, room: { blocks }, geometry, view: size, doors, targets: targets.front, indoor });
    front.join(inside.under);
    const flags = dataTextureOf(gl, plan.flags, FLAGS_W);
    const made: Built = {
      plan,
      inside,
      front,
      flags,
      targets,
      view,
      eye: null,
      swing: null,
      rows: null,
      evening: null,
      pitch: null,
      grid: null,
      off: NONE_OFF,
      beat: null,
    };
    renderer.resetState();
    next = made;
    const wanted = () => !ended && !gone() && next === made;
    // One given way to another, or the office gone, is let go of only once its compile is over: three.js still asks after its materials.
    const settled = () => {
      if (!wanted()) {
        drop(made);
        return;
      }
      // The last is let go of only now: three.js keeps a program while something still uses it.
      drop(built);
      [built, next] = [made, null];
      shown();
    };
    void Promise.all([inside.compile(view, wanted), front.compile(view, wanted)]).then(settled, settled);
  };

  return {
    /** What is drawn now; null before the first is ready. */
    built: () => built,
    /** Makes `plan` ready, the camera across from `eye`, unless it is shown or being made. */
    want: (plan: Plan, eye: number) => {
      if (!ended && built?.plan !== plan && next?.plan !== plan) build(plan, eye);
    },
    dispose: () => {
      ended = true;
      drop(built);
      built = null;
      // A `next` still compiling lets itself go once that is over.
      if (kept) for (const t of [kept.inside, kept.front]) disposeTargets(t);
    },
  };
}
