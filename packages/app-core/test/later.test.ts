import assert from 'node:assert/strict';
import { test } from 'node:test';
import { laterChoices, laterKey, laterPress, laterWhen } from '#src/later.ts';

const THU = new Date(2026, 11, 17, 16, 55).getTime();
const iso = (...d: [number, number, number, number]) => new Date(...d).toISOString();

test('the menu offers 3 hours, then days at 09:00, each with the time or day it means', () => {
  assert.deepEqual(laterChoices(THU), [
    { label: '3 hours', until: new Date(2026, 11, 17, 19, 55).toISOString(), means: '19:55' },
    { label: 'Tomorrow', until: iso(2026, 11, 18, 9), means: 'Fri 18' },
    { label: '3 days', until: iso(2026, 11, 20, 9), means: 'Sun 20' },
    { label: '1 week', until: iso(2026, 11, 24, 9), means: 'Thu 24' },
  ]);
});

test('one press puts off until 09:00 on the third day, over the end of a month too', () => {
  assert.deepEqual(laterPress(THU), { until: iso(2026, 11, 20, 9), date: 'Sun, Dec 20' });
  assert.equal(laterPress(new Date(2026, 11, 30, 1).getTime()).until, iso(2027, 0, 2, 9));
});

test('a return is said by its time today, by its day after, or by the task it waits for', () => {
  assert.equal(laterWhen({ until: iso(2026, 11, 17, 19) }, THU), '19:00');
  assert.equal(laterWhen({ until: iso(2026, 11, 20, 9) }, THU), 'Dec 20');
  assert.equal(laterWhen({ after_task: 9 }, THU), 'after T9');
});

test('a task, comment or machine row can be put off; a prompt, a proposal or a macOS ask cannot', () => {
  const row = (source: string) => ({ source, id: '7' }) as Parameters<typeof laterKey>[0];
  assert.equal(laterKey(row('comment')), 'comment:7');
  for (const source of ['macos', 'prompt', 'proposal']) assert.equal(laterKey(row(source)), null);
});
