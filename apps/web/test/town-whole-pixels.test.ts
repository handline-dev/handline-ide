import { describe, expect, it } from 'vitest';
import { wholePixels } from '#src/town/gl.ts';

describe('a scale of whole screen pixels', () => {
  it('takes the nearest whole number of screen pixels to a picture pixel', () => {
    expect(wholePixels(1.79, 2, 'nearest')).toBe(2);
    expect(wholePixels(1.7, 2, 'nearest')).toBe(1.5);
    expect(wholePixels(1.79, 1.5, 'nearest') * 1.5).toBe(3);
  });

  it('stays within the scale that must fit', () => {
    expect(wholePixels(1.99, 2, 'within')).toBe(1.5);
    expect(wholePixels(2, 2, 'within')).toBe(2);
  });

  it('never goes under one screen pixel, nor over a fit that is', () => {
    expect(wholePixels(0.1, 2, 'nearest')).toBe(0.5);
    expect(wholePixels(0.4, 2, 'within')).toBe(0.4);
  });
});
