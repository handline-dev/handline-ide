import { describe, expect, it } from 'vitest';
import { centreSquare, isImageIcon } from '#src/workspace/iconImage.ts';

describe('workspace icon image', () => {
  it('crops the centre square', () => {
    expect(centreSquare(300, 100)).toEqual({ x: 100, y: 0, side: 100 });
    expect(centreSquare(101, 200)).toEqual({ x: 0, y: 49, side: 101 });
    expect(centreSquare(64, 64)).toEqual({ x: 0, y: 0, side: 64 });
  });
  it('tells an image from an icon name', () => {
    expect(isImageIcon('data:image/png;base64,AA==')).toBe(true);
    expect(isImageIcon('rocket')).toBe(false);
    expect(isImageIcon(undefined)).toBe(false);
  });
});
