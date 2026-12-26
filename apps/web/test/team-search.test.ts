import { expect, it } from 'vitest';
import { matchTeams, type Templates } from '#src/teams/templateSearch.ts';

const agent = (title: string, name: string) => ({ job: title, title, name }) as Templates['teams'][number]['agents'][number];
const team = (key: string, own: { title: string; tags?: string[]; agents: ReturnType<typeof agent>[] }) =>
  ({ key, line: `${own.title} line`, tags: [], ...own }) as Templates['teams'][number];
const templates: Templates = {
  jobs: [],
  tags: [{ key: 'ios', label: 'iPhone', facet: 'make' }],
  teams: [
    team('a', { title: 'Solo app', agents: [agent('Builder', 'maker')] }),
    team('b', { title: 'Phone app', tags: ['ios'], agents: [agent('Designer', 'pen')] }),
  ],
};

it('a word prefix matches title, tag label, job title and agent name, case-insensitively', () => {
  const keys = (query: string) => matchTeams(templates, query).map((t) => t.key);
  expect(keys('')).toEqual(['a', 'b']);
  expect(keys('SOL')).toEqual(['a']);
  expect(keys('iphone')).toEqual(['b']);
  expect(keys('design')).toEqual(['b']);
  expect(keys('mak')).toEqual(['a']);
  expect(keys('app design')).toEqual(['b']);
  expect(keys('zzz')).toEqual([]);
});
