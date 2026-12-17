import { expect, it } from 'vitest';
import { moveBefore } from '#src/sidebar/workspaceDrag.ts';

it('a workspace moves before another, or last', () => {
  expect(moveBefore(['a', 'b', 'c'], 'c', 'a')).toEqual(['c', 'a', 'b']);
  expect(moveBefore(['a', 'b', 'c'], 'a', 'c')).toEqual(['b', 'a', 'c']);
  expect(moveBefore(['a', 'b', 'c'], 'a', null)).toEqual(['b', 'c', 'a']);
  expect(moveBefore(['a', 'b', 'c'], 'a', 'gone')).toEqual(['b', 'c', 'a']);
});
