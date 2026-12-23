import type { LoginNeed } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { newSession } from '#src/session.ts';
import { task } from '#src/seedkit.ts';
import { RUNNER_NODE, SELF_NODE } from '#src/usage.ts';

const REMOTE = 'studio';
const PINNED = 'studio.review';
const NO_ACCOUNT = 'studio.notes';
const CODEX = 'studio.code';

function addAgents(d: FakeDaemon, agents: string[]) {
  for (const name of agents) d.sessions.set(name, newSession({ ...AGENTS[0], name, task: null, session: null }, d.iso()));
}

function waiting(d: FakeDaemon, agent: string, { id, need, pin = '' }: { id: number; need: LoginNeed; pin?: string }) {
  const s = d.sessions.get(agent)!;
  const title = 'Review the workspace';
  s.open = false;
  s.state = 'idle';
  s.fx.view = { ...s.fx.view, needs_login: need };
  s.fx.task = { id, title };
  s.settings.account = pin;
  s.settings.vendor = need.vendor;
  task(d, id, { id, from: 'human', to: agent, title, state: 'queued' });
}

export const LOGIN_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  'login-needs': (d) => {
    d.accounts.usageMoved('beta', { machines: [SELF_NODE] });
    d.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac', on: true });
    addAgents(d, [REMOTE, PINNED, NO_ACCOUNT]);
    d.spaces.putOn(REMOTE, RUNNER_NODE);
    waiting(d, REMOTE, { id: 9581, need: { machine: RUNNER_NODE, vendor: 'claude', accounts: ['alpha', 'beta'] } });
    waiting(d, PINNED, { id: 9582, need: { machine: RUNNER_NODE, vendor: 'claude', accounts: ['beta'] }, pin: 'beta' });
    waiting(d, NO_ACCOUNT, { id: 9583, need: { machine: RUNNER_NODE, vendor: 'codex', accounts: [] } });
  },
  // An owner's agent on a device without its tool: the daemon names the tool to install and offers no account.
  'tool-missing': (d) => {
    d.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac', on: true });
    addAgents(d, [NO_ACCOUNT]);
    d.spaces.putOn(REMOTE, RUNNER_NODE);
    const s = d.sessions.get(NO_ACCOUNT)!;
    s.state = 'idle';
    s.fx.view = { ...s.fx.view, needs_login: { machine: RUNNER_NODE, vendor: 'claude', accounts: [], tool_missing: true } };
  },
  'move-login-needs': (d) => {
    d.accounts.usageMoved('beta', { machines: [SELF_NODE] });
    d.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac', on: true });
    addAgents(d, [REMOTE, CODEX]);
    d.accounts.add({ name: 'sigma', vendor: 'codex', machines: [SELF_NODE] });
    const codex = d.sessions.get(CODEX)!;
    codex.settings.vendor = 'codex';
    codex.fx.account = 'sigma';
  },
};
