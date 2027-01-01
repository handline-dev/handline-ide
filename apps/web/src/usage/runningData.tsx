import { useAnswered, useNameOf, usePending, useRead, useTasks, useWrite } from '@handline/app-data';
import type { Methods } from '@handline/client';
import { bytesText } from '@handline/app-core/shared';
import { CirclePlay, CircleStop, Unlink, UserRound } from 'lucide-react';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { uuid } from '#src/ui/uuid.ts';

type RawThing = Methods['running.list']['result']['things'][number];
export type Thing = Omit<RawThing, 'agent' | 'folder' | 'reason' | 'stops_at' | 'task'> & {
  agent: string | null;
  folder: string | null;
  reason: string | null;
  stops_at: string | null;
  task: number | null;
};
const stringOrNull = (value: unknown) => (typeof value === 'string' ? value : null);
const normalize = (thing: RawThing): Thing => ({
  ...thing,
  agent: stringOrNull(thing.agent),
  folder: stringOrNull(thing.folder),
  reason: stringOrNull(thing.reason),
  stops_at: stringOrNull(thing.stops_at),
  task: typeof thing.task === 'number' ? thing.task : null,
});
export type Group = 'left' | 'kept' | 'used';
export const groupOf = (thing: Thing): Group => (thing.state === 'left_over' ? 'left' : thing.state === 'in_use' ? 'used' : 'kept');
export const GROUPS = {
  left: { Icon: Unlink, tone: 'text-warning-text', word: 'Left over' },
  kept: { Icon: UserRound, tone: 'text-accent', word: 'Kept for you' },
  used: { Icon: CirclePlay, tone: 'text-success', word: 'In use' },
} as const;
export const groups = ['left', 'kept', 'used'] as const;
export const totalMemory = (things: Thing[]) => bytesText(things.reduce((sum, thing) => sum + thing.memory_bytes, 0));

export function useRunning() {
  const read = useRead('running.list', {}, { refetchMs: 60_000 });
  const things = (read.data?.things ?? []).map(normalize);
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const ids = [...new Set(things.flatMap((thing) => (thing.task == null ? [] : [thing.task])))];
  const tasks = useTasks({ ids }, { enabled: ids.length > 0 }).data?.items ?? [];
  const nameOf = useNameOf();
  const write = useWrite('running.stop', undefined, { inline: true });
  const pending = usePending('running.stop').flatMap((call) => call.ids);
  const answered = useAnswered('running.stop').flatMap(({ answer }) =>
    answer.results.filter((result) => result.stopped).map((result) => result.id),
  );
  const busy = new Set([...pending, ...answered]);
  const stop = async (selected: Thing[]) => {
    const ids = selected.filter((thing) => !busy.has(thing.id)).map((thing) => thing.id);
    if (!ids.length) return;
    try {
      const answer = await write.mutateAsync({ ids, request_id: uuid() });
      const failed = answer.results.find((result) => !result.stopped);
      if (failed) toastFailed('Not stopped', stringOrNull(failed.said) ?? 'No answer from Handline');
      void read.refetch();
    } catch (error) {
      toastFailed('Not stopped', error);
    }
  };
  const askStop = async (anchor: HTMLElement, selected: Thing[]) => {
    const used = selected.filter((thing) => groupOf(thing) === 'used');
    const kept = selected.filter((thing) => groupOf(thing) === 'kept');
    if (used.length || kept.length) {
      const one = selected.length === 1 ? selected[0] : undefined;
      const counts = [used.length && `${used.length} of them in use`, kept.length && `${kept.length} kept for you`]
        .filter(Boolean)
        .join(', ');
      const names = [...new Set(used.flatMap((thing) => (thing.agent ? [nameOf(thing.agent)] : [])))];
      const using = names.length
        ? `${names.join(', ')} ${names.length === 1 ? 'is' : 'are'} using ${used.length === 1 ? 'it' : 'them'} now`
        : undefined;
      const ok = await confirmAt(anchor, {
        title: one ? `Stop ${one.name}?` : `Stop ${selected.length}, ${counts}?`,
        message: one && kept.length ? 'Kept for you' : using,
        confirmText: one ? 'Stop' : `Stop ${selected.length}`,
        danger: true,
        icon: <CircleStop />,
      });
      if (!ok) return;
    }
    await stop(selected);
  };
  return {
    things,
    nodes,
    tasks,
    nameOf,
    busy,
    stop,
    askStop,
    loading: read.isLoading,
    error: read.error,
    retry: read.refetch,
    fetching: read.isFetching,
  };
}

export type RunningData = ReturnType<typeof useRunning>;
