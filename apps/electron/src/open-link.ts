// handline:// links: the link page's Open in the Handline app opens the app with one (macOS open-url). A pairing or invite link goes to
// the page as a navigate to `join`, which asks how this Mac joins; handline://open (the sign-in error page's Open Handline) only
// brings the app to the front; anything else is dropped. One that comes before the window can take it waits for it.
import { isTailscaleHost } from '@handline/client';
import { accountTeamLink } from '#src/account-team.ts';

/** A pairing link, as the link page makes it: the link page is served only on a Tailscale name, so a link naming any other host came
 * from somewhere else (any web page can open a handline:// link) and is not for the app. */
export function isPairLink(url: string): boolean {
  if (url.length > 2048 || !/^handline:\/\/pair\?/.test(url)) return false;
  const host = new URL(url).searchParams.get('host');
  return !!host && isTailscaleHost(host);
}

/** An invite link the invite page's Open Handline makes, handline://join/<ticket>#<fragment>, as the https invite link the app's Join
 * takes (the fragment unchanged); null for anything else. */
export function joinLinkOf(url: string): string | null {
  if (url.length > 2048) return null;
  const m = /^handline:\/\/join\/(?<ticket>[A-Za-z0-9_-]+)(?<hash>#[^\r\n]*)?$/.exec(url);
  return m?.groups?.ticket ? `https://handline.dev/join/${m.groups.ticket}${m.groups.hash ?? ''}` : null;
}

/** A link to take to the page, or null for handline://open, which only brings the app to the front. */
export type Opened = string | null;

export const openLinkRoute = (url: string) => ({
  screen: url.startsWith('handline://team/') ? 'account-team' : 'join',
  id: url,
  event: 'open-url',
});

export class OpenLinks {
  private waiting: Opened[] = [];
  private to: ((url: Opened) => void) | null = null;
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
  /** From now on each link goes to `to`, the ones that waited first. */
  serve(to: (url: Opened) => void): void {
    this.to = to;
    for (const u of this.waiting.splice(0)) to(u);
  }
}
