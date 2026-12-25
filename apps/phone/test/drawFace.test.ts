import { readFileSync } from 'node:fs';
import { decode } from 'fast-png';
import { describe, expect, it } from 'vitest';
import { coloursOf, PEOPLE } from '@handline/app-core/look';
import { drawFace, drawOwnFace, headName, type Pixels } from '#src/ui/drawFace.ts';

// The Mac app's own pictures, which the build copies here.
const picture = (name: string) =>
  decode(readFileSync(`${import.meta.dirname}/../../web/public/town/agents/${name}.png`)) as unknown as Pixels;
const coloursIn = (p: Pixels) => {
  const out = new Set<number>();
  for (let i = 0; i < p.data.length; i += 4) if (p.data[i + 3]) out.add((p.data[i] << 16) | (p.data[i + 1] << 8) | p.data[i + 2]);
  return out;
};

describe('a face', () => {
  const body = picture('body/walk-front');
  it('is a square with a whole head for every person, in four bytes a pixel', () => {
    for (const look of PEOPLE) {
      const heads = picture(`heads/${headName(look)}`);
      expect(heads.data).toHaveLength(heads.width * heads.height * 4);
      const face = drawFace(look, { body, heads });
      expect(face.width).toBe(face.height);
      expect(face.data).toHaveLength(face.width * face.height * 4);
      const drawn = coloursIn(face);
      expect(drawn.size).toBeGreaterThan(5);
      const recoloured = new Set(coloursOf(look).map(([from, to]) => (from === to ? -1 : from)));
      const head = coloursIn(heads);
      // a body colour the look changes is left only where the head has it too
      expect([...drawn].filter((c) => recoloured.has(c) && !head.has(c) && !coloursOf(look).some(([, to]) => to === c))).toEqual([]);
    }
  });
  it('keeps each pixel square: every one is drawn as a block of one colour', () => {
    const look = PEOPLE[0];
    const face = drawFace(look, { body, heads: picture(`heads/${headName(look)}`) });
    const at = (x: number, y: number) => [...face.data.subarray((y * face.width + x) * 4, (y * face.width + x) * 4 + 4)];
    const mid = Math.floor(face.width / 2);
    const runs = new Set<number>();
    let run = 1;
    for (let x = 1; x < face.width; x++) {
      if (String(at(x, mid)) === String(at(x - 1, mid))) run++;
      else {
        runs.add(run % 6);
        run = 1;
      }
    }
    runs.delete(3); // half a pixel at the left, where the head's middle is between two
    expect([...runs]).toEqual([0]);
  });
});

describe("a person's own figure", () => {
  it('is a square face, and its jacket takes the look colours', () => {
    const sheet = decode(readFileSync(`${import.meta.dirname}/../../web/public/town/founder.png`)) as unknown as Pixels;
    const face = drawOwnFace({ head: 'own', top: 'navy', bottom: 'charcoal' }, sheet);
    expect(face.width).toBe(face.height);
    expect(coloursIn(face).size).toBeGreaterThan(5);
    const red = drawOwnFace({ head: 'own', top: 'red', bottom: 'charcoal' }, sheet);
    expect(Buffer.compare(Buffer.from(red.data), Buffer.from(face.data))).not.toBe(0);
  });
});
