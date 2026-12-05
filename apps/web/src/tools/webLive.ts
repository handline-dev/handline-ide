// A web tab's webview events that the tab's bar and slot show: whether it is loading, where its history goes, and a main-frame load
// that failed, which the slot shows in place of the webview's blank page (webTitles holds them).
import { webTitles } from '#src/tools/webTitles.ts';

type Nav = HTMLElement & { canGoBack(): boolean; canGoForward(): boolean; isLoading(): boolean };
type FailEvent = Event & { errorCode: number; errorDescription: string; validatedURL: string; isMainFrame: boolean };
type StartEvent = Event & { isMainFrame: boolean; isInPlace: boolean };

/** Chromium's ERR_ABORTED: a load stopped or replaced (Stop, a new address, a download), not one that failed. */
const ABORTED = -3;

/** Follows the tab's webview until the answer is called. */
export function followLive(tab: string, el: HTMLElement): () => void {
  const w = el as Nav;
  const state = () => {
    try {
      webTitles.state(tab, { loading: w.isLoading(), back: w.canGoBack(), forward: w.canGoForward() });
    } catch {
      /* not attached yet: its next event says */
    }
  };
  // A failure after the page came (one of its loads cut off) leaves it shown; only a page that never came is replaced.
  let came = false;
  const starts = (e: Event) => {
    const s = e as StartEvent;
    if (s.isMainFrame && !s.isInPlace) came = false;
  };
  const navigated = () => {
    came = true;
    state();
  };
  const failed = (e: Event) => {
    const f = e as FailEvent;
    if (f.isMainFrame && f.errorCode !== ABORTED && !came)
      webTitles.failed(tab, { url: f.validatedURL, code: f.errorCode, text: f.errorDescription });
  };
  const on = [
    ['did-start-navigation', starts],
    ['did-start-loading', state],
    ['did-stop-loading', state],
    ['did-navigate', navigated],
    ['did-navigate-in-page', state],
    ['did-fail-load', failed],
  ] as const;
  for (const [n, f] of on) el.addEventListener(n, f);
  return () => {
    for (const [n, f] of on) el.removeEventListener(n, f);
  };
}
