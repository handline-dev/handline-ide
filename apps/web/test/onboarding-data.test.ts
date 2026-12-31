import { describe, expect, it } from 'vitest';
import type { VendorStatus } from '@handline/client';
import { aiRows, checklist, itemsDone, itemsOf, type Facts } from '#src/onboarding/data/steps.ts';

const BOTH = ['claude', 'codex'];

const none: Facts = { connected: false, repos: 0, agents: 0, look: false };

describe('checklist', () => {
  it('asks a folder only of someone on their own, first', () => {
    expect(itemsOf('own')).toEqual(['folder', 'ai', 'github', 'mac', 'look']);
    expect(itemsOf('invite')).toEqual(['ai', 'github', 'mac', 'look']);
  });
  it('reads each item from the machine: an empty start counts its lead as the folder', () => {
    expect(itemsDone(none)).toEqual({ folder: false, ai: false, github: false, mac: false, look: false });
    expect(itemsDone({ connected: true, repos: 1, agents: 0, look: true })).toEqual({
      folder: true,
      ai: true,
      github: false,
      mac: false,
      look: true,
    });
    expect(itemsDone({ ...none, agents: 1 }).folder).toBe(true);
  });
  it('counts what is done, and shows until hidden or finished', () => {
    const half = checklist({ path: 'invite', hidden: false, facts: { ...none, connected: true } });
    expect([half.doneCount, half.total, half.allDone, half.shown]).toEqual([1, 2, false, true]);
    expect(checklist({ path: 'invite', hidden: true, facts: none }).shown).toBe(false);
    const all = checklist({ path: 'own', hidden: false, facts: { connected: true, repos: 1, agents: 1, look: true } });
    expect([all.doneCount, all.allDone, all.shown]).toEqual([3, true, false]);
  });
});

describe('checklist GitHub item', () => {
  it('is asked only with a GitHub remote, and done once gh is signed in', () => {
    expect(checklist({ path: 'invite', hidden: false, facts: none }).total).toBe(2);
    const open = checklist({ path: 'invite', hidden: false, facts: { ...none, github: false } });
    expect(open.items.map((i) => i.id)).toEqual(['ai', 'github', 'look']);
    expect(checklist({ path: 'invite', hidden: false, facts: { ...none, github: true } }).doneCount).toBe(1);
  });
});

describe('checklist Mac permissions item', () => {
  it('is asked only where the app has grants, and done once they are on', () => {
    const items = (mac?: boolean) => checklist({ path: 'invite', hidden: false, facts: { ...none, mac } });
    expect(items().items.map((i) => i.id)).toEqual(['ai', 'look']);
    expect(items(false).items.map((i) => i.id)).toEqual(['ai', 'mac', 'look']);
    expect(items(true).doneCount).toBe(1);
  });
});

describe('aiRows', () => {
  const vendors: VendorStatus[] = [
    { vendor: 'claude', binary: 'claude', installed: true, fix: 'curl … | sh' },
    {
      vendor: 'codex',
      binary: 'codex',
      installed: false,
      fix: 'curl -fsSL https://chatgpt.com/codex/install.sh | CODEX_NON_INTERACTIVE=1 sh',
    },
    { vendor: 'opencode', binary: 'opencode', installed: true, fix: '' },
  ];
  const acct = ({
    name,
    vendor,
    login_state,
    login,
  }: {
    name: string;
    vendor: string;
    login_state: 'ok' | 'needs_login';
    login?: { state: 'waiting' };
  }) => ({
    name,
    vendor,
    login_state,
    email: `${name}@example.com`,
    login: login && { login_id: 'l1', ...login },
  });

  it('offers claude and codex only, with what was found on this Mac', () => {
    const found = [
      { vendor: 'claude', source: '~/.claude', installed: true, logged_in: true, adoptable: false },
      { vendor: 'codex', source: '~/.codex', installed: true, logged_in: true, adoptable: true },
    ];
    const rows = aiRows({ vendors, found, accounts: [], shown: BOTH });
    expect(rows.map((r) => [r.vendor, r.state, r.source, r.adoptable, r.installed])).toEqual([
      ['claude', 'found', '~/.claude', false, true],
      ['codex', 'found', '~/.codex', true, false],
    ]);
  });
  it('prefers a ready account, then one logging in, over a found login', () => {
    const found = [{ vendor: 'codex', source: '~/.codex', installed: true, logged_in: true, adoptable: true }];
    const rows = aiRows({
      vendors,
      found,
      accounts: [
        acct({ name: 'claude', vendor: 'claude', login_state: 'ok' }),
        acct({ name: 'codex', vendor: 'codex', login_state: 'needs_login', login: { state: 'waiting' } }),
      ],
      shown: BOTH,
    });
    expect(rows.map((r) => [r.state, r.account])).toEqual([
      ['ready', 'claude'],
      ['logging_in', 'codex'],
    ]);
  });
  it('shows nothing found for a folder whose login is out, and keeps an account made earlier for the next login', () => {
    const found = [{ vendor: 'codex', source: '~/.codex', installed: true, logged_in: false, adoptable: true }];
    const [, codex] = aiRows({
      vendors,
      found,
      accounts: [acct({ name: 'codex', vendor: 'codex', login_state: 'needs_login' })],
      shown: BOTH,
    });
    expect([codex.state, codex.account, codex.email, codex.source]).toEqual(['none', 'codex', null, null]);
  });
  it('leaves out a vendor the daemon cannot run', () => {
    expect(aiRows({ vendors: vendors.slice(0, 1), found: [], accounts: [] }).map((r) => r.vendor)).toEqual(['claude']);
  });
});
