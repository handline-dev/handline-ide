import { describe, expect, it } from 'vitest';
import { browserKey } from '#src/tools/webInput.ts';

const key = (k: string, by: Partial<Record<'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey', boolean>> = {}, code = '') => ({
  key: k,
  code,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...by,
});

describe("a browser's own keys on a web tab's page", () => {
  it('are find, the address bar, back, forward and zoom', () => {
    const acts = ['f', 'l', '[', ']', '=', '-', '0'].map((k) => browserKey(key(k, { metaKey: true }), { mac: true })?.act);
    expect(acts).toEqual(['find', 'address', 'back', 'forward', 'zoom-in', 'zoom-out', 'zoom-reset']);
    expect(browserKey(key('ArrowLeft', { altKey: true }), { mac: false })?.act).toBe('back');
  });
  it('reach the page by their letter on a layout that types another', () => {
    expect(browserKey(key('ㄹ', { metaKey: true }, 'KeyF'), { mac: true })).toEqual({ act: 'find', key: 'f' });
  });
  it('are no other key', () => {
    expect(browserKey(key('['), { mac: true })).toBeNull();
    expect(browserKey(key('q', { metaKey: true }), { mac: true })).toBeNull();
    expect(browserKey(key('ArrowLeft', { altKey: true }), { mac: true })).toBeNull();
  });
});
