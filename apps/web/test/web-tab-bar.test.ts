import { beforeEach, describe, expect, it } from 'vitest';
import { addressOf, failWords, isLocalHost, overHttp } from '#src/tools/webAddress.ts';
import { followLive } from '#src/tools/webLive.ts';
import { foundWords } from '#src/tools/WebFind.tsx';
import { webTitles } from '#src/tools/webTitles.ts';

describe('the address bar', () => {
  it('opens a local host or one with a port over http, any other host over https, and a full URL as typed', () => {
    expect(addressOf('localhost:5173')).toBe('http://localhost:5173');
    expect(addressOf('127.0.0.1:8080/a')).toBe('http://127.0.0.1:8080/a');
    expect(addressOf('[::1]:3000')).toBe('http://[::1]:3000');
    expect(addressOf('app.localhost')).toBe('http://app.localhost');
    expect(addressOf('printer.local')).toBe('http://printer.local');
    expect(addressOf('staging.example.com:8443')).toBe('http://staging.example.com:8443');
    expect(addressOf('example.com/docs')).toBe('https://example.com/docs');
    expect(addressOf('http://example.com')).toBe('http://example.com');
    expect(addressOf('HTTPS://Example.com')).toBe('HTTPS://Example.com');
  });

  it('searches for words that are no address, and opens nothing for nothing typed', () => {
    expect(addressOf('react hooks')).toBe('https://www.google.com/search?q=react%20hooks');
    expect(addressOf('vitest')).toBe('https://www.google.com/search?q=vitest');
    expect(addressOf('   ')).toBeNull();
  });

  it('counts this machine, IPs and local-only names as local, and a public name not', () => {
    for (const h of ['localhost', 'LOCALHOST', 'api.localhost', '10.0.0.4', '[fe80::1]', 'nas.lan', 'box.home.arpa', 'site.test'])
      expect(isLocalHost(h), h).toBe(true);
    for (const h of ['example.com', 'localhost.example.com', '1.2.3.4.example.com']) expect(isLocalHost(h), h).toBe(false);
  });
});

describe('a page that did not load', () => {
  const f = (url: string, code: number, text = 'ERR') => failWords({ url, code, text });

  it('asks whether a local server runs when nothing answers there, and says a remote one refused', () => {
    expect(f('http://localhost:5173/', -102)).toEqual({
      title: "Can't reach localhost:5173",
      why: 'Nothing answers at localhost:5173. Is its server running?',
    });
    expect(f('https://example.com/', -102).why).toBe('example.com refused the connection.');
  });

  it('names a typo, being offline, a slow host, a dropped answer and an untrusted certificate apart', () => {
    expect(f('https://exampel.com/', -105).why).toBe('No site has this address. Check it for a typo.');
    expect(f('https://example.com/', -106).why).toBe('This computer is offline.');
    expect(f('https://example.com/', -118).why).toBe('example.com took too long to answer.');
    expect(f('https://example.com/', -7).why).toBe('example.com took too long to answer.');
    expect(f('http://localhost:3000/', -324).why).toBe('localhost:3000 closed the connection without an answer.');
    expect(f('https://localhost:8443/', -202).why).toBe("localhost:8443's certificate is not trusted, so the page was not opened.");
    expect(f('https://127.0.0.1:8731/', -107).why).toBe('127.0.0.1:8731 answered, but not over https.');
    expect(f('https://example.com/', -300).why).toBe('The page did not load.');
  });

  it('offers an https address again over http, and nothing for one already http', () => {
    expect(overHttp('https://intranet.corp/a?b')).toBe('http://intranet.corp/a?b');
    expect(overHttp('HTTPS://intranet.corp/')).toBe('http://intranet.corp/');
    expect(overHttp('http://localhost:1/')).toBeNull();
  });
});

describe('the find bar', () => {
  it('says nothing before a search, then the active match of the count, or that there is none', () => {
    expect(foundWords(null)).toBe('');
    expect(foundWords({ active: 2, count: 5 })).toBe('2 of 5');
    expect(foundWords({ active: 0, count: 0 })).toBe('No matches');
  });
});

describe("a tab's live page", () => {
  beforeEach(() => webTitles.forget(['t']));

  it('keeps loading and history across a move to a new page, which drops the old title and any failure', () => {
    webTitles.failed('t', { url: 'http://localhost:1/', code: -102, text: 'ERR_CONNECTION_REFUSED' });
    webTitles.title('t', 'Old');
    webTitles.state('t', { loading: true, back: true, forward: false });
    webTitles.at('t', 'http://localhost:5173/');
    expect(webTitles.peek('t')).toEqual({ url: 'http://localhost:5173/', loading: true, back: true, forward: false });
  });

  it('a move within the page keeps its title; a failure takes its address and clears its title', () => {
    webTitles.at('t', 'http://localhost:5173/');
    webTitles.title('t', 'App');
    const inPage = false; // a move within the page, not to a new one
    webTitles.at('t', 'http://localhost:5173/#b', inPage);
    expect(webTitles.peek('t')?.title).toBe('App');
    webTitles.failed('t', { url: 'http://localhost:9/', code: -102, text: 'ERR_CONNECTION_REFUSED' });
    expect(webTitles.peek('t')).toMatchObject({ url: 'http://localhost:9/', failed: { code: -102 } });
    expect(webTitles.peek('t')?.title).toBeUndefined();
  });

  it('takes no address but http(s)', () => {
    webTitles.at('t', 'about:blank');
    webTitles.failed('t', { url: 'chrome-error://chromewebdata/', code: -2, text: 'ERR_FAILED' });
    expect(webTitles.peek('t')).toBeUndefined();
  });
});

describe("a tab's webview events", () => {
  beforeEach(() => webTitles.forget(['t']));
  const fire = (el: EventTarget, name: string, props: object = {}) => el.dispatchEvent(Object.assign(new Event(name), props));
  const fail = { isMainFrame: true, errorCode: -102, errorDescription: 'ERR_CONNECTION_REFUSED', validatedURL: 'http://localhost:1/' };

  it('shows a main-frame load that failed, but not a stopped one, a frame in it, or a failure after the page came', () => {
    const el = document.createElement('div');
    const off = followLive('t', el);
    fire(el, 'did-fail-load', { ...fail, errorCode: -3 });
    fire(el, 'did-fail-load', { ...fail, isMainFrame: false });
    expect(webTitles.peek('t')).toBeUndefined();
    fire(el, 'did-navigate');
    fire(el, 'did-fail-load', fail);
    expect(webTitles.peek('t')).toBeUndefined();
    fire(el, 'did-start-navigation', { isMainFrame: true, isInPlace: true });
    fire(el, 'did-fail-load', fail);
    expect(webTitles.peek('t')).toBeUndefined();
    fire(el, 'did-start-navigation', { isMainFrame: true, isInPlace: false });
    fire(el, 'did-fail-load', fail);
    expect(webTitles.peek('t')?.failed).toEqual({ url: 'http://localhost:1/', code: -102, text: 'ERR_CONNECTION_REFUSED' });
    off();
  });
});
