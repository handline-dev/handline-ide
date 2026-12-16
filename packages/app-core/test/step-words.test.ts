import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { TranscriptItem } from '@handline/client';
import { recordLine, runningWords, stepsLine } from '#src/step-words.ts';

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
