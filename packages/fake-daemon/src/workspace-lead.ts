import { SETTINGS, type Account, type Repo, type Settings } from '@handline/contract';
import { VENDORS } from '#src/accounts.ts';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { AGENTS, type AgentFixture } from '#src/fixtures.ts';
import { madeHere } from '#src/names.ts';
import { SELF_NODE } from '#src/usage.ts';

export function optionalLeadAccount(value: unknown): string {
  if (value == null) return '';
  if (typeof value !== 'string') throw invalidParams('account is text and not empty', 'account');
  return value.trim() ? value : '';
}

type LeadPlacement = { pin: string; owner: string; node: string; accounts: Account[] };

/** The live default leaves Claude unpinned. Codex is picked only when Claude has no login on this machine. */
function leadAccount({ pin, owner, node, accounts }: LeadPlacement): { account: string | null; vendor: string } {
  if (pin) {
    const selected = accounts.find(({ name }) => name === pin);
    if (!selected) throw new Failure('not_found', `no such account: ${pin}`, { what: 'account', name: pin });
    if (selected.person?.key !== owner) throw refused({ gate: 'role', reason: "a workspace's lead runs only on accounts its owner added" });
    if (!VENDORS.includes(selected.vendor))
      throw invalidParams(`no driver for vendor ${JSON.stringify(selected.vendor)}; known: ${[...VENDORS].sort().join(', ')}`, 'account');
    return { account: pin, vendor: selected.vendor };
  }
  let codex: string | null = null;
  for (const row of accounts) {
    if (row.person?.key !== owner || row.stalled || (node === SELF_NODE ? row.login_state !== 'ok' : !row.machines.includes(node)))
      continue;
    if (row.vendor === 'claude') return { account: null, vendor: 'claude' };
    if (row.vendor === 'codex' && (codex === null || row.name < codex)) codex = row.name;
  }
  return { account: codex, vendor: codex === null ? 'claude' : 'codex' };
}

export function newWorkspaceLead(input: LeadPlacement & { name: string; repo: Repo; settings: Settings['values'] }): AgentFixture {
  const { name, owner, repo, settings } = input;
  const { account, vendor } = leadAccount(input);
  madeHere.add(name);
  const defaults: Record<string, { model: string; effort: string }> = {
    claude: {
      model: settings.default_model_claude ?? SETTINGS.model.default,
      effort: settings.default_effort_claude ?? SETTINGS.effort.default,
    },
    codex: {
      model: settings.default_model_codex ?? SETTINGS.default_model_codex.default,
      effort: settings.default_effort_codex ?? SETTINGS.default_effort_codex.default,
    },
  };
  const { model, effort } = defaults[vendor] ?? { model: '', effort: SETTINGS.effort.default };
  return {
    ...AGENTS[0],
    name,
    role: 'lead',
    account,
    model,
    vendor,
    effort,
    state: 'parked',
    task: null,
    worktree: `${repo.path}.${name}`,
    branch: `agent/${name}`,
    session: null,
    view: owner ? { owner } : undefined,
  };
}
