// What the conformance fixtures' remaining vars name, beyond the agents conformance.ts seeds: one fixture-world agent each, in the seed, not in a test.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { newSession } from '#src/session.ts';

/** An agent in each state word, as the view stores it. */
const STATES = ['running', 'idle', 'queued', 'parked', 'waiting', 'stalled', 'no_terminal'];

/** The var values (contract/README.md says what each names) that the seed in conformance.ts and this file play. */
export const MORE_VARS = {
  ask_agent: 'c.ask',
  page_agent: 'c.ask',
  task_owner: 'c.ask',
  schedule_agent: 'c.ask',
  running_agent: 'conf.working',
  transcript_agent: 'conf.reply',
  session_agent: 'conf.output',
  order_a: 's.idle',
  order_b: 's.running',
  dialogs_retired: '1',
  account: 'conf.main',
  warm_agent: 'conf.warm',
  cold_agent: 'conf.cold',
  view_alert_agent: 'conf.alert',
  order_retire_agent: 'o.gone',
  retire_agent: 'r.gone',
  retire_parent: 'r',
  create_workspace: 'w',
  create_taken: 'parent',
  create_name: 'fresh',
  files_agent: 'handline.architect', // local-ref-ok
  terminal_agent: 'conf.shell',
  styled_agent: 'conf.shell',
  proposal_seeded: '1',
  outlook_agent: 'grp.one',
  codex_source: '~/.codex',
  codex_account: 'conf.codex',
  ...Object.fromEntries(STATES.map((w) => [`state_${w}`, `s.${w}`])),
};

function plain(daemon: FakeDaemon, name: string, more: object = {}): void {
  const base = AGENTS.find((a) => a.name === 'handline.auditor')!; // local-ref-ok
  daemon.sessions.set(name, newSession({ ...base, name, ...more }, new Date().toISOString()));
}

/** A structured agent: no terminal. */
function agent(daemon: FakeDaemon, name: string, more: object = {}): void {
  plain(daemon, name, more);
  daemon.structure(name);
}

export function seedMoreVars(daemon: FakeDaemon): void {
  agent(daemon, 'c.ask');
  daemon.chat.ask('c.ask', 'which one?', 'p1');
  plain(daemon, 'conf.shell', { state: 'idle' });
  daemon.admin.worktrees.files.set('/work/handline.architect/notes/todo.md', { text: 'x', mtime: new Date().toISOString() }); // local-ref-ok
  daemon.accounts.add({ name: 'conf.codex', login_state: 'needs_login', vendor: 'codex' });
  daemon.proposals.raise({ id: 9101, title: 'An open change', diff: 'a' });
  daemon.proposals.raise({ id: 9102, title: 'A rejected change', diff: 'b', state: 'rejected' });
  daemon.accounts.add({ name: 'conf.main', label: 'Main work', login_state: 'ok' });
  const hourAgo = new Date(Date.now() - 3_600_000).toISOString();
  for (const [name, more] of [
    ['conf.warm', { state: 'idle' }],
    ['conf.cold', { state: 'idle', account: null }],
    ['o.gone', {}],
    ['r', {}],
    ['r.gone', {}],
    ['r.kid', {}],
    ['w.parent', { worktree: '/tmp' }],
  ] as const)
    agent(daemon, name, more);
  daemon.sessions.get('conf.cold')!.since = hourAgo;
  for (const name of ['conf.warm', 'conf.cold']) daemon.sessions.get(name)!.open = true;
  agent(daemon, 'conf.alert', { state: 'waiting' });
  daemon.sessions.get('conf.alert')!.prompt = {
    id: 'p-alert',
    kind: 'question',
    since: new Date().toISOString(),
    reason: 'Which one?',
  } as never;
  for (const w of STATES) agent(daemon, `s.${w}`, { state: w });
}
