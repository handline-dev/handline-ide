/** Whether `text` reads as a link Connect a device gives: a handline://pair link, or a web link with its code after #pair=. */
export function isPairingLink(text: string): boolean {
  const t = text.trim();
  return /^handline:\/\/pair\?\S+$/i.test(t) || /^https?:\/\/[^\s#]+#\S*\bpair=\S+$/i.test(t);
}

/** A person invite link as Go reads it, https://<host>/join/<ticket>#<what the page shows>, from itself or from the invite page's Open
 * Handline (handline://join/<ticket>#...); null for anything else. */
export function inviteLinkOf(text: string): string | null {
  const t = text.trim();
  if (/^https?:\/\/[^/\s]+\/join\/[^/?#\s]+(?:#\S*)?$/.test(t)) return t;
  const m = /^handline:\/\/join\/(?<ticket>[^/?#\s]+)(?<hash>#\S*)?$/.exec(t)?.groups;
  return m ? `https://handline.dev/join/${m.ticket}${m.hash ?? ''}` : null;
}
