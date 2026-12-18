import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';

// The daemon's changes: each office.change and office.undo is a change of its own, numbered in turn; an undo names the change it takes back.
let next = 10;
const undos: number[] = [];
// Set, an undo is answered only when the test lets it go.
let hold: Promise<void> | null = null;
vi.mock('@handline/app-data', () => ({
  useOfficeChange: () => () => Promise.resolve({ change: next++, placed: [] }),
  useOfficeUndo: () => ({
    isPending: false,
    mutateAsync: async ({ change }: { change: number }) => {
      undos.push(change);
      if (hold) await hold;
      return { version: 1, change: next++ };
    },
  }),
  useWrite: () => ({ mutateAsync: () => Promise.resolve({}) }),
  classify: (e: unknown) => e,
  isRefused: () => false,
  sentence: String,
}));
vi.mock('#src/ui/toast.tsx', () => ({ toast: vi.fn() }));
import { pannedTo } from '#src/town/arrangePan.ts';
import { useArrange, type Arranging } from '#src/town/useArrange.ts';

const HELD = { version: 1, layout: { pieces: [{ id: 'p1', kind: 'plant' }], next: 1 } } as never;
let root: Root;
afterEach(() => act(() => root.unmount()));

async function arranging() {
  const got: { a: Arranging | null } = { a: null };
  function Probe() {
    got.a = useArrange({ workspace: 'w1', held: HELD });
    return null;
  }
  root = createRoot(document.createElement('div'));
  await act(async () => root.render(<Probe />));
  return got;
}
const settle = () => act(async () => new Promise((r) => setTimeout(r, 0)));

describe('arranging an office: Undo and Redo', () => {
  it('redoes what Undo took back by undoing that undo, and a new change ends what is left to redo', async () => {
    const got = await arranging();
    await act(async () => void got.a!.nudge('p1', [1, 0], { held: false }));
    await settle();
    expect([got.a!.canUndo, got.a!.canRedo]).toEqual([true, false]);
    const made = next - 1;
    act(() => got.a!.undo());
    await settle();
    expect(undos).toEqual([made]);
    expect([got.a!.canUndo, got.a!.canRedo]).toEqual([false, true]);
    const undo = next - 1;
    act(() => got.a!.redo());
    await settle();
    expect(undos).toEqual([made, undo]);
    expect([got.a!.canUndo, got.a!.canRedo]).toEqual([true, false]);
    act(() => got.a!.undo());
    await settle();
    expect(got.a!.canRedo).toBe(true);
    await act(async () => void got.a!.nudge('p1', [0, 1], { held: false }));
    await settle();
    expect(got.a!.canRedo).toBe(false);
  });
});

describe('arranging an office: an undo answered late', () => {
  const later = () => {
    let go = () => {};
    hold = new Promise<void>((r) => (go = r));
    return () => {
      hold = null;
      go();
    };
  };
  it('keeps a change made while it was on its way, and leaves nothing to redo past that change', async () => {
    const got = await arranging();
    await act(async () => void got.a!.nudge('p1', [1, 0], { held: false }));
    await settle();
    const letGo = later();
    act(() => got.a!.undo());
    await settle();
    await act(async () => void got.a!.nudge('p1', [0, 1], { held: false }));
    await settle();
    letGo();
    await settle();
    expect([got.a!.canUndo, got.a!.canRedo]).toEqual([true, false]);
  });
  it('is not kept once arranging ended', async () => {
    const got = await arranging();
    await act(async () => void got.a!.nudge('p1', [1, 0], { held: false }));
    await settle();
    const letGo = later();
    act(() => got.a!.undo());
    await settle();
    act(() => got.a!.forget());
    letGo();
    await settle();
    expect([got.a!.canUndo, got.a!.canRedo]).toEqual([false, false]);
  });
});

describe('panning an office being arranged', () => {
  const ground = {
    toPixel: (x: number, _y: number, z: number): [number, number] => [x * 10, z * 10],
    toFloor: (x: number, y: number): [number, number] => [x / 10, y / 10],
  };
  it('moves the held floor point against the drag, in picture pixels, and keeps it on the floor', () => {
    expect(pannedTo({ ground, hold: [5, 5], by: [20, -40], scale: 2, size: [10, 10] })).toEqual([4, 7]);
    expect(pannedTo({ ground, hold: [1, 9], by: [400, -400], scale: 1, size: [10, 10] })).toEqual([0, 10]);
  });
});
