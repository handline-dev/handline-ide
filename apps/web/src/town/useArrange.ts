// What arranging an office holds (Arrange.tsx shows it): the piece picked, one being moved or a kind being put down and whether the daemon
// says it fits there (a dry run each time it comes onto another square), and the changes made since arranging began, to take back.
import { classify, sentence, useWrite } from '@handline/app-data';
import { chorded } from '@handline/app-core/shared';
import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { notMine } from '#src/town/founder.tsx';
import { footprintOf, placedAt, refusalOf, squaresBetween, type Kind, type Rect, type Square } from '#src/town/arrange.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import { toast } from '#src/ui/toast.tsx';

/** The office as read (office.get), with the version a change is made on. */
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

/** Arranging `workspace`'s office as `held`; null while it is not arranged. */
export function useArrange({ workspace, held }: { workspace: string; held: Held | null }) {
  const change = useWrite('office.change');
  // The dry runs apart, so a change being made shows on its button alone.
  const dry = useWrite('office.change');
  const undo = useWrite('office.undo');
  const [picked, setPicked] = useState<string | null>(null);
  const [carried, setCarried] = useState<Carried | null>(null);
  const [fit, setFit] = useState<Fit>(null);
  const [done, setDone] = useState<number[]>([]);
  // The newest version a change of ours answered with, kept the moment it answers: the office read again may not have it yet.
  const mine = useRef(0);
  // A change on its way: another is not sent on the version it is about to move past.
  const sending = useRef(false);
  // What was asked last: an answer to an earlier ask is not shown.
  const asked = useRef('');
  const baseNow = () => Math.max(held?.version ?? 0, mine.current);
  const layout = held?.layout ?? null;

  /** Asks whether `next` fits where it is carried, unless that was asked already. */
  const ask = (next: Carried | null) => {
    const op = opOf(next);
    if (!op) {
      asked.current = '';
      return setFit(null);
    }
    const base = baseNow();
    const key = JSON.stringify([base, op]);
    if (asked.current === key) return;
    asked.current = key;
    setFit(null);
    const heard = (why: string | null) => asked.current === key && setFit({ key, why });
    dry.mutateAsync({ workspace, base, ops: [op], dry_run: true }).then(
      () => heard(null),
      (e: unknown) => heard(whyOf(e)),
    );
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

  /** Makes `op`: the pieces it placed once the daemon took it; null when refused (said in a toast) or while another is on its way. */
  const make = async (op: Op): Promise<string[] | null> => {
    if (sending.current) return null;
    sending.current = true;
    try {
      const r = await change.mutateAsync({ workspace, base: baseNow(), ops: [op] });
      mine.current = Math.max(mine.current, r.version);
      const made = r.change;
      if (typeof made === 'number') setDone((d) => (d.includes(made) ? d : [...d, made]));
      return r.placed;
    } catch (e) {
      toast(whyOf(e), { tone: 'warning' });
      return null;
    } finally {
      sending.current = false;
    }
  };
  /** `change` was taken back, the office now at `version`: it is not left to undo. */
  const undone = (change: number, version: number) => {
    mine.current = Math.max(mine.current, version);
    setDone((d) => d.filter((x) => x !== change));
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
      const placed = await make(op);
      if (placed?.[0]) setPicked(placed[0]);
    },
    cancel: putDown,
    nudge: (piece: string, by: Square) => void make({ op: 'move', piece, by }),
    /** Whether `piece` can be taken out: the founder's own desk stays. */
    removable,
    remove: (piece: string) => {
      if (removable(piece)) void make({ op: 'remove', piece }).then((ok) => ok && setPicked(null));
    },
    /** Takes back the last change made since arranging began, while one is left. */
    canUndo: done.length > 0,
    undo: async () => {
      const last = done.at(-1);
      if (last === undefined) return;
      try {
        const r = await undo.mutateAsync({ workspace, change: last });
        undone(last, r.version);
      } catch (e) {
        toast(whyOf(e), { tone: 'warning' });
      }
    },
    undoing: undo.isPending,
    undone,
    /** Arranging ends or the office is reset: what was done before is not taken back from here. */
    forget: () => setDone([]),
    /** A change is on its way to the daemon. */
    changing: change.isPending,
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
    if (a.picked && by) a.nudge(a.picked, by);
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
