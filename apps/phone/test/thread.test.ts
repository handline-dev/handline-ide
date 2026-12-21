import type { TaskDetail } from '@handline/client';
import { describe, expect, it } from 'vitest';
import { askedOf, namesIn, threadOf } from '#src/task/thread.ts';

const at = (minute: number) => `2026-01-01T00:${String(minute).padStart(2, '0')}:00.000Z`;
const say = (id: number, author: string, text: string) => ({ id, task: 1, author, at: at(id), text });
const event = (minute: number, kind: string, more: object) => ({ at: at(minute), kind, text: '', comment: null, edited_at: null, ...more });
const task = (more: object) =>
  ({
    id: 1,
    from: 'lead',
    to: 'ui',
    acting: 'ui',
    state: 'doing',
    created: at(0),
    body: 'Build it',
    comments: [],
    timeline: [],
    turns: [],
    review: null,
    requests: [],
    ...more,
  }) as unknown as TaskDetail;
const read = { me: 'human', nameOf: (key: string) => key };
const said = (items: { line: string; note: string; verdict?: { ok: boolean } }[]) =>
  items.map((i) => [i.line || i.note, ...(i.verdict ? [i.verdict.ok] : [])]);

const review = { ready: true, land_by: 'lander', comment: 5, at: at(5), redo: 0, ok: false };
const push = event(5, 'turn', { who: 'ui → human', turn: 'push', comment: 5 });
const comments = [say(3, 'ui', 'Half way'), say(5, 'ui', 'Done'), say(6, 'human', 'Why blue?'), say(7, 'ui', 'It is a link')];
const ready = {
  comments,
  timeline: [push],
  review,
  acting: 'human',
  turns: [{ agent: 'human', by: 'ui', ask: 'Done', comment: 5, since: at(5) }],
};

describe('a task as its screen lays it out', () => {
  it('puts the result on top, what came before under Earlier, and the talk since below', () => {
    const { asked, earlier, since } = threadOf(task(ready), read);
    expect(asked?.words).toBe('Done');
    expect(earlier[0].note).toBe('Build it');
    expect(said(earlier)).toEqual([['lead gave it to ui'], ['Half way']]);
    expect(said(since)).toEqual([['Why blue?'], ['It is a link']]);
  });
  it('shows an approval from its press, and the same once the task has it', () => {
    const pending = { ok: true, said: '', at: at(9) };
    expect(said(threadOf(task(ready), { ...read, pending }).since).at(-1)).toEqual(['', true]);
    const timeline = [
      push,
      event(9, 'turn', { who: 'human → ui', turn: 'pop' }),
      event(9, 'handoff', { who: 'ui → lander', text: 'Approved (you).' }),
    ];
    const after = threadOf(
      task({ ...ready, timeline, turns: [], acting: 'lander', to: 'lander', review: { ...review, ready: false, ok: true } }),
      read,
    );
    expect(after.asked?.words).toBe('Done');
    expect(said(after.since)).toEqual([['Why blue?'], ['It is a link'], ['', true], ['ui handed it to lander']]);
    expect(said(after.earlier)[0]).toEqual(['lead gave it to ui']);
  });
  it('shows what a task was sent back with as the answer', () => {
    const back = { ...ready, comments: [...comments, say(9, 'human', 'Smaller')], turns: [], acting: 'ui' };
    const timeline = [push, event(9, 'turn', { who: 'human → ui', turn: 'pop' })];
    const { since } = threadOf(task({ ...back, timeline, review: { ...review, ready: false, redo: 1 } }), read);
    expect(said(since).at(-1)).toEqual(['Smaller', false]);
  });
  it('keeps the last question answered on top', () => {
    const talk = [{ ...say(2, 'ui', 'Which one?'), to: 'human' }, say(4, 'human', 'The first')];
    expect(askedOf(task({ comments: talk }), 'human')?.words).toBe('Which one?');
    expect(askedOf(task({ comments: talk.slice(0, 1) }), 'human')).toBeNull();
  });
  it('keeps the result on top when a comment that names him came after it', () => {
    const talk = [...comments.slice(0, 3), { ...say(7, 'ui', 'It is a link'), to: 'human' }, say(9, 'human', 'Smaller')];
    const timeline = [push, event(9, 'turn', { who: 'human → ui', turn: 'pop' })];
    const back = task({ ...ready, comments: talk, turns: [], acting: 'ui', timeline, review: { ...review, ready: false, redo: 1 } });
    expect(askedOf(back, 'human')?.words).toBe('Done');
  });
  it('keeps the question as it was asked last', () => {
    const talk = [say(3, 'ui', 'Old?'), say(5, 'ui', 'New?'), say(7, 'human', 'B')];
    const timeline = [
      event(3, 'turn', { who: 'ui → human', turn: 'push', comment: 3 }),
      event(7, 'turn', { who: 'human → ui', turn: 'pop' }),
    ];
    expect(askedOf(task({ comments: talk, timeline, decided: { at: at(7), ask: 'New?', answer: 'B' } }), 'human')?.words).toBe('New?');
  });
  it('never folds away a command that waits', () => {
    const talk = [{ ...say(6, 'ui', 'For your news'), to: 'human' }, say(7, 'human', 'ok')];
    const proposal = { id: 9, state: 'open' };
    const turns = [{ agent: 'human', by: 'ui', ask: '', comment: null, since: at(5), on_pass: 'run', evidence: '9' }];
    const { run, since } = threadOf(
      task({ comments: talk, timeline: [event(5, 'run', { who: 'ui', proposal })], turns, acting: 'human' }),
      read,
    );
    expect(run).toBeDefined();
    expect(since).toContain(run);
  });
  it('takes no other comment for the words of an approval', () => {
    const timeline = [push, event(9, 'turn', { who: 'human → ui', turn: 'pop' })];
    const talk = [...comments, { ...say(9, 'human', 'Why blue?'), at: at(9) }];
    const decided = { at: at(9), ask: 'Done', answer: '', verdict: 'approved' };
    const { since } = threadOf(
      task({ ...ready, comments: talk, turns: [], timeline, decided, review: { ...review, ready: false, ok: true } }),
      read,
    );
    expect(said(since).slice(-2)).toEqual([['Why blue?'], ['', true]]);
  });
  it('asks nothing when it never did', () => {
    const { asked, since } = threadOf(task({ comments: [say(3, 'ui', 'Half way')] }), read);
    expect(asked).toBeNull();
    expect(said(since)).toEqual([['lead gave it to ui'], ['Half way']]);
  });
});

describe('the names in an event line', () => {
  it('cuts out whole names only', () => {
    const cut = namesIn('core.ui gave it to core', ['core.ui', 'core']);
    expect(cut.filter((x) => x.name).map((x) => x.text)).toEqual(['core.ui', 'core']);
    expect(cut.map((x) => x.text).join('')).toBe('core.ui gave it to core');
  });
});
