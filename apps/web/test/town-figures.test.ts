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

  it('gives each the same person whatever order the team comes in, as an office with its lead first and the agents list agree', () => {
    // More than there are people in their own clothes, so who chooses first decides who gets which.
    const team = Array.from({ length: OWN_CLOTHES + 3 }, (_, i) => ({ key: `a${i}`, name: `agent-${String(i).padStart(2, '0')}` }));
    const listed = figuresOf(team);
    expect(figuresOf([...team].reverse())).toEqual(listed);
    expect(figureRows(team.map((p) => ({ ...p, workspace: 'w' })))).toEqual(listed);
  });

  it('gives the team the same people whatever temps are at work, the temps choosing after it', () => {
    const team = Array.from({ length: OWN_CLOTHES + 3 }, (_, i) => ({ key: `a${i}`, name: `agent-${String(i).padStart(2, '0')}` }));
    const temps = [{ key: 'a0-2' }, { key: 'a5-1' }];
    const rows = figuresOf(team, temps);
    for (const p of team) expect(rows.get(p.key)).toBe(figuresOf(team).get(p.key));
    expect(temps.every((t) => rows.has(t.key))).toBe(true);
  });
});
