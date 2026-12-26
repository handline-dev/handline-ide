// macOS open-url links wait until the shell is ready. Pairing and team links go to the app, legacy invites go to the browser,
// and handline://open brings the app to the front.
import { buildJoinLink, isTailscaleHost, parseJoinLink, parsePairLink } from '@handline/client';
import { accountTeamLink } from '#src/account-team.ts';
import { keepHandoff } from '#src/handoff-codes.ts';

/** A pairing link, as the link page makes it: the link page is served only on a Tailscale name, so a link naming any other host came
 * from somewhere else (any web page can open a handline:// link) and is not for the app. */
export function isPairLink(url: string): boolean {
  if (url.length > 2048 || !url.startsWith('handline://')) return false;
  const pair = parsePairLink(url);
  return !!pair && isTailscaleHost(pair.host);
}

/** An older invite page's Open Handline link as the HTTPS invite page URL, with the fragment unchanged. */
export function joinLinkOf(url: string): string | null {
  if (url.length > 2048) return null;
  const join = url.startsWith('handline://') ? parseJoinLink(url) : null;
  return join ? buildJoinLink(join) : null;
}

/** A link to take to the page, or null for handline://open, which only brings the app to the front. */
type Opened = string | null;

const openLinkRoute = (url: string) => ({
  screen: url.startsWith('handline://team/') ? 'account-team' : 'join',
  id: url,
  event: 'open-url',
});

export class OpenLinks {
  private waiting: Opened[] = [];
  private to: ((url: Opened) => void) | null = null;
  private readonly openExternal: (url: string) => void;

  constructor(openExternal: (url: string) => void) {
    this.openExternal = openExternal;
  }

  add(link: string): void {
    const front = link === 'handline://open' || link === 'handline://' || link === 'handline:///';
    const team = accountTeamLink(link);
    // The code stays here: the page is sent the team and its name only.
    if (team?.code) keepHandoff(team.id, team.code);
    const url = front
      ? null
      : team
        ? `handline://team/${team.id}#${new URLSearchParams({ name: team.name })}`
        : isPairLink(link)
          ? link
          : joinLinkOf(link);
    if (!front && !url) return;
    if (this.to) this.to(url);
    else this.waiting.push(url);
  }
  /** Dispatch queued links first, then dispatch new links as they arrive. */
  serve(navigate: (route: ReturnType<typeof openLinkRoute> | null) => void): void {
    this.to = (url) => {
      if (url?.startsWith('https://')) this.openExternal(url);
      else navigate(url ? openLinkRoute(url) : null);
    };
    for (const url of this.waiting.splice(0)) this.to(url);
  }
}
