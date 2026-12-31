import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Methods, Node } from '@handline/client';
import { choicesOf } from '#src/task-place.ts';

const nodes = [
  { id: 'mini', name: 'Mac mini', online: true, person: 'p2' },
  { id: 'book', name: "Ben's MacBook", online: true, person: 'p1' },
  { id: 'air', name: "Ben's Air", online: false, person: 'p1' },
] as Node[];
type Places = Methods['task.places']['result'];
const places = (over: Partial<Places> = {}): Places => ({
  can_move: true,
  wait_reason: null,
  shared: 'mini',
  chosen: false,
  automatic: 'mini',
  edits_may_stay: false,
  places: [
    { node: 'mini', shared: true, logged_in: true, unavailable_reason: null },
    { node: 'book', shared: false, logged_in: true, unavailable_reason: null },
    { node: 'air', shared: false, logged_in: true, unavailable_reason: null },
  ],
  ...over,
});
const takeOverChoices = (o: { from: string; asks: Places[]; nodes: Node[]; me: string }) => {
  const { shared, own } = choicesOf({ ...o, at: o.from, leaving: true });
  return [...shared, ...own];
};
const choices = (...all: Places[]) => choicesOn(nodes, ...all);
const choicesOn = (nodes: Node[], ...all: Places[]) =>
  takeOverChoices({ from: 'air', asks: all, nodes, me: 'p1' }).map((c) => [c.to, c.shared, c.leastBusy, c.loginMissing]);

test('Automatic comes first, then each shared one and the own Mac, never the one they leave', () => {
  const back = nodes.map((n) => ({ ...n, online: true }));
  assert.deepEqual(
    choicesOn(back, places()).map(([to]) => to),
    ['automatic', 'mini', 'book'],
  );
  assert.deepEqual(choices(places()), [
    ['automatic', false, 'Mac mini', false],
    ['mini', true, null, false],
    ['book', false, null, false],
  ]);
});

test('several tasks are offered only what takes all of them, with the login any of them misses', () => {
  const book = [{ node: 'book', shared: false, logged_in: false, unavailable_reason: null }];
  assert.deepEqual(choices(places(), places({ automatic: null, places: book })), [['book', false, null, true]]);
});

test('several tasks are refused a device that refuses any of them, with the first reason', () => {
  const rows = (why: string | null) => [{ node: 'book', shared: false, logged_in: true, unavailable_reason: why }];
  const asks = [places({ places: rows(null) }), places({ places: rows('First') }), places({ places: rows('Second') })];
  assert.deepEqual(
    takeOverChoices({ from: 'air', asks, nodes, me: 'p1' })
      .filter((c) => c.to === 'book')
      .map((c) => c.unavailable),
    ['First'],
  );
});
