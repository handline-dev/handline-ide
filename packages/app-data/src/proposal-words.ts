// What a proposal is called and its rows, with the names of the agents and workspaces it is about, for any screen that draws one.
import { decidedTitle, proposalRows, proposalTitle } from '@handline/app-core/requests';
import { nameOf, plainRefs } from '@handline/app-core/shared';
import type { Proposal } from '@handline/client';
import { useMemo } from 'react';
import { useDirectory } from '#src/read.ts';

/** `title`: as proposalTitle, `chatOf` the agent whose chat it is drawn in. `decided`: as decidedTitle. `rows`: as proposalRows. */
export function useProposalWords() {
  const dir = useDirectory();
  return useMemo(() => {
    const name = (key: string) => nameOf(dir, key);
    const teamOf = (agent: string) => {
      const team = dir.agents.find((a) => a.key === agent)?.workspace;
      return dir.workspaces.find((w) => w.key === team)?.name ?? '';
    };
    return {
      title: (p: Parameters<typeof proposalTitle>[0], opts: { chatOf?: string } = {}) => proposalTitle(p, name, { ...opts, teamOf }),
      decided: (p: Parameters<typeof decidedTitle>[0]) => decidedTitle(p, name, { plain: (t) => plainRefs(dir, t), teamOf }),
      rows: (p: Proposal) => proposalRows(p, name, teamOf),
    };
  }, [dir]);
}
