// macOS open-url links wait until the shell is ready. Pairing and team links go to the app, legacy invites go to the browser,
// and handline://open brings the app to the front.
import { isTailscaleHost } from '@handline/client';
import { accountTeamLink } from '#src/account-team.ts';

/** A pairing link, as the link page makes it: the link page is served only on a Tailscale name, so a link naming any other host came
 * from somewhere else (any web page can open a handline:// link) and is not for the app. */
export function isPairLink(url: string): boolean {
  if (url.length > 2048 || !/^handline:\/\/pair\?/.test(url)) return false;
  const host = new URL(url).searchParams.get('host');
  return !!host && isTailscaleHost(host);
}

/** An older invite page's Open Handline link as the HTTPS invite page URL, with the fragment unchanged. */
export function joinLinkOf(url: string): string | null {
  if (url.length > 2048) return null;
  const m = /^handline:\/\/join\/(?<ticket>[A-Za-z0-9_-]+)(?<hash>#[^\r\n]*)?$/.exec(url);
  return m?.groups?.ticket ? `https://handline.dev/join/${m.groups.ticket}${m.groups.hash ?? ''}` : null;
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
    const front = link === 'handline://open';
    const team = accountTeamLink(link);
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
