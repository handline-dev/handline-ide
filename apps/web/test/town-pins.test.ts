import { describe, expect, it } from 'vitest';
import { holdsOf, mostOf, pageOf, refOf, titleOf, whyNotRef } from '#src/town/pins.ts';

describe('what hangs in an office', () => {
  it('lets a board hold every kind, twelve of them, an easel a picture and a screen a page or a link, one each', () => {
    expect(holdsOf('board')).toEqual(['link', 'page', 'file', 'picture']);
    expect(holdsOf('teamBoard')).toEqual(holdsOf('board'));
    expect(holdsOf('easel')).toEqual(['picture']);
    expect(holdsOf('screen')).toEqual(['link', 'page']);
    expect(holdsOf('desk')).toEqual([]);
    expect([mostOf('board'), mostOf('easel'), mostOf('screen')]).toEqual([12, 1, 1]);
  });

  it('opens a page of the app as its tab, and names a pin without its raw address', () => {
    expect(pageOf('/tasks/12')).toBe('task:12');
    expect(pageOf('/tasks')).toBe('tasks');
    expect(pageOf('/nowhere')).toBeNull();
    expect(titleOf({ kind: 'page', ref: '/requests' })).toBe('Requests');
    expect(titleOf({ kind: 'link', ref: 'https://www.example.com/a/b' })).toBe('example.com');
    expect(titleOf({ kind: 'link', ref: 'https://x.io', title: ' Plan ' })).toBe('Plan');
    expect(titleOf({ kind: 'file', ref: 'abc' })).toBe('File');
  });

  it('reads what is typed as a page of the app or a link, a site alone with its https://', () => {
    expect(refOf(' example.com ')).toEqual({ kind: 'link', ref: 'https://example.com' });
    expect(refOf('docs.example.com:8080/a?b=1')).toEqual({ kind: 'link', ref: 'https://docs.example.com:8080/a?b=1' });
    expect(refOf('HTTP://localhost:3000/a')).toEqual({ kind: 'link', ref: 'http://localhost:3000/a' });
    expect(refOf('/tasks/12')).toEqual({ kind: 'page', ref: '/tasks/12' });
    for (const no of ['', '/zzz', 'example', 'two words.com', 'file:///a.txt', 'javascript:alert(1)', 'https://', '# example.com'])
      expect(refOf(no), no).toBeNull();
  });

  it('says why an address cannot hang', () => {
    expect(whyNotRef('link', 'example.com')).not.toBeNull();
    expect(whyNotRef('link', 'https://example.com')).toBeNull();
    expect(whyNotRef('page', '/tasks/3')).toBeNull();
    expect(whyNotRef('page', 'tasks/3')).not.toBeNull();
    expect(whyNotRef('page', '/zzz')).not.toBeNull();
  });
});
