// Chromium drops session cookies when the app quits, which it does on every update, and some sites (Apple's sign-in) keep a login in
// one. So each session cookie a page sets is set again with an expiry, as a browser that restores the last session keeps it, and the
// login stays until the site removes or replaces it, or the expiry passes.
import type { Cookie, CookiesSetDetails } from 'electron';

/** How long a session cookie is kept from the last time the site set it. */
export const KEEP_S = 30 * 24 * 60 * 60;

/** The part of Electron's cookie store this uses. */
export interface CookieStore {
  on(event: 'changed', listener: (...a: [event: unknown, cookie: Cookie, cause: string, removed: boolean]) => void): unknown;
  get(filter: { url: string; name: string }): Promise<Cookie[]>;
  set(details: CookiesSetDetails): Promise<void>;
}

/** The same cookie with an expiry `KEEP_S` from `nowS`; host-only stays host-only, which a `domain` would widen to its subdomains. */
export function kept(c: Cookie, nowS: number): CookiesSetDetails {
  const host = (c.domain ?? '').replace(/^\./, '');
  const path = c.path || '/';
  return {
    url: `${c.secure ? 'https' : 'http'}://${host}${path}`,
    name: c.name,
    value: c.value,
    ...(c.hostOnly ? {} : { domain: c.domain }),
    path,
    secure: c.secure,
    httpOnly: c.httpOnly,
    sameSite: c.sameSite,
    expirationDate: nowS + KEEP_S,
  };
}

/** Keeps the session cookies set in `store` from now on. A cookie is kept only while a lookup by its address still finds it as it was:
 * one the site removed or replaced meanwhile stays gone, and a partitioned one, which that lookup never finds, is not made a cookie
 * of every site. */
export function keepSessionCookies(store: CookieStore, nowS = () => Date.now() / 1000): void {
  store.on('changed', (...[, c, , removed]) => {
    if (removed || !c.session || !c.domain) return;
    const next = kept(c, nowS());
    void store
      .get({ url: next.url, name: c.name })
      .then((live) => {
        const still = live.some((l) => l.session && l.value === c.value && l.domain === c.domain && l.path === c.path);
        return still ? store.set(next) : undefined;
      })
      .catch(() => undefined);
  });
}
