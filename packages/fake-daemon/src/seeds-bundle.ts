// The seed of the lead's first team proposal, a bundle laid out as the onboarding shows it.
import type { FakeDaemon } from '#src/daemon.ts';

export const BUNDLE_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** The lead's first team proposal: three agents, each with its job, from what it saw of how the person works and the case it follows. */
  'proposal-team': (d) => {
    const add = (agent: string, repo: string, job: string) => ({ kind: 'add', agent, diff: `register ${agent}, repo ${repo}`, job });
    const changes = [
      add('shop.api', '/Users/me/code/shop-api', 'Fixes and features in shop-api'),
      add('shop.web', '/Users/me/code/shop-web', 'Screens in shop-web'),
      add('shop.reviewer', '/Users/me/code/shop-api', 'Reads each change · not its author · remembers your corrections'),
    ];
    d.script.proposals.raise({
      id: 950,
      kind: 'bundle',
      agent: '3 changes',
      title: 'bundle 3 changes',
      diff: changes.map((c) => c.diff).join('\n'),
      changes,
      reason: 'Add api, web and reviewer',
      saw: ['You ask for a review on most changes', 'Most asks: fixes in shop-api', 'shop-api 23 sessions, shop-web 11 in 30 days'],
      follows: { name: 'two-repos', title: 'Two repos, one reviewer' },
      requested_by: 'shop.lead',
    });
  },
};
