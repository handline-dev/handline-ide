import { useMemo } from 'react';
import { useFeed, useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Scene } from '#src/town/bridge.ts';

/** What the Town page draws for `workspace`: its office as kept, its agents, lent temps included (the page seats an agent by them), and the people's looks; one object per change. */
export function useScene(workspace: string): Scene {
  useFeed('office');
  const me = useMe();
  const office = useRead('office.get', { workspace }).data ?? null;
  const agents = useRead('agents.list', {}).data?.agents;
  const people = useRead('people.list', {}).data?.people;
  return useMemo(
    () => ({
      workspace,
      me: me ?? '',
      office,
      agents: (agents ?? []).filter((a) => a.workspace === workspace),
      people: people ?? [],
    }),
    [workspace, me, office, agents, people],
  );
}
