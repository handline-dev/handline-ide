import { describe, expect, it } from 'vitest';
import { dressOf, swapSkin } from '#src/town/dress.ts';

describe("an agent's person", () => {
  it("wears its own head and clothes up to the thirteenth look, then one head in another one's clothes, round again past the last", () => {
    expect(dressOf(4)).toEqual({ head: 4, clothes: 4 });
    expect(dressOf(13)).toEqual({ head: 0, clothes: 5 });
    expect(dressOf(24)).toEqual({ head: 2, clothes: 1 });
    expect(dressOf(25)).toEqual(dressOf(0));
    expect(dressOf(-1)).toEqual(dressOf(24));
  });

  it('swaps only the base skin colours, leaving clear pixels and other colours as they are', () => {
    const px = new Uint8ClampedArray([0xfc, 0xe9, 0xd8, 255, 0xfc, 0xe9, 0xd8, 0, 1, 2, 3, 255]);
    swapSkin(px, { '#fce9d8': '#aa7c5d' });
    expect([...px]).toEqual([0xaa, 0x7c, 0x5d, 255, 0xfc, 0xe9, 0xd8, 0, 1, 2, 3, 255]);
  });
});
