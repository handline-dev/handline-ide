import { describe, expect, it } from 'vitest';
import type { PendingRequest } from '@handline/client';
import { turnOpens } from '#src/requests/rows.tsx';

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
const warn = (w: Partial<NonNullable<PendingRequest['warning']>>) => row({ warning: { kind: 'notice', ...w } });

describe('where a request row opens', () => {
  it('opens a task, a proposal, an account, an agent chat, and Settings only for the disk', () => {
    expect(turnOpens(row({ task: 7, kind: 'ask' }))).toBe('task:7');
    expect(turnOpens(row({ source: 'proposal', id: '41', kind: 'decide' }))).toBe('proposal:41');
    expect(turnOpens(row({ source: 'proposal', id: '41', kind: 'decide' }), 'ada')).toBe('chat:ada');
    expect(turnOpens(warn({ kind: 'login', account: 'c1' }))).toBe('usage');
    expect(turnOpens(warn({ kind: 'delivery', agent: 'ada' }))).toBe('chat:ada');
    expect(turnOpens(warn({ kind: 'disk' }))).toBeNull();
    expect(turnOpens(warn({ kind: 'signin' }))).toBeNull();
    expect(turnOpens(row({ kind: 'allow', agent: 'ada', warning: null }))).toBe('chat:ada');
    expect(turnOpens(row({ kind: 'ask', warning: null }))).toBe('requests');
  });
});
