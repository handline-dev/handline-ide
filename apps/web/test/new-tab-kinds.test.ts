import { describe, expect, it } from 'vitest';
import { newTabKinds } from '#src/layout/newTabKinds.ts';
import { carry, choices, needsAgent } from '#src/layout/kinds.tsx';

const kinds = [
  { kind: 'newshell', label: 'Terminal' },
  { kind: 'web', label: 'Web' },
  { kind: 'tasks', label: 'Tasks' },
];
const nameOf = (k: string) => (k === 'a2' ? 'architect' : k);

describe("the + menu's Terminal", () => {
  it('names the agent on screen, whose worktree the shell opens in, and asks nothing', () => {
    const m = newTabKinds({ kinds, who: 'a2', nameOf });
    expect(m[0]).toEqual({ kind: 'newshell', label: 'Terminal', hint: 'architect' });
  });
  it('with no agent on screen opens a plain shell: no name', () => {
    const m = newTabKinds({ kinds, who: null, nameOf });
    expect(m[0]).toEqual({ kind: 'newshell', label: 'Terminal', hint: undefined });
    expect(m[2]).toEqual({ kind: 'tasks', label: 'Tasks' });
  });
});

describe('a plain shell', () => {
  it('never takes the agent of the pane it is moved or reopened in; an agent kind with none still does', () => {
    expect(carry('shell:h1', 'a2')).toBe('shell:h1');
    expect(carry('shell:h1|a3', 'a2')).toBe('shell:h1|a3');
    expect(carry('diff', 'a2')).toBe('diff|a2');
  });
});

describe('what a new tab offers', () => {
  it('holds no kind that needs an agent: those open from the agent screen', () => {
    expect(choices.some((c) => needsAgent(c.kind))).toBe(false);
  });
});
