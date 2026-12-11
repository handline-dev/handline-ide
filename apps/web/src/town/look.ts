// The founder's own look, picked on this device (MyLook.tsx): its own figure, or an agent's, in colours of its own. Kept in this browser's
// storage, so another device keeps its own.
import type { AgentLook } from '@handline/client';
import { useSyncExternalStore } from 'react';
import { read, write } from '#src/persist/kv.ts';
import { BOTTOMS, PEOPLE, TOPS } from '#src/town/figures.gen.ts';
import { lookKey, OWN } from '#src/town/sheet.ts';

/** A sheet of frames: its image, one cell's size and the whole size, in sheet pixels; `tall`, its figure's standing height there, when not
 *  SHEET.walk. */
export type Sheet = { url: string; cell: readonly [number, number]; size: readonly [number, number]; tall?: number };
/** Seated in the founder's chair: its head starts `head` down its cell, and nothing of it under the seat, `seat` metres high. */
export type Sitting = { chair: string; head: number; seat: number };

const KEY = 'town.look';
const HEADS = new Set([OWN.head, ...PEOPLE.map((p) => p.head)]);

/** A kept pick that is no look is the founder's own figure. */
function lookIn(kept: unknown): AgentLook {
  const [head, top, bottom] = typeof kept === 'string' ? kept.split('/') : [];
  return HEADS.has(head) && Object.hasOwn(TOPS, top) && Object.hasOwn(BOTTOMS, bottom) ? { head, top, bottom } : OWN;
}

const all = new Set<() => void>();
let picked: AgentLook | null = null;

/** The look picked on this device. */
export const lookNow = (): AgentLook => (picked ??= lookIn(read<unknown>(KEY, null)));

export function pickLook(look: AgentLook) {
  picked = look;
  write(KEY, lookKey(look) === lookKey(OWN) ? undefined : lookKey(look));
  all.forEach((l) => l());
}

const subscribe = (l: () => void) => {
  all.add(l);
  return () => void all.delete(l);
};

/** The founder's look, drawn again when another is picked. */
export const useLook = (): AgentLook => useSyncExternalStore(subscribe, lookNow);
