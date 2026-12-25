import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it } from 'vitest';
import { MoveSteps } from '#src/workspace/MoveSteps.tsx';
import type { MoveRun, Moving } from '#src/workspace/moveRun.ts';

const show = (props: Parameters<typeof MoveSteps>[0]) => {
  const el = document.createElement('div');
  const root = createRoot(el);
  act(() => root.render(<MoveSteps {...props} />));
  const text = el.textContent ?? '';
  act(() => root.unmount());
  return text;
};

it('the stop stage reads as under way with its count while agents are let go', () => {
  const moving = { stage: 'stop', done: 1, total: 3 } as Moving;
  const text = show({ moving });
  expect(text).toContain('Stop agents and write handoffs1 of 3');
  expect(text).toContain('Clone from GitHub');
});

it('a move that failed at stop shows it as stopped', () => {
  const run = { at: 'stop', reason: 'Nope', seen: { stop: { done: 1, total: 3 } } } as unknown as MoveRun;
  const text = show({ run, failed: true });
  expect(text).toContain('stopped at 1 of 3');
  expect(text).not.toContain('Clone from GitHub');
});
