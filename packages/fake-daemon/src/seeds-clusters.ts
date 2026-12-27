// A second cluster, for a page that joined one: tools/app.mjs --fake serves a daemon with this seed beside the first.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { newSession } from '#src/session.ts';
import { OWNER } from '#src/names.ts';
import { OPENING_BY_NAME, OPENING_SEEDS } from '#src/seeds-opening.ts';
import { FIRST_RUN_BY_NAME, FIRST_RUN_SEEDS, freshInstall } from '#src/seeds-first-run.ts';

type Seed = (d: FakeDaemon) => void;

const ME = OWNER;

export const CLUSTER_SEEDS: Record<string, Seed> = {
  /** Another cluster, Amber Fox: its own agents in a shop workspace, in place of the handline ones, and one of them asking the founder. */
  'second-cluster': (d) => {
    d.admin.rename('Amber Fox');
    d.sessions.clear();
    d.inbox.clear(); // the first-load items name the handline agents
    for (const name of ['shop.backend', 'shop.web'])
      d.sessions.set(
        name,
        newSession(
          { ...AGENTS[1], name, task: null, session: null, worktree: `/work/${name}`, branch: `yourname/${name}`, repo: 'acme/shop' },
          d.iso(),
        ),
      );
    const at = new Date(Date.now() - 5 * 60_000).toISOString();
    const ask = 'Rotate the API key?';
    d.tasks.seed({
      id: 41,
      from: ME,
      to: 'shop.backend',
      title: 'Rotate the payment API key',
      state: 'doing',
      created: at,
      body: 'The old key was in a log.',
      comments: [{ id: 1, at, author: 'shop.backend', text: ask, task: 41 }],
      turnLog: [{ at, who: `shop.backend → ${ME}`, text: ask, turn: 'push', comment: 1 }],
      turns: [{ agent: ME, ask, comment: 1, by: 'shop.backend', since: at, on_pass: null, evidence: null, edited: null, earlier: [] }],
      acting: ME,
    });
    d.inbox.add({ kind: 'decision', agent: 'shop.backend', title: 'Rotate the payment API key', body: ask, task: 41 });
    d.admin.prefs.pin(['shop.web']);
  },
  /** A Mac joined to a cluster with no workspace of its own (HANDLINE_FAKE_SEEDS=empty-board beside --cluster). */
  'empty-board': (d) => {
    d.sessions.clear();
    d.inbox.clear();
  },
  /** A fresh install: no agent, workspace or project yet, the first start's walk from its first screen (HANDLINE_FAKE_SEEDS=fresh). */
  fresh: freshInstall,
  ...FIRST_RUN_SEEDS,
  ...OPENING_SEEDS,
};

/** The first-run starts, which come only by name. */
export const CLUSTER_BY_NAME = [...FIRST_RUN_BY_NAME, ...OPENING_BY_NAME];
