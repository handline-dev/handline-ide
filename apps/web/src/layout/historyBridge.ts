// The browser's Back and Forward, and the desktop app's (its Go menu and swipe go back in the window), reach the app's steps
// (layout/nav.ts): the page's history holds three marks, back, here and forward. Landing on back or forward runs the app's step and
// returns to here. With no step to go back to, the browser's Back goes on past the mark and leaves the page, as any page's would.

const MARK = 'navMark';
type Mark = 'back' | 'here' | 'forward';
type Hist = Pick<History, 'state' | 'pushState' | 'replaceState' | 'back' | 'forward'>;
export type App = { back: () => boolean; forward: () => unknown };

const markOf = (state: unknown): Mark | undefined => (state as Record<string, Mark> | null)?.[MARK];

/** Sets the marks on `h` and listens on `on`, once per page: a second call while a move is on its way would count it wrong. */
export function bridge(h: Hist, on: EventTarget, app: App) {
  /** Popstates this file caused by going back to here. */
  let own = 0;
  const toHere = (go: () => void) => {
    own++;
    go();
  };
  const at = markOf(h.state);
  if (at === 'back') toHere(() => h.forward());
  else if (at === 'forward') toHere(() => h.back());
  else if (at !== 'here') {
    h.replaceState({ ...(h.state as object | null), [MARK]: 'back' }, '');
    h.pushState({ [MARK]: 'here' }, '');
    h.pushState({ [MARK]: 'forward' }, '');
    toHere(() => h.back());
  }
  /** Gone past the back mark: the next landing on it is the browser's Forward coming in again. */
  let out = false;
  const pop = (e: Event) => {
    const mark = markOf((e as PopStateEvent).state);
    if (own > 0 && mark === 'here') return void own--;
    if (mark === 'back' && out) {
      out = false;
      toHere(() => h.forward());
    } else if (mark === 'back') {
      if (app.back()) toHere(() => h.forward());
      else {
        out = true;
        h.back();
      }
    } else if (mark === 'forward') {
      app.forward();
      toHere(() => h.back());
    }
  };
  on.addEventListener('popstate', pop);
  return () => on.removeEventListener('popstate', pop);
}
