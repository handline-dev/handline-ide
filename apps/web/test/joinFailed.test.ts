import { expect, test, vi } from 'vitest';

vi.mock('#src/ui/toast.tsx', () => ({ toast: vi.fn() }));
const { Refused, failedLine } = await import('#src/ui/toastFailed.ts');
const { inviteState } = await import('#src/settings/data/people.ts');
import type { Person } from '@handline/client';

test("a shell's refusal keeps its reason, and the account server's codes read in plain words", () => {
  expect(failedLine('Not done', new Refused('This Mac is already in that team'))).toBe('Not done: This Mac is already in that team');
  expect(failedLine('Not done', new Refused('account server: invalid_invite (400)'))).toBe(
    'Not done: Invite used or expired · ask its sender for a new one',
  );
  expect(failedLine('Not done', new Refused('account server: already_member (409)'))).toBe('Not done: Already in that team');
  expect(failedLine('Not done', new TypeError('x is undefined'))).toBe('Not done: no answer from Handline');
});

test('an open invite copies the link people.list gives, and one the daemon says expired reads Expired with no link', () => {
  const now = Date.parse('2026-12-19T00:00:00Z');
  const p = { invited_until: '2026-12-21T00:00:00Z', invite_link: 'https://handline.dev/join/t' } as Person;
  expect(inviteState(p, now)).toEqual({ link: 'https://handline.dev/join/t', left: 'Expires in 2 days' });
  expect(inviteState(p, Date.parse('2026-12-20T12:00:00Z')).left).toBe('Expires in 1 day');
  expect(inviteState({ ...p, join_state: 'expired' }, now)).toEqual({ link: null, left: 'Expired' });
  expect(inviteState({ ...p, join_state: 'failed', invited_until: null }, now)).toEqual({ link: null, left: 'Expired' });
});
