import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { TranscriptItem } from '@handline/client';
import { foldTurns } from '#src/chat.ts';
import { hlWords, quietSay, recordLine, runningWords, stepLine, stepsLine } from '#src/step-words.ts';

const step = (over: Partial<TranscriptItem>) => ({ id: 1, kind: 'tool', text: '', ...over }) as TranscriptItem;

test('a run of steps is one line: each verb once, in the order it first came', () => {
  const items = [step({ tool: 'Bash', text: 'ls' }), step({ tool: 'Edit', text: 'a/b.ts' }), step({ tool: 'Bash', text: 'pwd' })];
  assert.equal(stepsLine(items), 'Ran 2 commands, edited 1 file');
  assert.equal(runningWords(stepsLine(items)), 'Running 2 commands, edited 1 file');
  assert.equal(stepsLine([step({ kind: 'thinking' })]), 'Thought');
});

test('a turn with one step reads as that step, more as their count, none as its notes', () => {
  const note = step({ kind: 'reply', text: 'so far' });
  assert.equal(recordLine([step({ tool: 'Read', text: 'docs/plan.md' }), note]), 'Read docs/plan.md');
  assert.equal(recordLine([step({ tool: 'Read' }), step({ tool: 'Bash' }), note]), 'Ran 2 steps');
  assert.equal(recordLine([note, note]), '2 notes');
});

test('an hl call reads as what it did; a say to the person draws and counts nothing', () => {
  const bash = (text: string) => step({ tool: 'Bash', text });
  assert.equal(stepLine(bash('hl say architect "hi"')), 'Told architect');
  assert.equal(stepLine(bash('hl task handoff T7 cpo "note"')), 'Handed T7 to cpo');
  assert.equal(stepLine(bash('hl task new --assign cpo -t 2h "x" "y"')), 'Opened a task for cpo');
  assert.equal(stepLine(bash('hl progress --done 2 --of 5 "x"')), 'Noted progress 2 of 5');
  assert.equal(stepLine(bash('hl task done T9 "ok"')), 'Finished T9');
  assert.equal(stepLine(bash('hl lesson add x')), 'Ran hl lesson add');
  assert.equal(quietSay(bash('hl say human "done"')), true);
  assert.equal(quietSay(bash('hl say architect "hi"')), false);
  assert.equal(hlWords('ls'), null);
  const items = [
    bash('hl task comment T8 add "x"'),
    bash('hl say architect "y"'),
    bash('hl say human "z"'),
    bash('hl task handoff T1 cpo "n"'),
  ];
  assert.equal(stepsLine(items), 'Commented on T8, told architect, handed 1 task');
});

test('requested tasks count as opened and failed task commands count only as commands', () => {
  const request = step({ tool: 'Bash', text: 'hl task request msg --owner amy' });
  assert.equal(stepLine(request), 'Opened a task for amy');
  assert.equal(stepLine(step({ tool: 'Bash', text: 'hl task request msg' })), 'Opened a task from a message');
  const failed = ['new', 'done', 'handoff'].map((verb) => step({ tool: 'Bash', text: `hl task ${verb} T1`, failed: true }));
  assert.equal(stepLine(failed[0]), 'Ran hl task new T1');
  assert.equal(stepsLine([request, ...failed]), 'Opened 1 task, ran 3 commands');
});

test('a chat drops the say to the person from its steps and reads other hl steps by their words', () => {
  const entry = (id: number, text: string, description = 'does it') => ({
    kind: 'item' as const,
    id,
    at: '2026-01-01T00:00:00Z',
    item: step({ id, tool: 'Bash', text, description }),
  });
  const out = foldTurns([entry(1, 'hl say human "done"'), entry(2, 'hl say architect "hi"')] as never);
  const items = (out[0] as { items: TranscriptItem[] }).items;
  assert.equal(items.length, 1);
  assert.equal(items[0].description, '');
});
