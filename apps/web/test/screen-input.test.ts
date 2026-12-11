import { describe, expect, it } from 'vitest';
import { clampView, FITTED, fitOf, keyOf, mouseOf, toFrame, viewFit, zoomAt } from '#src/tools/screenInput.ts';

const KEY = { altKey: false, ctrlKey: false, metaKey: false, shiftKey: false };

describe('screen input', () => {
  it('fits the frame whole and centred in the pane', () => {
    expect(fitOf({ w: 1000, h: 500, bw: 500, bh: 500 })).toEqual({ scale: 0.5, left: 0, top: 125 });
  });
  it('maps a point in the pane to the frame, and none outside it', () => {
    const fit = fitOf({ w: 1000, h: 500, bw: 500, bh: 500 });
    expect(toFrame({ px: 250, py: 250, w: 1000, h: 500, fit })).toEqual({ x: 500, y: 250 });
    expect(toFrame({ px: 250, py: 10, w: 1000, h: 500, fit })).toBeNull();
  });
  it('zooms toward the pointer: the point under it stays, and a press lands on what is drawn there', () => {
    const sizes = { w: 1000, h: 500, bw: 500, bh: 500 };
    const fit = fitOf(sizes);
    const at = { px: 400, py: 200 };
    const before = toFrame({ ...at, w: 1000, h: 500, fit });
    const view = clampView(zoomAt(FITTED, 4, { x: 150, y: -50 }), fit, sizes);
    expect(toFrame({ ...at, w: 1000, h: 500, fit: viewFit(view, fit, sizes) })).toEqual(before);
    expect(toFrame({ px: 450, py: 200, w: 1000, h: 500, fit: viewFit(view, fit, sizes) })).toEqual({ x: before!.x + 25, y: before!.y });
  });
  it('pans a zoomed frame no further than its edge, and centres a side it does not fill', () => {
    const sizes = { w: 1000, h: 500, bw: 500, bh: 500 };
    expect(clampView({ z: 1.5, x: 999, y: 999 }, fitOf(sizes), sizes)).toEqual({ z: 1.5, x: 125, y: 0 });
    expect(clampView({ z: 1, x: -40, y: 40 }, fitOf(sizes), sizes)).toEqual(FITTED);
  });
  it('sends a press with its button and count, a move without', () => {
    expect(mouseOf('down', { x: 1, y: 2 }, { button: 2, detail: 2 })).toEqual({
      kind: 'mouse',
      action: 'down',
      x: 1,
      y: 2,
      button: 'right',
      clicks: 2,
    });
    expect(mouseOf('move', { x: 1, y: 2 }, { button: 0, detail: 0 })).toEqual({ kind: 'mouse', action: 'move', x: 1, y: 2 });
  });
  it('types a printable key and Enter, not a shortcut', () => {
    expect(keyOf('down', { ...KEY, key: 'a', code: 'KeyA' }).text).toBe('a');
    expect(keyOf('down', { ...KEY, key: 'Enter', code: 'Enter' }).text).toBe('\r');
    expect(keyOf('down', { ...KEY, metaKey: true, key: 'c', code: 'KeyC' })).toEqual({
      kind: 'key',
      action: 'down',
      key: 'c',
      code: 'KeyC',
      modifiers: 4,
    });
    expect(keyOf('up', { ...KEY, key: 'a', code: 'KeyA' }).text).toBeUndefined();
  });
});
