// What Town says of a workspace that is moving to another machine: the card on its building in the city and over its office. One text for
// both, from the daemon's moving field (workspaces.list) and the target device's name.
import { useRead } from '@handline/app-data';
import { useMemo } from 'react';
import { useDevices } from '#src/settings/data/devices.ts';

type Moving = NonNullable<ReturnType<typeof useWorkspaceList>[number]['moving']>;
const useWorkspaceList = () => useRead('workspaces.list', {}).data?.workspaces ?? [];

/** The card: `title` what is happening, `percent` the stage's true count (none while it has none), `stage` the stage in a few words,
 *  `detail` the stage with its count. */
export type MoveStatus = { title: string; percent: number | null; stage: string; detail: string };

const MB = 1_000_000;
const mb = (bytes: number) => Math.round(bytes / MB);

/** The stage in a few words, and with its true count where it has one. */
const STAGES: Record<Moving['stage'], { short: string; long: (m: Moving) => string; count: (m: Moving) => string }> = {
  wait: {
    short: 'Waiting for agents',
    long: () => 'Waiting for agents',
    count: (m) => `${m.done} of ${m.total}`,
  },
  stop: {
    short: 'Stopping agents',
    long: () => 'Stopping agents and writing handoffs',
    count: (m) => `${m.done} of ${m.total}`,
  },
  clone: {
    short: 'Cloning',
    long: () => 'Cloning from GitHub',
    count: (m) => `${m.done} of ${m.total} ${m.total === 1 ? 'folder' : 'folders'}`,
  },
  send: {
    short: 'Sending changes',
    long: () => 'Sending local changes',
    count: (m) => `${mb(m.done)} of ${mb(m.total)} MB`,
  },
  place: {
    short: 'Putting in place',
    long: () => 'Putting in place',
    count: (m) => `${m.done} of ${m.total} ${m.total === 1 ? 'worktree' : 'worktrees'}`,
  },
};

/** What a move in `moving` to the device called `to` shows; a count only where the stage knows its total. */
export function moveStatus(moving: Moving, to: string): MoveStatus {
  const stage = STAGES[moving.stage];
  const known = moving.total > 0;
  return {
    title: `Moving to ${to}`,
    percent: known ? Math.min(100, Math.round((moving.done / moving.total) * 100)) : null,
    stage: stage.short,
    detail: known ? `${stage.long(moving)} · ${stage.count(moving)}` : stage.long(moving),
  };
}

/** The status of each moving workspace by its key; none for a workspace that is not moving. */
export function useMoveStatuses(): Map<string, MoveStatus> {
  const list = useWorkspaceList();
  const devices = useDevices().rows;
  return useMemo(() => {
    const out = new Map<string, MoveStatus>();
    for (const w of list) {
      if (!w.moving) continue;
      const to = devices.find((r) => r.node?.id === w.moving?.to)?.name ?? 'another device';
      out.set(w.key, moveStatus(w.moving, to));
    }
    return out;
  }, [list, devices]);
}
