// Picking requests in Requests: Select turns on a box on every In progress and Done row and on their headers; the bar acts on what is picked.
import { useCallback, useState, type ReactNode } from 'react';
import { useWrite } from '@handline/app-data';
import type { EndedRequest } from '@handline/client';
import type { Check } from '#src/requests/OpenRequests.tsx';
import type { OpenRow } from '#src/requests/openRequestRows.ts';
import { pressUntil, usePutOff } from '#src/requests/later.ts';
import { SelectBar } from '#src/requests/SelectBar.tsx';
import type { Section } from '#src/requests/SectionHead.tsx';

/** `later`: the keys of the Your turn rows that can be put off. */
export function useSelect(progress: OpenRow[], ended: EndedRequest[], later: string[]) {
  const [selecting, setSelecting] = useState(false);
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const putOff = usePutOff();
  const discard = useWrite('task.discard');
  const seen = useWrite('task.seen');
  const toggle = useCallback(() => {
    setSelecting((was) => !was);
    setPicked(new Set());
  }, []);
  const flip = (keys: string[], on: boolean) =>
    setPicked((was) => {
      const next = new Set(was);
      for (const k of keys) {
        if (on) next.add(k);
        else next.delete(k);
      }
      return next;
    });
  const keysOf = (section: Section) =>
    section === 'progress'
      ? progress.map((o) => `t:${o.task.id}`)
      : section === 'done'
        ? ended.map((e) => `d:${e.task}`)
        : later.map((k) => `l:${k}`);
  const rowCheck = (key: string): Check | undefined =>
    selecting ? { on: picked.has(key), toggle: () => flip([key], !picked.has(key)) } : undefined;
  const sectionCheck = (section: Section): Check | undefined => {
    if (!selecting) return undefined;
    const keys = keysOf(section);
    const all = keys.length > 0 && keys.every((k) => picked.has(k));
    return { on: all, toggle: () => flip(keys, !all) };
  };
  const shown = new Set([...keysOf('progress'), ...keysOf('done'), ...keysOf('turn')]);
  const live = [...picked].filter((k) => shown.has(k));
  const mine = (prefix: string) => live.filter((k) => k.startsWith(prefix)).map((k) => Number(k.slice(2)));
  const open = mine('t:');
  const off = live.filter((k) => k.startsWith('l:')).map((k) => k.slice(2));
  const finished = mine('d:');
  const finish = () => {
    setSelecting(false);
    setPicked(new Set());
  };
  const discardPicked = () => {
    open.forEach((task) => discard.mutate({ task }));
    finish();
  };
  const putPicked = () => {
    putOff(off, pressUntil());
    finish();
  };
  const markPicked = () => {
    finished.forEach((task) => seen.mutate({ task }));
    finish();
  };
  const bar: ReactNode =
    selecting && live.length > 0 ? (
      <SelectBar
        count={live.length}
        discard={open.length ? { n: open.length, run: discardPicked } : undefined}
        later={off.length ? { n: off.length, run: putPicked } : undefined}
        markRead={finished.length ? { n: finished.length, run: markPicked } : undefined}
      />
    ) : null;
  return { selecting, toggle, rowCheck, sectionCheck, bar };
}
