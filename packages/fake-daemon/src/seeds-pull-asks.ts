// Requests rows about pull requests, one in each state: ready to merge, checks failed three times, changes requested.
import type { PullAsk } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';

const REPO = 'acme/shop';
const AGENT = 'shop.web'; // local-ref-ok

const ask = (over: Partial<PullAsk> & Pick<PullAsk, 'number' | 'title' | 'branch' | 'ready'>): PullAsk => ({
  kind: 'merge',
  why: null,
  repo: REPO,
  url: `https://github.com/${REPO}/pull/${over.number}`,
  head: 'a1b2c3d4e5f60718293a4b5c6d7e8f9012345678',
  checks: { passed: 8, failed: 0, failing: [], reason: null },
  files: 3,
  added: 40,
  deleted: 12,
  tries: null,
  reviews: [],
  ...over,
});

export const PULL_ASK_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** Three tasks whose pull request waits on the founder: a merge, a fix after three red runs, a fix after changes were asked. */
  'pull-asks': (d) => {
    const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
    const open = ({ id, min, line, pull }: { id: number; min: number; line: string; pull: PullAsk }) => {
      d.tasks.seed({ id, from: 'human', to: AGENT, title: pull.title, state: 'doing', pr: pull.number, pr_repo: REPO });
      const comment = d.tasks.commentWithFiles({ task: id, author: AGENT, text: line, files: [] });
      d.tasks.turnPush({ task: id, comment, ask: line, agent: AGENT });
      const review = { ready: true, land_by: AGENT, comment, at: ago(min), redo: 0, ok: false, auto: false, request: pull.title };
      d.tasks.seedReady(id, review, AGENT);
      d.requests.pulls.set(id, { ...pull, ready: comment });
    };
    open({
      id: 13501,
      min: 4,
      line: 'Pull request 128 can merge.',
      pull: ask({ number: 128, title: 'Dark mode toggle', branch: 'dark-mode-toggle', ready: 0 }),
    });
    open({
      id: 13502,
      min: 30,
      line: 'Pull request 131: its checks failed three times.',
      pull: ask({
        number: 131,
        title: 'Cart totals in cents',
        branch: 'cart-cents',
        ready: 0,
        kind: 'fix',
        why: 'checks_failed',
        checks: { passed: 6, failed: 1, failing: ['unit tests'], reason: 'cart.test: expected 1999, got 19.99' },
        tries: { used: 3, max: 3 },
      }),
    });
    open({
      id: 13503,
      min: 90,
      line: 'Pull request 133: dana asked for changes.',
      pull: ask({
        number: 133,
        title: 'Theme tokens for buttons',
        branch: 'button-tokens',
        ready: 0,
        kind: 'fix',
        why: 'changes_requested',
        reviews: [
          { who: 'dana', at: ago(95), text: 'Use the theme token, not a hex colour.', path: 'src/Button.tsx', line: 21 },
          { who: 'dana', at: ago(95), text: 'The hover state is missing.', path: 'src/Button.css', line: 8 },
        ],
      }),
    });
  },
};
