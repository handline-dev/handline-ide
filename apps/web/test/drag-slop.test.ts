import { describe, expect, it, vi } from 'vitest';
import { DRAG_SLOP, installDragSlop, pastSlop } from '#src/ui/dragSlop.ts';

installDragSlop();

function setup() {
  const el = document.body.appendChild(document.createElement('div'));
  const click = vi.fn((e: MouseEvent) => e.metaKey);
  el.addEventListener('click', click);
  const drop = vi.fn();
  const fire = (type: string, x: number, init: object = {}) => {
    const e = Object.assign(new Event(type, { bubbles: true, cancelable: true }), { clientX: x, clientY: 5, button: 0 }, init);
    el.dispatchEvent(e);
    if (type === 'drop' && !e.defaultPrevented) drop();
  };
  return { fire, click, drop };
}

describe('drag slop', () => {
  it('is a drag only from DRAG_SLOP px', () => {
    expect(pastSlop({ x: 0, y: 0 }, { x: DRAG_SLOP - 1, y: 0 })).toBe(false);
    expect(pastSlop({ x: 0, y: 0 }, { x: DRAG_SLOP, y: 0 })).toBe(true);
  });

  it('turns a drag ended within the slop into a click with its keys, and keeps its drop from targets', () => {
    const { fire, click, drop } = setup();
    fire('pointerdown', 0, { metaKey: true });
    fire('dragstart', 0);
    fire('dragover', 5);
    fire('drop', 5);
    fire('dragend', 5);
    expect(drop).not.toHaveBeenCalled();
    expect(click).toHaveBeenCalledOnce();
    expect(click.mock.results[0].value).toBe(true);
  });

  it('leaves a real drag alone', () => {
    const { fire, click, drop } = setup();
    fire('pointerdown', 0);
    fire('dragstart', 0);
    fire('dragover', 40);
    fire('drop', 40);
    fire('dragend', 40);
    expect(drop).toHaveBeenCalledOnce();
    expect(click).not.toHaveBeenCalled();
  });
});

describe('drag slop, other drags', () => {
  it('leaves a drop from outside the app alone after a plain click', () => {
    const { fire, click, drop } = setup();
    fire('pointerdown', 0);
    fire('pointerup', 0);
    fire('dragover', 2);
    fire('drop', 2);
    expect(drop).toHaveBeenCalledOnce();
    expect(click).not.toHaveBeenCalled();
  });

  it('does not click for a drag that left the window', () => {
    const { fire, click } = setup();
    fire('pointerdown', 0);
    fire('dragstart', 0);
    fire('dragover', 3);
    fire('dragend', -200);
    expect(click).not.toHaveBeenCalled();
  });
});
