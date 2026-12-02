import { describe, expect, it } from 'vitest';
import type { PendingRequest } from '@handline/client';
import { turnOpens } from '#src/requests/rows.tsx';
import { offerRoute } from '#src/layout/kinds.tsx';

const row = (over: Partial<PendingRequest>): PendingRequest =>
  ({
    task: null,
    title: '',
    kind: 'warning',
    source: 'machine',
    id: 'x',
    agent: null,
    ask: null,
    warning: null,
    last_at: '',
    ...over,
  }) as PendingRequest;
const warn = (w: Partial<NonNullable<PendingRequest['warning']>>) =>
  row({ warning: { kind: 'notice', ...w } as PendingRequest['warning'] });

describe('where a request row opens', () => {
  it('opens a step-down offer as its own page, not Settings', () => {
    const at = turnOpens(warn({ kind: 'review', agent: 'a/b', work: 'screen', level: 'one_in_two' }));
    expect(at).toBe('offer:a/b/screen');
    expect(offerRoute(at!)).toEqual({ agent: 'a/b', work: 'screen' });
  });

  it('opens a task, a proposal, an account, an agent chat, and Settings only for the disk', () => {
    expect(turnOpens(row({ task: 7, kind: 'ask' }))).toBe('task:7');
    expect(turnOpens(row({ source: 'proposal', id: '41', kind: 'decide' }))).toBe('proposal:41');
    expect(turnOpens(row({ source: 'proposal', id: '41', kind: 'decide' }), 'ada')).toBe('chat:ada');
    expect(turnOpens(warn({ kind: 'login', account: 'c1' }))).toBe('usage');
    expect(turnOpens(warn({ kind: 'delivery', agent: 'ada' }))).toBe('chat:ada');
    expect(turnOpens(warn({ kind: 'disk' }))).toBeNull();
    expect(turnOpens(row({ kind: 'allow', agent: 'ada', warning: null }))).toBe('chat:ada');
    expect(turnOpens(row({ kind: 'note', warning: null }))).toBe('requests');
  });
});
