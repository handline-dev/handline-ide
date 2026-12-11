import { QueryClient } from '@tanstack/react-query';
import { beforeEach, describe, expect, it } from 'vitest';
import type { Task } from '@handline/client';
import { listHolds, placeTask, stateIs, type TaskFilter } from '#src/task-lists.ts';
import { qk, writes, type WriteCtx } from '#src/index.ts';

const D = 'd1';
const STATES = ['draft', 'queued', 'doing', 'done', 'discarded'];
const task = (over: Partial<Task> & { id: number }): Task =>
  ({ title: 't', from: 'me', to: 'a', state: 'queued', parent: null, ...over }) as Task;

describe('stateIs', () => {
  it('reads the groups as the daemon does', () => {
    const want: Record<string, string[]> = { open: ['queued', 'doing'], closed: ['done', 'discarded'] };
    for (const w of ['open', 'closed', ...STATES])
      for (const st of STATES) expect(stateIs(w, st), `${w} ${st}`).toBe(want[w] ? want[w].includes(st) : w === st);
  });
});

describe('listHolds', () => {
  const t = task({ id: 7, to: 'a', from: 'b', acting: 'h', asker: 'r', parent: 3, my_request: true, tags: ['fe', 'be'] });
  const cases: [TaskFilter, Partial<Task>, boolean | undefined][] = [
    [{}, {}, true],
    [{}, { state: 'done' }, false],
    [{ all: true }, { state: 'discarded' }, true],
    [{ state: 'open' }, { state: 'doing' }, true],
    [{ state: 'open' }, { state: 'draft' }, false],
    [{ state: 'draft' }, { state: 'doing' }, false],
    [{ state: 'closed' }, { state: 'done' }, true],
    [{ state: 'closed' }, { state: 'queued' }, false],
    [{ state: 'done' }, { state: 'discarded' }, false],
    [{ owner: 'a' }, {}, true],
    [{ owner: 'x' }, {}, false],
    [{ acting: 'h' }, {}, true],
    [{ acting: 'a' }, {}, false],
    [{ acting: 'a' }, { acting: undefined }, true],
    [{ reporter: 'r' }, {}, true],
    [{ reporter: 'x' }, {}, false],
    [{ from: 'b' }, {}, true],
    [{ from: 'x' }, {}, false],
    [{ parent: 3 }, {}, true],
    [{ parent: 4 }, {}, false],
    [{ my_requests: true }, {}, true],
    [{ my_requests: true }, { my_request: false }, false],
    [{ tags: ['FE'] }, {}, true],
    [{ tags: ['fe', 'ux'] }, {}, false],
    [{ before: 8 }, {}, true],
    [{ before: 7 }, {}, false],
    [{ ids: [7] }, { state: 'done' }, true],
    [{ ids: [8] }, {}, false],
    [{ ids: [7], owner: 'x' }, {}, false],
    [{ tags: [' fe'] }, {}, true],
    [{ under: 3 }, {}, undefined],
    [{ request: 3 }, {}, undefined],
    [{ decided_since: 't' }, {}, undefined],
    [{ my_turn: true }, {}, undefined],
  ];
  it.each(cases)('%j over %j is %s', (f, over, want) => expect(listHolds(f, { ...t, ...over })).toBe(want));
});

describe('placing a task in the cached lists', () => {
  let qc: QueryClient;
  let c: WriteCtx;
  beforeEach(() => {
    qc = new QueryClient();
    c = { qc, d: D, me: 'me', author: 'me', now: 't', row: -1 };
  });
  const key = (f: TaskFilter) => [...qk.tasks(D), f];
  const ids = (f: TaskFilter) => qc.getQueryData<{ items: Task[] }>(key(f))!.items.map((x) => x.id);
  const seed = (f: TaskFilter, items: Task[], more = false) => qc.setQueryData(key(f), { items, more });

  it('a change keeps an open task in the open list and adds one, never cutting an unpaged list', () => {
    const many = Array.from({ length: 60 }, (_, i) => task({ id: 100 - i }));
    seed({ state: 'open' }, many);
    seed({ state: 'closed', order: 'closed' }, [task({ id: 1, state: 'done' })]);
    placeTask({ qc, d: D, t: task({ id: 90, state: 'doing' }), again: true });
    placeTask({ qc, d: D, t: task({ id: 200 }), again: true });
    expect(ids({ state: 'open' })).toHaveLength(61);
    expect(ids({ state: 'closed', order: 'closed' })).toEqual([1]);
  });

  it('task.new enters only the lists that will hold it', () => {
    seed({ state: 'open' }, [task({ id: 5 })]);
    seed({ state: 'draft' }, [task({ id: 4, state: 'draft' })]);
    seed({ state: 'closed', order: 'closed' }, []);
    seed({ state: 'open', owner: 'b' }, []);
    writes['task.new'].patch!(c, { owner: 'a', title: 'n', body: '' } as never);
    expect(ids({ state: 'open' })).toHaveLength(2);
    expect(ids({ state: 'open' })[0]).toBeLessThan(0);
    expect(ids({ state: 'draft' })).toEqual([4]);
    expect(ids({ state: 'closed', order: 'closed' })).toEqual([]);
    expect(ids({ state: 'open', owner: 'b' })).toEqual([]);
  });

  it('a verb moves a run draft out of Drafts and into the open list', () => {
    seed({ state: 'draft' }, [task({ id: 4, state: 'draft' })]);
    seed({ state: 'open' }, [task({ id: 5 })]);
    writes['task.queue'].patch!(c, { tasks: [4] } as never);
    expect(ids({ state: 'draft' })).toEqual([]);
    expect(ids({ state: 'open' })).toEqual([5, 4]);
  });
});
