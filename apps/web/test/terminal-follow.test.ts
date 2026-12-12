import { describe, expect, it } from 'vitest';
import { cursorShift } from '#src/terminal/core.ts';

describe('a follower pane shorter than its host grid', () => {
  it('moves down so the cursor row is the last seen: output at the top of a tall grid shows', () => {
    // 50 rows of 10 px in a 160 px card, the cursor on row 3: the box shows rows 0-15.
    expect(cursorShift({ row: 3, rows: 50, screen: 500, box: 160 })).toBe(340);
  });
  it('keeps the bottom when the cursor is there, and never moves a screen that fits', () => {
    expect(cursorShift({ row: 49, rows: 50, screen: 500, box: 160 })).toBe(0);
    expect(cursorShift({ row: 30, rows: 50, screen: 500, box: 160 })).toBe(190);
    expect(cursorShift({ row: 0, rows: 10, screen: 100, box: 160 })).toBe(0);
  });
});
