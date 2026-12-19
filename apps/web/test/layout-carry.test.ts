import { describe, expect, it } from 'vitest';
import { carryOut, openTabsOf, takeCarried } from '#src/layout/carry.ts';
import type { Node } from '#src/layout/tree.ts';

const pane = (id: string, active: string, tabs: [string, string?][]): Node => ({
  kind: 'pane',
  id,
  active,
  tabs: tabs.map(([tid, opens]) => ({ id: tid, title: tid, opens })),
});

describe('what the mode switch carries', () => {
  it("is every tab with something open, each tab bar's shown one last", () => {
    const tabs = openTabsOf([pane('p', 'b', [['a', 'chat:x'], ['b', 'tasks'], ['e']]), pane('q', 'c', [['c', 'usage']])]);
    expect(tabs.map((t) => [t.opens, t.tab])).toEqual([
      ['chat:x', 'a'],
      ['tasks', 'b'],
      ['usage', 'c'],
    ]);
  });

  it('is given once, and nothing when the mode left had no reader', () => {
    carryOut('town');
    expect(takeCarried()).toEqual([]);
  });
});
