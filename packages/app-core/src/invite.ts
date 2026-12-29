// What an invite to a cluster carries, read from its link or from what a person pasted.
import { isFingerprint, parsePairHash } from '@handline/client';

/** The code out of what the person pasted: the code `hl device pair` prints, or the link that holds it. */
export function codeFrom(text: string): string {
  const t = text.trim();
  const linked = invite(t.replace(/^[^#]*/, ''));
  if (linked) return linked.code;
  try {
    const c = new URL(t).searchParams.get('code');
    if (c) return c;
  } catch {
    /* a bare code */
  }
  return t;
}

export interface Invite {
  code: string;
  /** The listener's certificate fingerprint, for a door on a certificate of its own: the Mac app pins it. */
  fp: string | null;
  /** The fingerprint of the key the door signs its connections with, for the same door: the Mac app pins it beside the certificate. */
  signer: string | null;
  /** The same door's other addresses, kept for the link the Mac app opens. */
  more?: string[];
}

/** What an invite link carries: the page opened as `/#pair=<code>`, `&fp=<fingerprint>` (and `&sg=<fingerprint>`) after it for a self-made certificate. Null for
 * any other hash. */
export function invite(hash: string): Invite | null {
  const pair = parsePairHash(hash);
  return pair
    ? {
        code: pair.code,
        fp: pair.fp && isFingerprint(pair.fp) ? pair.fp.toLowerCase() : null,
        signer: pair.signer ?? null,
        ...(pair.more ? { more: pair.more } : {}),
      }
    : null;
}

/** The handle a name makes, as the daemon makes it, for the row preview before it is saved. */
export const handlePreview = (name: string) =>
  name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^[-0-9]+|-+$/g, '')
    .slice(0, 32)
    .replace(/-+$/, '') || 'person';

/** The name an email's local part reads as, as the master names a person who gives none: split on . _ -, each word capitalised. */
export const nameFromEmail = (email: string) =>
  (email.split('@')[0] ?? '')
    .split(/[._-]+/)
    .filter(Boolean)
    .map((w) => w[0].toUpperCase() + w.slice(1))
    .join(' ');
