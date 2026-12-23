import { buildJoinLink, parseJoinLink, parsePairLink } from '@handline/client';

/** Whether `text` reads as a link Connect a device gives: a handline://pair link, or a web link with its code after #pair=. */
export const isPairingLink = (text: string): boolean => parsePairLink(text) !== null;

/** A person invite link as Go reads it, https://<host>/join/<ticket>#<what the page shows>, from itself or from the invite page's Open
 * Handline (handline://join/<ticket>#...); null for anything else. */
export function inviteLinkOf(text: string): string | null {
  const join = parseJoinLink(text);
  if (!join) return null;
  const link = text.trim();
  return link.startsWith('handline:') ? buildJoinLink(join) : link;
}
