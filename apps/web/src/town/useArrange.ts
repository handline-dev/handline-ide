// What arranging an office holds (Arrange.tsx shows it): the piece picked, one being moved or a kind being put down and whether the daemon
// says it fits there (a dry run each time it comes onto another square), and the changes made since arranging began, to take back.
import { classify, isRefused, sentence, useOfficeChange, useOfficeUndo, useWrite } from '@handline/app-data';
import { chorded } from '@handline/app-core/shared';
import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { notMine } from '#src/town/founder.tsx';
import { footprintOf, placedAt, refusalOf, squaresBetween, type Kind, type Rect, type Square } from '#src/town/arrange.ts';
import { nextPiece } from '#src/town/laid.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import { toast } from '#src/ui/toast.tsx';

/** The office as it is shown (officeKept.ts), and its version. */
export type Held = { version: number; layout: OfficeLayout };

/** A piece being moved, from the floor point it was taken at, so many squares; or a kind being put down on a square. */
export type Carried = { piece: string; from: [number, number]; by: Square } | { kind: Kind; at: Square | null };

/** What the daemon said of where it is carried now: it fits, or why not; null while it is asked. */
export type Fit = { key: string; why: string | null } | null;

type Op = { op: 'move'; piece: string; by: Square } | { op: 'place'; kind: string; at: Square } | { op: 'remove'; piece: string };

/** The op that puts `carried` down where it is now; null where it stays as it was. */
export function opOf(carried: Carried | null): Op | null {
  if (!carried) return null;
  if ('piece' in carried) return carried.by[0] || carried.by[1] ? { op: 'move', piece: carried.piece, by: carried.by } : null;
  return carried.at ? { op: 'place', kind: carried.kind.id, at: carried.at } : null;
}

/** The refusal of a change as the screen says it, or the failure's own sentence. */
export const whyOf = (e: unknown) => {
  const f = classify(e);
  return f.kind === 'refused' ? refusalOf(f.reason) : sentence(f) || 'No answer from Handline';
};

/** Changing `workspace`'s office while it is arranged, and taking back what was changed. */
function useMaking(workspace: string) {
  const change = useOfficeChange(workspace);
  const undo = useOfficeUndo(workspace);
  // The changes on their way, over once the last is answered, and how many; the undos asked for, one after another.
  const sent = useRef<Promise<unknown>>(Promise.resolve());
  const onWay = useRef(0);
  const undos = useRef<Promise<unknown>>(Promise.resolve());
  // The changes made since arranging began, oldest first: what Undo takes back is the last when its turn comes.
  const done = useRef<number[]>([]);
  const [canUndo, setCanUndo] = useState(false);
  const keepDone = (ids: number[]) => {
    done.current = ids;
    setCanUndo(ids.length > 0 || onWay.current > 0);
  };
  const undone = (change: number) => keepDone(done.current.filter((x) => x !== change));
  /** Makes `op`: the pieces it placed once the daemon took it; null when refused (said in a toast). */
  const make = (op: Op): Promise<string[] | null> => {
    onWay.current++;
    setCanUndo(true);
    const made = change([op]).then(
      (r) => {
        onWay.current--;
        keepDone(typeof r.change === 'number' ? [...done.current, r.change] : done.current);
        return r.placed;
      },
      (e: unknown) => {
        onWay.current--;
        keepDone(done.current);
        toast(whyOf(e), { tone: 'warning' });
        return null;
      },
    );
    sent.current = Promise.all([sent.current, made]);
    return made;
  };
  /** Takes back the last change, once the ones on their way are answered. */
  const takeBack = async () => {
    while (onWay.current > 0) await sent.current;
    const last = done.current.at(-1);
    if (last === undefined) return;
    try {
      await undo.mutateAsync({ workspace, change: last });
      undone(last);
    } catch (e) {
      // Refused once, it is refused again: the one before it is next.
      if (isRefused(e)) undone(last);
      toast(whyOf(e), { tone: 'warning' });
    }
  };
  return {
    make,
    /** Over once the changes on their way are answered. */
    sent: () => sent.current,
    /** A change is on its way to the daemon. */
    making: () => onWay.current > 0,
    /** Takes back the last change made since arranging began, while one is left. */
    canUndo,
    undo: () => {
      undos.current = undos.current.then(takeBack);
    },
    undoing: undo.isPending,
    /** `change` was taken back: it is not left to undo. */
    undone,
    /** Arranging ends or the office is reset: what was done before is not taken back from here. */
    forget: () => keepDone([]),
  };
}

/** Arranging `workspace`'s office as `held`; null while it is not arranged. */
export function useArrange({ workspace, held }: { workspace: string; held: Held | null }) {
  const dry = useWrite('office.change');
  const { make, sent, making, ...undoing } = useMaking(workspace);
  const [picked, setPicked] = useState<string | null>(null);
  const [carried, setCarried] = useState<Carried | null>(null);
  const [fit, setFit] = useState<Fit>(null);
  // What was asked last: an answer to an earlier ask is not shown.
  const asked = useRef('');
  const layout = held?.layout ?? null;

  /** Asks whether `next` fits where it is carried, unless that was asked already. */
  const ask = (next: Carried | null) => {
    const op = opOf(next);
    if (!op) {
      asked.current = '';
      return setFit(null);
    }
    const base = held?.version ?? 0;
    const key = JSON.stringify([base, op]);
    if (asked.current === key) return;
    asked.current = key;
    setFit(null);
    const heard = (why: string | null) => asked.current === key && setFit({ key, why });
    // Of the office with the changes on their way in it.
    void sent().then(() => {
      if (asked.current !== key) return;
      dry.mutateAsync({ workspace, base, ops: [op], dry_run: true }).then(
        () => heard(null),
        (e: unknown) => heard(whyOf(e)),
      );
    });
  };
  const carry = (next: Carried | null) => {
    setCarried(next);
    ask(next);
  };
  const putDown = () => {
    setCarried(null);
    setFit(null);
    asked.current = '';
  };

  const removable = (piece: string) => layout?.pieces.find((p) => p.id === piece)?.kind !== 'founderDesk';

  return {
    picked: picked && layout?.pieces.some((p) => p.id === picked) ? picked : null,
    carried,
    fit,
    /** Where what is carried would stand now, as shown. */
    ghost: ghostOf(layout, carried),
    pick: setPicked,
    /** Takes up `piece` at floor point `at`. */
    take: (piece: string, at: [number, number]) => {
      setPicked(piece);
      carry({ piece, from: at, by: [0, 0] });
    },
    /** Takes up a kind from the tray, put down where the pointer next is on the floor. */
    takeKind: (kind: Kind) => {
      setPicked(null);
      carry({ kind, at: null });
    },
    /** What is carried, over floor point `at`. */
    over: (at: [number, number]) => {
      if (!carried || !layout) return;
      if ('piece' in carried) return carry({ ...carried, by: squaresBetween(carried.from, at) });
      // On the squares nearest to its middle under the pointer, from where it stands on the first.
      const r = placedAt(layout, carried.kind, [0, 0]);
      carry({ ...carried, at: squaresBetween([(r.x0 + r.x1) / 2, (r.z0 + r.z1) / 2], at) });
    },
    /** Puts what is carried down where it is, when it fits. */
    drop: async () => {
      const op = opOf(carried);
      const ok = !fit || fit.why === null;
      putDown();
      if (!op || !ok) return;
      const made = make(op);
      if (op.op !== 'place' || !layout) return;
      const id = nextPiece(layout);
      setPicked(id);
      const placed = await made;
      if (placed?.[0]) setPicked((now) => (now === id ? placed[0] : now));
    },
    cancel: putDown,
    /** Moves `piece` by squares; a key held down (`held`) as fast as the daemon answers. */
    nudge: (piece: string, by: Square, { held: keyHeld }: { held: boolean }) => {
      if (!keyHeld || !making()) void make({ op: 'move', piece, by });
    },
    /** Whether `piece` can be taken out: the founder's own desk stays. */
    removable,
    remove: (piece: string) => {
      if (removable(piece)) void make({ op: 'remove', piece }).then((ok) => ok && setPicked((now) => (now === piece ? null : now)));
    },
    ...undoing,
  };
}
export type Arranging = ReturnType<typeof useArrange>;

/** Where `carried` would stand now, as shown; null with nothing carried or a kind not yet over the floor. */
function ghostOf(layout: OfficeLayout | null, carried: Carried | null): Rect | null {
  if (!carried || !layout) return null;
  if ('kind' in carried) return carried.at && placedAt(layout, carried.kind, carried.at);
  const p = layout.pieces.find((x) => x.id === carried.piece);
  return p ? footprintOf(layout, p, carried.by) : null;
}

/** What a press on the office does while it is arranged (OfficePicture onPress): on a piece it takes it up, elsewhere it lets the picked
 *  one go; moved, what is carried goes over the floor point under it; let go, it is put down there. `toFloor`: a picture pixel's floor
 *  point. */
export const pressOf =
  (a: Arranging, toFloor: (x: number, y: number) => [number, number]) =>
  (what: 'down' | 'move' | 'up' | 'cancel', at: [number, number] | null, piece: string | null) => {
    const floor = at && toFloor(...at);
    if (what === 'down') {
      if (a.carried) return;
      if (piece && floor) a.take(piece, floor);
      else a.pick(null);
    } else if (what === 'move') {
      if (floor) a.over(floor);
    } else if (what === 'up') void a.drop();
    else a.cancel();
  };

const NUDGE: Record<string, Square> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
/** The keys that walk the founder, which do nothing while the office is arranged. */
const WALK = new Set(['KeyW', 'KeyA', 'KeyS', 'KeyD']);

/** The keys while the office is arranged: the arrows move the picked piece a square, Delete or Backspace removes it, Escape puts down
 *  what is carried or lets the picked one go; none of them walks the founder. */
export function useArrangeKeys(a: Arranging | null) {
  const on = useEffectEvent((e: KeyboardEvent) => {
    if (!a || notMine(e.target) || chorded(e)) return;
    const by = NUDGE[e.key];
    const remove = e.key === 'Delete' || e.key === 'Backspace';
    // With nothing to put down or let go, Escape closes what is open over the office (useEscape).
    const escape = e.key === 'Escape' && !!(a.carried || a.picked);
    if (!by && !remove && !escape && !WALK.has(e.code)) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    if (e.repeat && !by) return;
    if (escape) return a.carried ? a.cancel() : a.pick(null);
    if (a.picked && by) a.nudge(a.picked, by, { held: e.repeat });
    if (a.picked && remove) a.remove(a.picked);
  });
  const live = !!a;
  useEffect(() => {
    if (!live) return;
    // Heard before the founder's walk, which listens on the window too.
    window.addEventListener('keydown', on, { capture: true });
    return () => window.removeEventListener('keydown', on, { capture: true });
  }, [live]);
}
