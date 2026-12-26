// Seeds for pull-request proposals: one of each state the Requests screen draws.
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name
const AUD = 'handline.auditor'; // local-ref-ok: a fixture agent name
const REPO = 'acme/storefront';
const ago = (seconds: number) => new Date(Date.now() - seconds * 1000).toISOString();

/** A merge-ready pull request, one whose checks kept failing, and one a reviewer asked changes of. */
export const PULL_REQUEST_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  'proposal-pull-requests': (d) => {
    const book = d.script.proposals;
    book.raise({
      id: 9951,
      kind: 'pull_request',
      agent: ARCH,
      title: 'Merge #42 Add a cart badge to the header',
      diff: `merge pull request #42 in ${REPO}`,
      reason: 'The cart count shows beside the bag icon and keeps in step as items are added.',
      requested_by: ARCH,
      created: ago(600),
      pull_request: {
        state: 'merge_ready',
        number: 42,
        repo: REPO,
        branch: 'cart-badge-in-the-header',
        url: `https://github.com/${REPO}/pull/42`,
        sha: '3f9c2a71b5d84e60a1c7e2d9b8f04a6c5e7d1b32',
        files: 6,
        additions: 148,
        deletions: 23,
        checks: { passed: 5, total: 5 },
      },
    });
    book.raise({
      id: 9952,
      kind: 'pull_request',
      agent: AUD,
      title: 'Fix #43 Retry the payment webhook',
      diff: `fix the failing checks of pull request #43 in ${REPO}`,
      reason: 'The integration check still fails after three fixes: the webhook test waits on a clock it cannot set.',
      requested_by: AUD,
      created: ago(3600),
      pull_request: {
        state: 'checks_failed',
        number: 43,
        repo: REPO,
        branch: 'retry-the-payment-webhook',
        url: `https://github.com/${REPO}/pull/43`,
        sha: '9b1e07d3c64a52f8e0b7a3d1c95e46f2a8d03b17',
        files: 3,
        additions: 61,
        deletions: 9,
        checks: { passed: 4, total: 5 },
        failure: {
          check: 'integration',
          reason: 'webhook_retry_test: timed out after 30s waiting for the second delivery',
          tries: 3,
          max_tries: 3,
        },
      },
    });
    book.raise({
      id: 9953,
      kind: 'pull_request',
      agent: ARCH,
      title: 'Change #44 Rename the order status labels',
      diff: `fix the requested changes of pull request #44 in ${REPO}`,
      reason: 'A reviewer asked for two changes; the agent can make them.',
      requested_by: ARCH,
      created: ago(7200),
      pull_request: {
        state: 'changes_requested',
        number: 44,
        repo: REPO,
        branch: 'rename-order-status-labels',
        url: `https://github.com/${REPO}/pull/44`,
        sha: 'c47a90e2b1d35f6807e9a4c2d1b83e5f0a6d7c94',
        files: 9,
        additions: 87,
        deletions: 87,
        checks: { passed: 5, total: 5 },
        review: {
          by: 'maria-ortiz',
          at: ago(5400),
          comments: [
            { text: 'Keep "Shipped" as it is: the emails quote it.', path: 'src/orders/status.ts', line: 18 },
            { text: 'The new label needs a translation key, not a literal.', path: 'src/orders/StatusBadge.tsx', line: 41 },
            { text: 'Please add a line to the changelog.' },
          ],
        },
      },
    });
  },
};
