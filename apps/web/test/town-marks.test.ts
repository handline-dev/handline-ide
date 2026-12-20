import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Activity } from '@handline/app-core/shared';
import { asksOf, cutTo, kindOf, loadOf, markOf, queueOf, stepsOf, tipOf, waitingOf } from '#src/town/marks.ts';
import type { Person } from '#src/town/model.ts';
import { POP_LETTERS, POP_MS, popsOf, saidOf, spoken, worded } from '#src/town/pops.ts';

const person = ({
  key,
  activity,
  doing = null,
  why = null,
}: {
  key: string;
  activity: Activity;
  doing?: string | null;
  why?: string | null;
}): Person => ({
  key,
  name: key,
  activity,
  doing,
  queue: 0,
  cached: false,
  why,
});

describe('the mark over a person', () => {
  it('is for one on hold, stopped, asking the viewer, or at rest waiting on another task', () => {
    const all: Activity[] = ['working', 'waking', 'you', 'held', 'error', 'resting'];
    expect(all.map((activity) => markOf({ activity }, 'me'))).toEqual([null, null, 'you', 'held', 'error', null]);
    const waits = [{ task: 7, state: 'doing' as const, acting: 'a2', for: 6 }];
    expect(all.map((activity) => markOf({ activity, waits }, 'me'))).toEqual([null, null, 'you', 'held', 'error', 'waits']);
  });

  it("is the viewer's turn only when a waited task is on them and not put off", () => {
    const mine = { task: 7, state: 'doing' as const, acting: 'me', for: 6 };
    expect(markOf({ activity: 'resting', waits: [mine] }, 'me')).toBe('you');
    expect(markOf({ activity: 'resting', waits: [{ ...mine, later: '2026-01-01T13:20:00Z' }] }, 'me')).toBe('waits');
    expect(markOf({ activity: 'resting', waits: [mine] }, 'other')).toBe('waits');
  });
});

describe('the asks a person card names', () => {
  it('are the waited tasks on the viewer, none put off, only while it asks them', () => {
    const mine = { task: 7, state: 'waiting' as const, acting: 'me', for: 7 };
    const tasks = [mine, { ...mine, task: 8, later: '2026-01-01T13:20:00Z' }, { ...mine, task: 9, acting: 'a2', state: 'doing' as const }];
    expect(asksOf({ activity: 'you' }, tasks, 'me').map((t) => t.task)).toEqual([7]);
    expect(asksOf({ activity: 'resting' }, tasks, 'me')).toEqual([]);
    expect(asksOf({ activity: 'you' }, null, 'me')).toEqual([]);
  });
});

describe('what hovering a person says', () => {
  it('names its work, or its state in a word', () => {
    expect(tipOf(person({ key: 'ui', activity: 'working', doing: 'Edit the sheet' }))).toBe('ui · Edit the sheet');
    expect(tipOf(person({ key: 'ui', activity: 'asleep' }))).toBe('ui · Asleep');
  });

  it('says the state and why of one that needs a look, each once', () => {
    expect(tipOf(person({ key: 'ui', activity: 'held', doing: 'Edit the sheet', why: 'Usage limit' }))).toBe(
      'ui · Paused · Edit the sheet · Usage limit',
    );
    expect(tipOf(person({ key: 'ui', activity: 'error' }))).toBe('ui · Stopped');
    expect(tipOf(person({ key: 'ui', activity: 'error', doing: null, why: 'Stopped' }))).toBe('ui · Stopped');
    expect(tipOf(person({ key: 'ui', activity: 'you', doing: 'Pick a name' }))).toBe('ui · Your turn · Pick a name');
  });
});

describe('a text cut short', () => {
  it('never cuts a letter of two code units in half', () => {
    expect(cutTo('😀😀😀😀', 3)).toBe('😀😀…');
  });

  it('counts letters for a bubble, the ellipsis among them', () => {
    expect(cutTo('  Run the tests  ', 40)).toBe('Run the tests');
    const long = cutTo('Read the import logs of the last three nightly runs', 40);
    // The space before the cut goes, so the ellipsis follows a letter.
    expect(long).toBe('Read the import logs of the last three…');
    expect([...cutTo('abcdefghij', 5)]).toHaveLength(5);
  });
});

describe("a person's card", () => {
  it('counts the tasks waiting behind the one it holds', () => {
    expect(waitingOf({ ...person({ key: 'a', activity: 'working' }), queue: 7, task: 12 })).toBe('6 tasks waiting');
    expect(waitingOf({ ...person({ key: 'a', activity: 'working' }), queue: 2, task: 12 })).toBe('1 task waiting');
    expect(waitingOf({ ...person({ key: 'a', activity: 'resting' }), queue: 3, task: null })).toBe('3 tasks waiting');
    expect(waitingOf({ ...person({ key: 'a', activity: 'working' }), queue: 1, task: 12 })).toBeNull();
    expect(waitingOf(person({ key: 'a', activity: 'asleep' }))).toBeNull();
  });

  it('says what it runs on and how full its context is, as far as known', () => {
    expect(kindOf({ ...person({ key: 'a', activity: 'working' }), model: 'sonnet', effort: 'high', ctx: 24.6 })).toBe(
      'sonnet · high · Context 25%',
    );
    expect(kindOf({ ...person({ key: 'a', activity: 'working' }), model: 'opus', effort: null, ctx: null })).toBe('opus');
    expect(kindOf({ ...person({ key: 'a', activity: 'working' }), ctx: 0 })).toBe('Context 0%');
    expect(kindOf(person({ key: 'a', activity: 'working' }))).toBeNull();
  });

  it('gives its tokens beside the percent when they are known', () => {
    expect(kindOf({ ...person({ key: 'a', activity: 'working' }), ctx: 48 }, 120_400)).toBe('Context 120k (48%)');
    expect(kindOf({ ...person({ key: 'a', activity: 'working' }), ctx: 96 }, 1_240_000)).toBe('Context 1.2M (96%)');
    expect(kindOf({ ...person({ key: 'a', activity: 'working' }), ctx: null }, 500)).toBeNull();
  });

  it('packs no bag for a fresh session or no reading, and a heavier one as the context fills', () => {
    expect([null, undefined, 0, 9.9].map(loadOf)).toEqual([0, 0, 0, 0]);
    expect([10, 39, 40, 69, 70, 100, 140].map(loadOf)).toEqual([1, 1, 2, 2, 3, 3, 3]);
  });
});

describe('the steps of a task', () => {
  it('are the count and the part done', () => {
    expect(stepsOf({ done: 3, total: 7 })).toEqual({ text: '3/7', part: 3 / 7 });
    expect(stepsOf({ done: 0, total: 4 })).toEqual({ text: '0/4', part: 0 });
  });

  it('are none without a count, and never over the whole', () => {
    expect(stepsOf(undefined)).toBeNull();
    expect(stepsOf(null)).toBeNull();
    expect(stepsOf({ done: 2, total: 0 })).toBeNull();
    expect(stepsOf({ done: 9, total: 4 })).toEqual({ text: '4/4', part: 1 });
    expect(stepsOf({ done: -1, total: 4 })).toEqual({ text: '0/4', part: 0 });
  });
});

describe('the papers on a desk', () => {
  const task = ({ id, to, state, title = `Task ${id}` }: { id: number; to: string; state: string; title?: string }) => ({
    id,
    to,
    state,
    title,
  });

  it("are the open tasks their agent owns, in the list's order", () => {
    const tasks = [
      task({ id: 9, to: 'a', state: 'queued' }),
      task({ id: 7, to: 'a', state: 'doing' }),
      task({ id: 3, to: 'a', state: 'queued' }),
      task({ id: 5, to: 'b', state: 'doing' }),
      task({ id: 2, to: 'a', state: 'draft' }),
    ];
    expect(queueOf(tasks, 'a').map((t) => t.id)).toEqual([9, 7, 3]);
    expect(queueOf(tasks, 'c')).toEqual([]);
  });
});

describe('what an agent says', () => {
  const at = '2026-12-04T10:00:00Z';
  const message = (id: number, from: string, to: string) => ({
    type: 'chat.line',
    agent: 'x',
    data: { message: { id, from, to, body: 'Done.', at } },
  });
  const comment = (kind: string, who = 'ui') => ({
    type: 'chat.line',
    agent: 'ui',
    data: { item: { id: 3, kind: 'task_comment', at, task_comment: { task: 5, comment: 9, kind, who, text: 'Pick A or B' } } },
  });

  it('is its message to the person viewing, or a task comment or turn put to them', () => {
    expect(saidOf(message(7, 'ui', 'p1'), 'p1')).toEqual({ id: 'm7', key: 'ui', text: 'Done.', at: Date.parse(at) });
    expect(saidOf(message(8, 'ui', 'human'), 'p1')?.id).toBe('m8');
    expect(saidOf(comment('turn'), 'p1')).toEqual({ id: 'c3', key: 'ui', text: 'Pick A or B', at: Date.parse(at) });
    expect(saidOf(comment('note'), 'p1')?.id).toBe('c3');
  });

  it('is nothing said among agents, by the person, or in the transcript', () => {
    expect(saidOf(message(7, 'ui', 'lander'), 'p1')).toBeNull();
    expect(saidOf(message(7, 'ui', 'p2'), 'p1')).toBeNull();
    expect(saidOf(message(7, 'p1', 'ui'), 'p1')).toBeNull();
    expect(saidOf(message(7, 'human', 'ui'), 'p1')).toBeNull();
    expect(saidOf(comment('turn', 'p1'), 'p1')).toBeNull();
    expect(saidOf(comment('answer'), 'p1')).toBeNull();
    expect(saidOf(comment('comment'), 'p1')).toBeNull();
    const item = (kind: string) => ({ type: 'chat.line', agent: 'ui', data: { item: { id: 3, kind, text: 'x', at } } });
    expect(saidOf(item('reply'), 'p1')).toBeNull();
    expect(saidOf(item('prompt'), 'p1')).toBeNull();
    expect(saidOf({ type: 'chat.working', agent: 'ui', data: {} }, 'p1')).toBeNull();
  });

  it('reads as plain words: the first line, mentions as names, no marks, cut short', () => {
    const refs = (t: string) => t.replaceAll('<@a8>', '@lander');
    const read = (text: string) => worded([{ key: 'a', text: spoken(text), at: 0 }], refs)[0].text;
    expect(read('\n  **Done**: `T5` for <@a8>\nmore')).toBe('Done: T5 for @lander');
    expect(read('- one item')).toBe('one item');
    expect(read('x'.repeat(80))).toHaveLength(POP_LETTERS);
  });
});

describe("an office's bubbles as time passes", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());
  const said = (id: string, key: string, text: string) => ({ id, key, text, at: 0 });

  it('shows what is said, once however often it arrives, and takes it away after its time', () => {
    let at = 0;
    const pops = popsOf(() => at);
    const told = vi.fn();
    pops.subscribe(told);
    pops.say(said('m1', 'a', 'Hello'));
    expect(pops.get()).toEqual([{ key: 'a', text: 'Hello', at: 0 }]);
    expect(told).toHaveBeenCalledTimes(1);
    at = 100;
    pops.say(said('m1', 'a', 'Hello'));
    expect(pops.get()).toHaveLength(1);
    expect(told).toHaveBeenCalledTimes(1);
    at = POP_MS;
    vi.advanceTimersByTime(POP_MS);
    expect(pops.get()).toEqual([]);
    expect(told).toHaveBeenCalledTimes(2);
  });

  it("puts one's newest words in place of its last, and pops nothing said long ago or with no words", () => {
    let at = 1000;
    const pops = popsOf(() => at);
    pops.say({ ...said('m1', 'a', 'One'), at: 1000 });
    pops.say({ ...said('m2', 'b', 'B'), at: 1000 });
    at = 2000;
    pops.say({ ...said('m3', 'a', 'Two'), at: 2000 });
    expect(pops.get().map((p) => [p.key, p.text])).toEqual([
      ['b', 'B'],
      ['a', 'Two'],
    ]);
    pops.say({ ...said('m4', 'c', 'Old'), at: 2000 - 60_000 });
    pops.say({ ...said('m5', 'c', '  \n '), at: 2000 });
    expect(pops.get().map((p) => p.key)).toEqual(['b', 'a']);
  });

  it('forgets everything when the office goes away', () => {
    const pops = popsOf(() => 0);
    pops.say(said('m1', 'a', 'Hello'));
    pops.stop();
    expect(pops.get()).toEqual([]);
    expect(vi.getTimerCount()).toBe(0);
  });
});
