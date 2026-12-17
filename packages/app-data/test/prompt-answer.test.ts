import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import type { Prompt } from '@handline/client';
import { answerSaid, usePromptAnswered, useWrite } from '#src/index.ts';
import { mount, openStore, probe, refuse, stubClient, unmount } from '#test/harness.tsx';

afterEach(unmount);

const prompt = (kind: string, options: Prompt['options']): Prompt => ({ id: 'p', agent: 'a', kind, lines: [], options, since: '' });

it('says a permission as Allowed, Allowed always or Denied', () => {
  const p = prompt('permission', [
    { key: '1', label: 'Yes', answer: 'yes' },
    { key: '2', label: 'Yes, again', answer: 'yes', rule: 'Bash(ls)' },
    { key: '3', label: 'No', answer: 'no' },
  ]);
  expect(answerSaid(p, '1')).toEqual({ yes: true, text: 'Allowed' });
  expect(answerSaid(p, '2')).toEqual({ yes: true, text: 'Allowed always' });
  expect(answerSaid(p, '3')).toEqual({ yes: false, text: 'Denied' });
});

it('says a question by what was picked or typed', () => {
  const p = prompt('question', [
    { key: '1', label: 'Lint' },
    { key: '2', label: 'Types' },
    { key: 'esc', label: 'Cancel' },
  ]);
  expect(answerSaid(p, ['1', '2']).text).toBe('You answered Lint, Types');
  expect(answerSaid(p, { text: 'Neither' }).text).toBe('You answered Neither');
  expect(answerSaid(p, 'esc')).toEqual({ yes: false, text: 'Cancelled' });
});

it('keeps the answer the daemon took, by its agent and prompt, and not one it refused', async () => {
  const stub = stubClient((m, p) => {
    if (m === 'prompt.answer' && p.prompt === 'p2') throw refuse();
    return {};
  });
  const v = probe(() => ({
    write: useWrite('prompt.answer', 'a'),
    taken: usePromptAnswered('a', 'p1'),
    refused: usePromptAnswered('a', 'p2'),
    other: usePromptAnswered('b', 'p1'),
  }));
  await mount(openStore(stub), v.node);
  await act(() => v.get().write.mutateAsync({ agent: 'a', prompt: 'p1', choice: '1' }));
  await act(() =>
    v
      .get()
      .write.mutateAsync({ agent: 'a', prompt: 'p2', choice: '1' })
      .then(
        () => {},
        () => {},
      ),
  );
  expect(v.get()).toMatchObject({ taken: '1', refused: undefined, other: undefined });
});
