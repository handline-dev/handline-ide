// A site that asks for a client certificate gets none in a web tab: left alone, Electron answers any site with the first certificate in
// the person's keychain, unasked.
import type { App, WebContents } from 'electron';

/** Answers every certificate request with none, but one from a page `own` knows as the app's (its window), which is left as it was. A
 * request with no page (a site's worker) is not the app's. */
export function noClientCertificate(app: Pick<App, 'on'>, own: (page: WebContents) => boolean): void {
  app.on('select-client-certificate', (...[e, page, , , answer]) => {
    if (page && own(page)) return;
    e.preventDefault();
    answer();
  });
}
