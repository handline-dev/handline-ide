import { expect, it } from 'vitest';
import { readingNow, setReading } from '#src/reading.ts';

it('a chat clears the reading mark only while it is still its own', () => {
  setReading('a');
  setReading('b');
  setReading(null, 'a'); // a's chat left after b took the keys: b stays
  expect(readingNow()).toBe('b');
  setReading(null, 'b');
  expect(readingNow()).toBe(null);
});
