import { describe, expect, it } from 'vitest';
import type { VendorStatus } from '@handline/client';
import { aiRows, resumeAt, stepsDone, type Facts } from '#src/onboarding/data/steps.ts';

// Codex is hidden from the screens but its rows still work when it is shown.
const BOTH = ['claude', 'codex'];

const none: Facts = { accounts: [], notify: 'default', notifySkipped: false, repos: 0, agents: 0 };
const all = { ai: true, notify: true, project: true, agent: true };

describe('stepsDone', () => {
  it('reads each step from the machine', () => {
    expect(stepsDone(none)).toEqual({ ai: false, notify: false, project: false, agent: false });
    const f: Facts = { ...none, accounts: [{ login_state: 'ok' }], notify: 'granted', repos: 1, agents: 1 };
    expect(stepsDone(f)).toEqual(all);
  });
  it('ticks notifications on a skip or where the browser has none', () => {
    expect(stepsDone({ ...none, notifySkipped: true }).notify).toBe(true);
    expect(stepsDone({ ...none, notify: 'unsupported' }).notify).toBe(true);
    expect(stepsDone({ ...none, notify: 'denied' }).notify).toBe(false);
  });
});

describe('resumeAt', () => {
  it('opens where the person left when that step is still open', () => {
    expect(resumeAt({ ...all, notify: false, project: false }, 2)).toBe(2);
  });
  it('moves on to the next open step, wrapping round', () => {
    expect(resumeAt({ ...all, notify: false, agent: false }, 2)).toBe(3);
    expect(resumeAt({ ...all, ai: false }, 2)).toBe(0);
  });
  it('clamps a kept step out of range', () => {
    expect(resumeAt({ ...all, agent: false }, 9)).toBe(3);
  });
});

describe('aiRows', () => {
  const vendors: VendorStatus[] = [
    { vendor: 'claude', binary: 'claude', installed: true, fix: 'curl … | sh' },
    { vendor: 'codex', binary: 'codex', installed: false, fix: 'npm install -g @openai/codex' },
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
      { vendor: 'claude', source: '~/.claude', logged_in: true, adoptable: false },
      { vendor: 'codex', source: '~/.codex', logged_in: true, adoptable: true },
    ];
    const rows = aiRows({ vendors, found, accounts: [], shown: BOTH });
    expect(rows.map((r) => [r.vendor, r.state, r.source, r.adoptable, r.installed])).toEqual([
      ['claude', 'found', '~/.claude', false, true],
      ['codex', 'found', '~/.codex', true, false],
    ]);
  });
  it('prefers a ready account, then one logging in, over a found login', () => {
    const found = [{ vendor: 'codex', source: '~/.codex', logged_in: true, adoptable: true }];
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
    const found = [{ vendor: 'codex', source: '~/.codex', logged_in: false, adoptable: true }];
    const [, codex] = aiRows({
      vendors,
      found,
      accounts: [acct({ name: 'codex', vendor: 'codex', login_state: 'needs_login' })],
      shown: BOTH,
    });
    expect([codex!.state, codex!.account, codex!.email, codex!.source]).toEqual(['none', 'codex', null, null]);
  });
  it('leaves out a vendor the daemon cannot run', () => {
    expect(aiRows({ vendors: vendors.slice(0, 1), found: [], accounts: [] }).map((r) => r.vendor)).toEqual(['claude']);
  });
});
