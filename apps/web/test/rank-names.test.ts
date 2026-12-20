import { describe, expect, it } from 'vitest';
import { rankNames } from '#src/ui/rankNames.ts';

describe('rankNames', () => {
  const words: Record<string, string> = {
    'p/research': 'research',
    'o/architect': 'piotee/architect',
    'h/architect': 'architect',
    'h/lead': 'lead',
  };
  it('puts a start match of the own workspace first, a word start next, a substring last', () => {
    const own = (k: string) => k.startsWith('h/');
    expect(rankNames(Object.keys(words), 'arch', { words: (k) => words[k], own })).toEqual(['h/architect', 'o/architect', 'p/research']);
  });
});
