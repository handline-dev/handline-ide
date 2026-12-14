// A person's own look (MyLook.tsx), kept on the board (people.list, person.set_look) so everyone sees each person as they picked it:
// their own figure, or an agent's, in colours of their own.
import type { AgentLook } from '@handline/client';
import { useRead, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { BOTTOMS, KINDS, PEOPLE, TOPS } from '#src/town/figures.gen.ts';
import { lookKey, OWN } from '#src/town/sheet.ts';
import { uuid } from '#src/ui/uuid.ts';

/** A sheet of frames: its image, one cell's size and the whole size, in sheet pixels; `tall`, its figure's standing height there, when not
 *  SHEET.walk. */
export type Sheet = { url: string; cell: readonly [number, number]; size: readonly [number, number]; tall?: number };
/** Seated in the founder's chair: its head starts `head` down its cell, and nothing of it under the seat, `seat` metres high. */
export type Sitting = { chair: string; head: number; seat: number };

const HEADS = new Set([OWN.head, ...PEOPLE.map((p) => p.head)]);

/** What a person is drawn as: the look they keep, or their own figure while they keep none, or one this app does not draw. */
export function lookIn(kept: AgentLook | undefined): AgentLook {
  if (!kept) return OWN;
  const { head, top, bottom, kind } = kept;
  if (!HEADS.has(head) || !Object.hasOwn(TOPS, top) || !Object.hasOwn(BOTTOMS, bottom)) return OWN;
  return kind && KINDS.includes(kind) && head !== OWN.head ? { head, top, bottom, kind } : { head, top, bottom };
}

/** My look, drawn again when I pick another. */
export function useLook(): AgentLook {
  const me = useMe();
  return lookIn(useRead('people.list', {}).data?.people.find((p) => p.key === me)?.look);
}

/** Keeps `look` as mine; my own figure in its own colours keeps none. */
export function useSetLook(): (look: AgentLook) => Promise<unknown> {
  const write = useWrite('person.set_look');
  return (look) => write.mutateAsync({ look: lookKey(look) === lookKey(OWN) ? '' : lookKey(look), request_id: uuid() });
}
