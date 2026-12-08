import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FakeInbox } from '#src/inbox.ts';

test('an inbox change Requests answers from tells for_you; other kinds tell only the inbox', () => {
  const told: string[] = [];
  const host = { emit: (topic: string, type: string) => void told.push(`${topic} ${type}`), tasks: { comment: () => 0 } };
  const servesInbox = false; // no seeded items
  const inbox = new FakeInbox(host, () => '2026-01-01T00:00:00Z', servesInbox);
  const ask = inbox.add({ kind: 'decision', title: 'A or B?' });
  inbox.retext(ask, 'A, B or C?');
  inbox.markRead({ ids: [ask.id] });
  inbox.add({ kind: 'result', title: 'done' });
  assert.deepEqual(told, [
    'inbox inbox.added',
    'for_you for_you.changed',
    'inbox inbox.changed',
    'for_you for_you.changed',
    'inbox inbox.changed',
    'for_you for_you.changed',
    'inbox inbox.added',
  ]);
});
