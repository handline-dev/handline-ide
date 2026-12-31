import { describe, expect, it } from 'vitest';
import type { Near } from '#src/town/near.ts';
import { nextWaiting } from '#src/town/nextWaiting.ts';

const thing = (key: string, person: string, activity: 'you' | 'working') =>
  ({ key, at: [0, 0], opens: '', title: '', person: { key: person, activity } }) as unknown as Near;

describe('nextWaiting', () => {
  const things = [thing('desk:a', 'a', 'you'), thing('spot:a', 'a', 'you'), thing('desk:b', 'b', 'working'), thing('desk:c', 'c', 'you')];

  it('goes round each one waiting for the founder, once each', () => {
    expect(nextWaiting(things, 'me', '')?.key).toBe('desk:a');
    expect(nextWaiting(things, 'me', 'a')?.key).toBe('desk:c');
    expect(nextWaiting(things, 'me', 'c')?.key).toBe('desk:a');
  });

  it('goes nowhere with nobody waiting', () => {
    expect(nextWaiting([thing('desk:b', 'b', 'working')], 'me', '')).toBeNull();
  });
});
