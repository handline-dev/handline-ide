import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { focusPane } from '#src/layout/landFocus.ts';

const pane = () => {
  const el = document.createElement('section');
  el.dataset.pane = 'p2';
  el.tabIndex = -1;
  document.body.append(el);
  return el;
};
const frame = () => new Promise((r) => requestAnimationFrame(() => r(null)));
const tick = () => new Promise((r) => setTimeout(r, 0));

beforeEach(() => vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => setTimeout(() => f(0), 0)));
afterEach(() => {
  document.body.replaceChildren();
  vi.unstubAllGlobals();
});

describe('focusPane', () => {
  it('focuses the input of a pane whose body was drawn', async () => {
    const el = pane();
    el.append(document.createElement('textarea'));
    focusPane('p2');
    await frame();
    expect(document.activeElement).toBe(el.querySelector('textarea'));
  });

  it('holds the keys on a pane whose body is still loading, and gives them to its input once it mounts', async () => {
    const el = pane();
    focusPane('p2');
    await frame();
    expect(document.activeElement).toBe(el);
    el.append(document.createElement('textarea'));
    await tick();
    expect(document.activeElement).toBe(el.querySelector('textarea'));
  });

  it('leaves a late input alone once the person put the keys elsewhere', async () => {
    const el = pane();
    const other = document.body.appendChild(document.createElement('input'));
    focusPane('p2');
    await frame();
    other.focus();
    el.append(document.createElement('textarea'));
    await tick();
    expect(document.activeElement).toBe(other);
  });
});
