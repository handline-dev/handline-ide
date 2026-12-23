import { describe, expect, it } from 'vitest';
import { weekState, worstPace } from '#src/usage/pace.ts';

const day = (iso: string) => `at ${iso}`;
const state = (used: number | null, out: string | null = null, reset: string | null = 'R') => weekState({ used, out, reset, day });

describe('weekState', () => {
  it('is nothing with no reading', () => {
    expect(state(null)).toBe(null);
  });
  it('says on pace under 80% when the week lasts to its reset', () => {
    expect(state(50)).toMatchObject({ head: 'On pace', detail: 'lasts to reset at R', text: 'on pace', tone: 'ok', ahead: false });
  });
  it('says when it runs out under 80% when the week runs short', () => {
    expect(state(50, 'O')).toMatchObject({
      head: 'Runs out at O',
      detail: 'then wait for reset at R',
      text: 'runs out at O',
      tone: 'warn',
    });
  });
  it('says the percent used from 80%', () => {
    expect(state(95, 'O')).toMatchObject({
      head: '95% used',
      detail: 'runs out at O · then wait for reset at R',
      text: '95%',
      tone: 'warn',
    });
    expect(state(80)).toMatchObject({ head: '80% used', detail: 'lasts to reset at R' });
    expect(state(79.9)?.head).toBe('On pace');
  });
  it('says full, and when it is back', () => {
    expect(state(100)).toMatchObject({ head: 'Full', detail: 'back at R', text: 'full till at R', tone: 'danger' });
  });
});

describe('worstPace', () => {
  it('names the tool in the worse state', () => {
    const pick = worstPace([
      { name: 'Claude', pace: state(50) },
      { name: 'Codex', pace: state(95) },
    ]);
    expect(pick?.text).toBe('Codex 95%');
  });
  it('is null when none is read', () => {
    expect(worstPace([{ name: 'Claude', pace: null }])).toBe(null);
  });
});
