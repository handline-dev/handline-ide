import { describe, expect, it } from 'vitest';
import {
  askedOn,
  awayEnded,
  EMPTY,
  forget,
  hasWebTab,
  hiding,
  keep,
  keptClosing,
  onNotice,
  sweep,
  unkeep,
  type WebAgents,
} from '#src/tools/webAgents.ts';
import { webLabel, webTitles } from '#src/tools/webTitles.ts';

const run = (s: WebAgents, ...ns: Parameters<typeof onNotice>[1][]) => ns.reduce((x, n) => onNotice(x, n, 100), s);

describe('web tabs an agent uses', () => {
  it('keeps the tab opened for an ask by the ask id, whatever is on screen, and closes the one let go of', () => {
    const s = run(
      EMPTY,
      { kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://a/', node: 'mini' },
      { kind: 'webtab_open', open: 'o2', agent: 'bob', url: 'http://a/', node: 'mini' },
    );
    // The second ask of the same address is taken by its own id, not the oldest of that address.
    const k = keep(s, 'o2', 't2');
    expect(k.opening.map((o) => o.open)).toEqual(['o1']);
    expect(k.kept).toEqual([{ tab: 't2', agent: 'bob', url: 'http://a/' }]);
    // An ask taken already opens nothing more: a closed tab is not given back until the agent asks again.
    expect(keep(k, 'o2', 't3')).toBe(k);
    expect(unkeep(k, 't2').kept).toEqual([]);
    // A kept tab the agent let go of before its chat showed: the root drops its page.
    expect(keptClosing(run(k, { kind: 'webtab_close', tab: 't2' }))).toEqual(['t2']);
    const c = run(s, { kind: 'webtab_user', tab: 't', agent: 'bob' }, { kind: 'webtab_close', tab: 't' });
    expect(c.closing).toEqual(['t']);
    expect(c.tabs.t).toBeUndefined();
  });

  it("loads an ask's page on the machine of the master that asked, not this Mac", () => {
    const [o] = run(EMPTY, { kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://localhost:3000/', node: 'mini' }).opening;
    expect(askedOn(o)).toEqual({ cluster: '', node: 'mini' });
    expect(askedOn({ ...o, node: '' })).toBeNull();
  });

  it('pauses on the person’s press until the user changes', () => {
    const held = run(EMPTY, { kind: 'webtab_user', tab: 't', agent: 'bob' }, { kind: 'webtab_held', tab: 't' });
    expect(held.tabs.t).toMatchObject({ agent: 'bob', held: true });
    // The same user again keeps the pause; another or none ends it.
    expect(run(held, { kind: 'webtab_user', tab: 't', agent: 'bob' }).tabs.t?.held).toBe(true);
    expect(run(held, { kind: 'webtab_user', tab: 't', agent: null }).tabs.t).toBeUndefined();
  });

  it('marks a held tab whose password field the person typed into, until the hold ends', () => {
    expect(run(EMPTY, { kind: 'webtab_user', tab: 't', agent: 'bob' }, { kind: 'webtab_password', tab: 't' }).tabs.t?.password).toBe(false);
    const typed = run(
      EMPTY,
      { kind: 'webtab_user', tab: 't', agent: 'bob' },
      { kind: 'webtab_held', tab: 't' },
      { kind: 'webtab_password', tab: 't' },
    );
    expect(typed.tabs.t).toMatchObject({ held: true, password: true });
    expect(run(typed, { kind: 'webtab_resumed', tab: 't' }).tabs.t).toMatchObject({ held: false, password: false });
  });

  it('keeps a look only for a driven tab, with its act and box', () => {
    const box = { x: 1, y: 2, width: 3, height: 4 };
    expect(run(EMPTY, { kind: 'webtab_look', tab: 't', act: 'click', box }).tabs.t).toBeUndefined();
    const s = run(EMPTY, { kind: 'webtab_user', tab: 't', agent: 'bob' }, { kind: 'webtab_look', tab: 't', act: 'click', box });
    expect(s.tabs.t?.look).toEqual({ act: 'click', box, at: 100 });
  });

  it('hides a driven page with opacity, others with visibility', () => {
    expect(hiding({ shown: false, driven: true })).toEqual({ visibility: 'visible', opacity: '0.001' });
    expect(hiding({ shown: false, driven: false })).toEqual({ visibility: 'hidden', opacity: '1' });
    expect(hiding({ shown: true, driven: true })).toEqual({ visibility: 'visible', opacity: '1' });
  });

  it('counts a tab opened for an agent as its Web tab until its page goes, and one it drives', () => {
    const k = keep(run(EMPTY, { kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'about:blank', node: 'mini' }), 'o1', 't1');
    // Laid beside the chat, the tab is still bob's: the Agent screen leaves bob's browser out.
    expect(hasWebTab(unkeep(k, 't1'), 'bob')).toBe(true);
    expect(hasWebTab(k, 'ann')).toBe(false);
    expect(hasWebTab(forget(k, ['t1']), 'bob')).toBe(false);
    expect(hasWebTab(run(EMPTY, { kind: 'webtab_user', tab: 't', agent: 'ann' }), 'ann')).toBe(true);
  });

  it('lets a tab go when its agent does: no Web tab of its any more, a kept one closes, a laid one stays', () => {
    const k = keep(run(EMPTY, { kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'about:blank', node: 'mini' }), 'o1', 't1');
    const gone = run(k, { kind: 'webtab_user', tab: 't1', agent: null });
    expect(hasWebTab(gone, 'bob')).toBe(false);
    expect(keptClosing(gone)).toEqual(['t1']);
    const laid = run(unkeep(k, 't1'), { kind: 'webtab_user', tab: 't1', agent: null });
    expect(hasWebTab(laid, 'bob')).toBe(false);
    expect(laid.closing).toEqual([]);
  });

  it('labels a web tab by its live title, else its live host, else the address it opened, else Web', () => {
    expect(webLabel({ title: 'Docs', url: 'https://a.com/x' }, 'web:about:blank')).toBe('Docs');
    expect(webLabel({ url: 'https://a.com/x' }, 'web:about:blank')).toBe('a.com');
    expect(webLabel(undefined, 'web:http://localhost:5173/')).toBe('localhost:5173');
    expect(webLabel(undefined, 'web:about:blank')).toBe('Web');
  });

  it('reopens a tab where its page last was', () => {
    expect(webTitles.start('t9', 'about:blank')).toBe('about:blank');
    webTitles.at('t9', 'https://a.com/1');
    webTitles.at('t9', 'about:blank');
    expect(webTitles.start('t9', 'about:blank')).toBe('https://a.com/1');
  });

  describe('a tab closed while an agent holds it', () => {
    const using = run(EMPTY, { kind: 'webtab_user', tab: 't1', agent: 'ann' });

    it('goes to the background while an agent holds it, and is dropped when none does', () => {
      const r = sweep(using, { laid: new Set(), pages: ['t1', 't2'] });
      expect(r.sent).toEqual([{ tab: 't1', agent: 'ann' }]);
      expect([...r.keep]).toEqual(['t1']);
      expect(r.state.away).toEqual([{ tab: 't1', agent: 'ann' }]);
    });

    it('is not laid again by its chat: it is no kept tab, and stays until laid by its browser item', () => {
      const { state } = sweep(using, { laid: new Set(), pages: ['t1'] });
      expect(state.kept).toEqual([]);
      const again = sweep(state, { laid: new Set(), pages: ['t1'] });
      expect([again.keep.has('t1'), again.sent]).toEqual([true, []]);
      const back = sweep(state, { laid: new Set(['t1']), pages: ['t1'] });
      expect([back.state.away, back.sent]).toEqual([[], []]);
    });

    it('ends when its agent lets go of it or the daemon closes it', () => {
      const { state } = sweep(using, { laid: new Set(), pages: ['t1'] });
      expect(awayEnded(state)).toEqual([]);
      expect(awayEnded(onNotice(state, { kind: 'webtab_user', tab: 't1', agent: null }, 1))).toEqual(['t1']);
      expect(awayEnded(onNotice(state, { kind: 'webtab_close', tab: 't1' }, 1))).toEqual(['t1']);
    });
  });
});
