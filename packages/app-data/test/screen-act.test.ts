import { expect, it } from 'vitest';
import { actWord } from '#src/index.ts';

it('names a window key, an opened address, an install and a reload; the rest read as using it', () => {
  expect(['key', 'openurl', 'install', 'reload'].map(actWord)).toEqual(['pressing', 'opening', 'installing', 'reloading']);
  expect([actWord('back'), actWord(undefined)]).toEqual(['using it', 'using it']);
});
