import { describe, expect, it } from 'vitest';
import { buttonsBeside, dragPoint, keepLook, pointOf, WHOLE } from '#src/browser/frameFit.ts';

const frame = { width: 400, height: 800 };
const box = { width: 400, height: 600 };

describe('a page in its box', () => {
  it('maps a press to the page when the frame fits whole', () => {
    // fit 0.75: the frame is 300 wide, centred (50 in), and fills the height
    expect(pointOf({ px: 200, py: 300 }, { look: WHOLE, frame, box })).toEqual({ x: 200, y: 400 });
    expect(pointOf({ px: 10, py: 300 }, { look: WHOLE, frame, box })).toBeNull();
  });
  it('maps a press through a zoom and a move', () => {
    const look = keepLook({ zoom: 2, x: 0, y: 0 }, frame, box);
    expect(pointOf({ px: 200, py: 300 }, { look, frame, box })).toEqual({ x: 200, y: 400 });
  });
  it('keeps the zoom between whole and the most, and the picture over the box', () => {
    expect(keepLook({ zoom: 0.5, x: 90, y: 90 }, frame, box)).toEqual(WHOLE);
    expect(keepLook({ zoom: 9, x: 0, y: 0 }, frame, box).zoom).toBe(4);
    const look = keepLook({ zoom: 2, x: 999, y: 999 }, frame, box);
    expect(look.x).toBe(100);
    expect(look.y).toBe(300);
  });
  it('holds a dragging finger at the edge of the frame it left', () => {
    expect(dragPoint({ px: 200, py: 300 }, { look: WHOLE, frame, box })).toEqual({ x: 200, y: 400 });
    expect(dragPoint({ px: 0, py: 700 }, { look: WHOLE, frame, box })).toEqual({ x: 0, y: 800 });
  });
  it('puts the buttons beside a tall device and under a wide one', () => {
    expect(buttonsBeside({ width: 393, height: 852 }, { width: 393, height: 620 })).toBe(true);
    expect(buttonsBeside({ width: 852, height: 393 }, { width: 393, height: 620 })).toBe(false);
  });
});
