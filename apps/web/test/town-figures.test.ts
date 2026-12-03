import { describe, expect, it } from 'vitest';
import { figureRows, figuresOf, OWN_CLOTHES, PEOPLE } from '#src/town/sheet.ts';

describe('figureRows', () => {
  it('gives teammates different people and leaves an unknown key without one, so it falls back to its letter', () => {
    const rows = figureRows([
      { key: 'a', workspace: 'w' },
      { key: 'b', workspace: 'w' },
      { key: 'c', workspace: 'v' },
    ]);
    expect(rows.get('a')).not.toBe(rows.get('b'));
    expect([...rows.values()].every((r) => r >= 0 && r < PEOPLE)).toBe(true);
    expect(rows.get('human')).toBeUndefined();
  });

  it('gives everyone of a team a person in their own clothes before anyone a mixed one, and all different while there are enough', () => {
    const team = (n: number) => [...figuresOf(Array.from({ length: n }, (_, i) => ({ key: `agent-${i}` }))).values()];
    expect(team(OWN_CLOTHES).every((r) => r < OWN_CLOTHES)).toBe(true);
    expect(new Set(team(OWN_CLOTHES)).size).toBe(OWN_CLOTHES);
    expect(new Set(team(PEOPLE)).size).toBe(PEOPLE);
    expect(team(PEOPLE + 3).every((r) => r >= 0 && r < PEOPLE)).toBe(true);
  });
});
