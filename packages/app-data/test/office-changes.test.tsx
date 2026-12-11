import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { keyOf, makeQueryClient, useOfficeChange, useOfficeChanges, useOfficeUndo } from '#src/index.ts';
import { DAEMON as D, mount, openStore, probe, refuse, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const right = { op: 'move' as const, piece: 'p1', by: [1, 0] };
const key = keyOf(D, 'office.get', { workspace: 'w1' });

/** An office at version 5 whose daemon answers a change or an undo only when told: each `answer` settles the oldest one waiting. */
async function office() {
  const waiting: { yes: (v: unknown) => void; no: (e: unknown) => void }[] = [];
  const client = stubClient(() => new Promise((yes, no) => waiting.push({ yes, no })));
  const qc = makeQueryClient();
  qc.setQueryData(key, { version: 5 });
  const p = probe(() => ({ change: useOfficeChange('w1'), undo: useOfficeUndo('w1'), made: useOfficeChanges('w1', 5) }));
  await mount(openStore(client), p.node, qc);
  const took = (version: number) => ({ version, change: version, placed: [] });
  return {
    get: p.get,
    press: (ops = [right]) =>
      act(
        async () =>
          void p
            .get()
            .change(ops)
            .catch(() => {}),
      ),
    undo: (change: number) => act(async () => void p.get().undo.mutateAsync({ workspace: 'w1', change })),
    answer: (version: number) => act(async () => waiting.shift()!.yes(took(version))),
    refuse: () => act(async () => waiting.shift()!.no(refuse())),
    sent: () => client.calls.map((c) => c.params.base),
    until: (n: number) => until(() => client.calls.length === n, `${n} calls`),
  };
}

describe('changing an office', () => {
  it('sends changes one after another, each on the version the one before it answered with, the same one pressed again too', async () => {
    const o = await office();
    await o.press();
    await o.press();
    await o.press();
    expect(o.sent()).toEqual([5]);
    await o.answer(6);
    await o.until(2);
    // Another's change came between: the next goes on the version that left.
    await o.answer(9);
    await o.until(3);
    expect(o.sent()).toEqual([5, 6, 9]);
  });

  it('goes on from a refused change on the version the office still has', async () => {
    const o = await office();
    await o.press();
    await o.press();
    await o.refuse();
    await o.until(2);
    expect(o.sent()).toEqual([5, 5]);
  });

  it('sends the same change again after a refusal, not joined to one still on its way', async () => {
    const o = await office();
    await o.press();
    await o.press();
    await o.refuse();
    await o.until(2);
    await o.press();
    await o.answer(6);
    await o.until(3);
    expect(o.sent()).toEqual([5, 5, 6]);
  });

  it('makes a change after an undo on the version the undo answered with', async () => {
    const o = await office();
    await o.undo(3);
    await o.press();
    await o.answer(6);
    await o.until(2);
    expect(o.sent()).toEqual([undefined, 6]);
  });

  it('tells of each change from its press till the office read holds it, a refused one no more', async () => {
    const o = await office();
    await o.press();
    await o.press([{ ...right, piece: 'p2' }]);
    const made = () => o.get().made.map((m) => [m.ops[0]?.piece, m.version]);
    expect(made()).toEqual([
      ['p1', 6],
      ['p2', 7],
    ]);
    await o.refuse();
    expect(made()).toEqual([['p2', 7]]);
    await o.until(2);
    await o.answer(5);
    expect(made()).toEqual([]);
  });
});
