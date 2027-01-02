import type { LoginNeed } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { newSession } from '#src/session.ts';
import { task } from '#src/seedkit.ts';
import { ACCOUNT_SEEDS } from '#src/seeds-account.ts';
import { RUNNER_NODE, SELF_NODE } from '#src/usage.ts';

const REMOTE = 'studio';
const PINNED = 'studio.review';
const NO_ACCOUNT = 'studio.notes';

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
  ...ACCOUNT_SEEDS,
  'login-needs': (d) => {
    d.accounts.usageMoved('beta', { machines: [SELF_NODE] });
    d.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac' });
    addAgents(d, [REMOTE, PINNED, NO_ACCOUNT]);
    d.spaces.putOn(REMOTE, RUNNER_NODE);
    waiting(d, REMOTE, { id: 9581, need: { machine: RUNNER_NODE, vendor: 'claude', accounts: ['alpha', 'beta'] } });
    waiting(d, PINNED, { id: 9582, need: { machine: RUNNER_NODE, vendor: 'claude', accounts: ['beta'] }, pin: 'beta' });
    waiting(d, NO_ACCOUNT, { id: 9583, need: { machine: RUNNER_NODE, vendor: 'codex', accounts: [] } });
  },
  // An owner's agent on a device without its tool: the daemon names the tool to install and offers no account.
  'tool-missing': (d) => {
    d.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac' });
    addAgents(d, [NO_ACCOUNT]);
    d.spaces.putOn(REMOTE, RUNNER_NODE);
    const s = d.sessions.get(NO_ACCOUNT)!;
    s.state = 'idle';
    s.fx.view = { ...s.fx.view, needs_login: { machine: RUNNER_NODE, vendor: 'claude', accounts: [], tool_missing: true } };
    // This fixture has a Claude account already logged in on Studio, so the hold ends after installation.
    d.admin.cliUpdate.onInstalled = (node, vendor) => {
      const need = s.fx.view?.needs_login;
      if (node !== RUNNER_NODE || vendor !== 'claude') return;
      if (!need?.tool_missing || need.machine !== node || need.vendor !== vendor) return;
      s.fx.view = { ...s.fx.view, needs_login: null };
      d.changeLater(() => {}, [NO_ACCOUNT]);
    };
  },
  'tool-missing-unsupported': (d) => {
    LOGIN_SEEDS['tool-missing']?.(d);
    d.admin.lent.get('d-studio')!.row.cli_installs = {};
  },
  'tool-missing-waiting': (d) => {
    LOGIN_SEEDS['tool-missing']?.(d);
    d.admin.nodeUpdate.actions.begin('cli_update', `${RUNNER_NODE}:claude`, 'waiting');
    d.admin.nodeUpdate.actions.count('cli_update', `${RUNNER_NODE}:claude`, { done: 0, of: 1 });
  },
  'tool-missing-failed': (d) => {
    LOGIN_SEEDS['tool-missing-waiting']?.(d);
    d.admin.nodeUpdate.actions.stage('cli_update', `${RUNNER_NODE}:claude`, 'installing');
    d.admin.cliUpdate.finish(RUNNER_NODE, 'claude', {
      said: 'The install command failed',
      command: 'npm install -g @anthropic-ai/claude-code',
      output: 'Install failed',
    });
  },
};
