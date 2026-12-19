import { afterEach, describe, expect, it } from 'vitest';
import { anyOpen, backTop, covered, pushLayer } from '#src/ui/layers.tsx';
import { MAC } from '#src/ui/keys.ts';

const key = (init: KeyboardEventInit) => document.dispatchEvent(new KeyboardEvent('keydown', { cancelable: true, ...init }));
const esc = () => key({ key: 'Escape' });
const cmdW = () => key({ key: 'w', code: 'KeyW', ...(MAC ? { metaKey: true } : { ctrlKey: true }) });

const pops: (() => void)[] = [];
const open = (name: string, closed: string[], more: { mustAnswer?: boolean; cover?: 'still' | 'drag' } = {}) => {
  const pop = pushLayer({
    ...more,
    close: () => {
      closed.push(name);
      pop();
    },
  });
  pops.push(pop);
};
afterEach(() => pops.splice(0).forEach((p) => p()));

describe('the closing stack', () => {
  it('closes the newest entry first, one per press', () => {
    const closed: string[] = [];
    open('viewer', closed);
    open('note', closed);
    esc();
    expect(closed).toEqual(['note']);
    esc();
    expect(closed).toEqual(['note', 'viewer']);
    esc();
    expect(closed).toEqual(['note', 'viewer']);
  });

  it('closes the image viewer over a tab on Cmd-W, and a modal over it first', () => {
    const closed: string[] = [];
    open('viewer', closed, { cover: 'still' });
    open('modal', closed, { cover: 'still' });
    cmdW();
    expect(closed).toEqual(['modal']);
    cmdW();
    expect(closed).toEqual(['modal', 'viewer']);
  });

  it('closes nothing behind an entry that must be answered', () => {
    const closed: string[] = [];
    open('viewer', closed);
    open('must', closed, { mustAnswer: true, cover: 'still' });
    esc();
    cmdW();
    expect(backTop()).toBe(true);
    expect(closed).toEqual([]);
    expect(covered()).toBe(true);
  });

  it('lets a cover with nothing to close through, and marks the body under the top cover', () => {
    const closed: string[] = [];
    pops.push(pushLayer({ cover: 'drag' }));
    expect(anyOpen()).toBe(false);
    expect(covered()).toBe(false);
    expect(document.body.dataset.layer).toBe('drag');
    open('settings', closed, { cover: 'still' });
    expect(document.body.dataset.layer).toBe('still');
    esc();
    expect(closed).toEqual(['settings']);
    expect(document.body.dataset.layer).toBe('drag');
  });

  it('lets Cmd-W pass an entry that closes on Esc only', () => {
    const closed: string[] = [];
    open('viewer', closed);
    pops.push(pushLayer({ escOnly: true, close: () => closed.push('near') }));
    cmdW();
    expect(closed).toEqual(['viewer']);
    esc();
    expect(closed).toEqual(['viewer', 'near']);
  });

  it('leaves Esc to a focused field when the entry has no element', () => {
    const closed: string[] = [];
    open('card', closed);
    const input = document.body.appendChild(document.createElement('input'));
    input.addEventListener('keydown', (e) => e.preventDefault());
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    expect(closed).toEqual([]);
    input.remove();
  });
});
