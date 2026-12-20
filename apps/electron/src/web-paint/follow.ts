// What a web tab's offscreen page says of itself, for the window that shows it: where it goes and its title, a main-frame load that
// never came (a failure after the page came, one of its loads cut off, leaves it shown), a find's count and its cursor.
import type { WebPaintNotice } from '#src/web-paint/types.ts';

/** Chromium's ERR_ABORTED: a load stopped or replaced (Stop, a new address, a download), not one that failed. */
const ABORTED = -3;

/** The part of a page (Electron's WebContents) this follows. */
export interface FollowedPage {
  on(event: 'did-start-navigation', f: (d: { isMainFrame: boolean; isSameDocument: boolean }) => void): unknown;
  on(event: 'did-navigate', f: (e: unknown, url: string) => void): unknown;
  on(event: 'did-navigate-in-page', f: (e: unknown, url: string, main: boolean) => void): unknown;
  on(event: 'page-title-updated', f: (e: unknown, title: string) => void): unknown;
  on(event: 'did-fail-load', f: (...a: [e: unknown, code: number, text: string, url: string, main: boolean]) => void): unknown;
  on(event: 'found-in-page', f: (e: unknown, r: { activeMatchOrdinal: number; matches: number }) => void): unknown;
  on(event: 'cursor-changed', f: (e: unknown, cursor: string) => void): unknown;
}

export function followPage(tab: string, page: FollowedPage, said: (n: WebPaintNotice) => void): void {
  let came = false;
  page.on('did-start-navigation', (d) => void (d.isMainFrame && !d.isSameDocument && (came = false)));
  page.on('did-navigate', (_e, url) => {
    came = true;
    said({ kind: 'navigated', tab, url, main: true });
  });
  page.on('did-navigate-in-page', (_e, url, main) => void (main && said({ kind: 'navigated', tab, url, main: false })));
  page.on('page-title-updated', (_e, title) => said({ kind: 'title', tab, title }));
  page.on('did-fail-load', (...[, code, text, url, main]) => {
    if (main && code !== ABORTED && !came) said({ kind: 'failed', tab, url, code, text });
  });
  page.on('found-in-page', (_e, r) => said({ kind: 'found', tab, active: r.activeMatchOrdinal, count: r.matches }));
  page.on('cursor-changed', (_e, cursor) => said({ kind: 'cursor', tab, cursor }));
}
