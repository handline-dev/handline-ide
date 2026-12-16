// What an invite to a cluster carries, read from its link or from what a person pasted.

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
}

/** What an invite link carries: the page opened as `/#pair=<code>`, `&fp=<fingerprint>` after it for a self-made certificate. Null for
 * any other hash. */
export function invite(hash: string): Invite | null {
  const m = /^#pair=(?<code>[^&]+)(?:&fp=(?<fp>[0-9a-fA-F]{64}))?/.exec(hash)?.groups;
  try {
    return m ? { code: decodeURIComponent(m.code), fp: m.fp?.toLowerCase() ?? null } : null;
  } catch {
    return null;
  }
}
