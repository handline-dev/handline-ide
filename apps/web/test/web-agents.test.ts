import { describe, expect, it } from 'vitest';
import { EMPTY, GUARD_MS, guardFocus, hiding, onNotice, openFor, type WebAgents } from '#src/tools/webAgents.ts';

const run = (s: WebAgents, ...ns: Parameters<typeof onNotice>[1][]) => ns.reduce((x, n) => onNotice(x, n, 100), s);

describe('web tabs an agent uses', () => {
  it('opens the tab asked for once, by its address, and closes the one let go of', () => {
    const s = run(EMPTY, { kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://a/' });
    expect(openFor(s, 'http://a/')?.open).toBe('o1');
    expect(openFor(s, 'http://b/')).toBeNull();
    const c = run(s, { kind: 'webtab_user', tab: 't', agent: 'bob' }, { kind: 'webtab_close', tab: 't' });
    expect(c.closing).toEqual(['t']);
    expect(c.tabs.t).toBeUndefined();
  });

  it('pauses on the person’s press until the user changes', () => {
    const held = run(EMPTY, { kind: 'webtab_user', tab: 't', agent: 'bob' }, { kind: 'webtab_held', tab: 't' });
    expect(held.tabs.t).toMatchObject({ agent: 'bob', held: true });
    // The same user again keeps the pause; another or none ends it.
    expect(run(held, { kind: 'webtab_user', tab: 't', agent: 'bob' }).tabs.t?.held).toBe(true);
    expect(run(held, { kind: 'webtab_user', tab: 't', agent: null }).tabs.t).toBeUndefined();
  });

  it('keeps a look only for a driven tab, with its act and box', () => {
    const box = { x: 1, y: 2, width: 3, height: 4 };
    expect(run(EMPTY, { kind: 'webtab_look', tab: 't', act: 'click', box }).tabs.t).toBeUndefined();
    const s = run(EMPTY, { kind: 'webtab_user', tab: 't', agent: 'bob' }, { kind: 'webtab_look', tab: 't', act: 'click', box });
    expect(s.tabs.t?.look).toEqual({ act: 'click', box, at: 100 });
  });

  it('hides a driven page with opacity, others with visibility', () => {
    expect(hiding(false, true)).toEqual({ visibility: 'visible', opacity: '0' });
    expect(hiding(false, false)).toEqual({ visibility: 'hidden', opacity: '1' });
    expect(hiding(true, true)).toEqual({ visibility: 'visible', opacity: '1' });
  });

  it('gives the focus back only right after the agent acted, not while paused', () => {
    const look = { act: 'click', box: null, at: 0 };
    expect(guardFocus({ agent: 'bob', look, held: false }, GUARD_MS - 1)).toBe(true);
    expect(guardFocus({ agent: 'bob', look, held: false }, GUARD_MS)).toBe(false);
    expect(guardFocus({ agent: 'bob', look, held: true }, 1)).toBe(false);
    expect(guardFocus(undefined, 1)).toBe(false);
  });
});
