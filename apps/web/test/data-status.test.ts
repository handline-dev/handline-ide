import { describe, expect, it } from 'vitest';
import type { Methods } from '@handline/client';
import { askDraft, dataItems, verdictOf } from '#src/settings/data/dataStatus.ts';

type Status = Methods['data.status']['result'];
const names: Record<string, string> = { m1: 'Mac mini', m2: 'MacBook Air' };
const status = (chats: Status['chats'], workspaces: Status['workspaces']) =>
  dataItems(
    { chats, shareable: false, workspaces },
    (n) => names[n] ?? n,
    (k) => k,
  );
const main = { node: 'm1', main: true, state: 'live' } as const;
const air = { node: 'm2', main: false, state: 'behind', behind_s: 40 } as const;
const folder = (name: string, repo: string | null, only: number) => ({
  folder: name,
  copies: repo ? 2 : 1,
  repo,
  branches_only_here: only,
});
const work = (workspace: string, folders: ReturnType<typeof folder>[]) => ({ workspace, node: 'm1', folders });

describe('Data page items', () => {
  it('counts folders and shows a workspace as its worst folder', () => {
    const items = status(
      [main, air],
      [
        work('handline', [folder('ide', 'o/ide', 4), folder('server', 'o/server', 0), folder('notes', null, 0)]),
        work('harbor', [folder('harbor', 'o/h', 0)]),
      ],
    );
    expect(verdictOf(items)).toEqual({ tone: 'red', words: '1 folder with only 1 copy' });
    expect(items[1]).toMatchObject({ copies: 1, tone: 'red', note: '1 folder with 1 copy' });
    expect(items[2]).toMatchObject({ tone: 'green', note: '' });
  });

  it('shows the folder itself for a workspace with one, amber when only branches are missing, Safe when all is green', () => {
    const [, one] = status([main, air], [work('keep', [folder('keep', 'o/keep', 1)])]);
    expect(one).toMatchObject({ tone: 'amber', note: '1 branch only on Mac mini' });
    expect(verdictOf(status([main, air], [work('keep', [folder('keep', 'o/keep', 1)])])).tone).toBe('amber');
    expect(verdictOf(status([main, air], [work('harbor', [folder('harbor', 'o/h', 0)])]))).toEqual({ tone: 'green', words: 'Safe' });
  });

  it('counts a stopped copy as no copy, and tells where the only one is', () => {
    const [chats] = status([main, { ...air, state: 'stopped' }], []);
    expect(chats).toMatchObject({ copies: 1, tone: 'red', note: 'Only on Mac mini · nothing takes over if it stops' });
  });

  it('writes the draft naming each red and amber folder', () => {
    const item = status([main, air], [work('handline', [folder('ide', 'o/ide', 4), folder('notes', null, 0)])])[1];
    expect(askDraft(item as never, 'Mac mini')).toBe(
      'Data page: in handline, ide has 4 branches only on Mac mini and notes has only 1 copy (on Mac mini, no repo). Please push those branches of ide and put notes on GitHub (ask me public or private).',
    );
  });
});
