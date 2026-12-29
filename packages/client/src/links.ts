// Pairing and join links, parsed and built in one place. Whether a host may be trusted is decided by pairingOffer, or by the caller.
import { isTailscaleHost, type PairingOffer } from '#src/pairing.ts';

/** What a pairing link carries; `fp` is as written, see isFingerprint. */
export interface PairLink {
  host: string;
  /** The same door's other addresses (`a`, repeated): a join tries them all beside `host`. */
  more?: string[];
  code: string;
  fp: string | null;
  /** The fingerprint of the ML-DSA-65 key the door signs each connection with (`sg`): 64 hex digits, as the daemon writes it; absent in a link from before the key. */
  signer?: string;
  relay?: { nk: string; tk: string; as?: string };
}

/** A certificate fingerprint as the daemon writes it: 64 hex digits (SHA-256). */
export const isFingerprint = (text: string): boolean => /^[0-9a-f]{64}$/i.test(text);

type Params = { get(name: string): string | null; getAll(name: string): string[] };

/** A hash's `a=b&c=d` as a lookup; null when a value is not valid percent-encoding. A plus stays a plus (a code may hold one). */
function hashParams(hash: string): Params | null {
  const map = new Map<string, string[]>();
  try {
    for (const part of hash.replace(/^#/, '').split('&')) {
      const eq = part.indexOf('=');
      if (eq <= 0) continue;
      const name = decodeURIComponent(part.slice(0, eq));
      const value = decodeURIComponent(part.slice(eq + 1));
      map.set(name, [...(map.get(name) ?? []), value]);
    }
  } catch {
    return null;
  }
  return { get: (name) => map.get(name)?.at(-1) ?? null, getAll: (name) => map.get(name) ?? [] };
}

function fromParams(q: Params, host: string, code: string | null): PairLink | null {
  if (!host || !code) return null;
  const nk = q.get('nk'),
    tk = q.get('tk'),
    as = q.get('as');
  const sg = q.get('sg');
  const more = q.getAll('a').filter(Boolean);
  return {
    host,
    ...(more.length ? { more } : {}),
    code,
    fp: q.get('fp') || null,
    ...(sg && isFingerprint(sg) ? { signer: sg.toLowerCase() } : {}),
    ...(nk && tk ? { relay: { nk, tk, ...(as ? { as } : {}) } } : {}),
  };
}

/** What a web link's hash (`#pair=<code>&fp=…`) carries; the host is the page's own, so it is not in the result. Null when no code. */
export function parsePairHash(hash: string): Omit<PairLink, 'host'> | null {
  const q = hashParams(hash);
  const link = q && fromParams(q, 'page', q.get('pair'));
  if (!link) return null;
  const { host: _page, ...rest } = link;
  return rest;
}

/** A pairing link in either form, or null for anything else. Never throws. */
export function parsePairLink(text: string): PairLink | null {
  const t = text.trim();
  if (!URL.canParse(t)) return null;
  const u = new URL(t);
  if (u.protocol === 'handline:') {
    return u.hostname === 'pair' ? fromParams(u.searchParams, u.searchParams.get('host') ?? '', u.searchParams.get('code')) : null;
  }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') return null;
  const q = hashParams(u.hash);
  return q && fromParams(q, u.host, q.get('pair'));
}

/** What a link may be trusted to reach: its fingerprint pins the certificate; with none, only a Tailscale name (*.ts.net) is trusted,
 * since Tailscale's tunnel encrypts it. Anything else throws, saying why. */
export function pairingOffer(link: PairLink): PairingOffer {
  if (link.fp) return { host: link.host, fingerprint: link.fp.toLowerCase(), code: link.code };
  if (!isTailscaleHost(link.host))
    throw new Error(
      `this connect link has no certificate fingerprint, and ${link.host} is not a Tailscale name (*.ts.net), so it cannot be trusted`,
    );
  return { host: link.host, fingerprint: null, code: link.code };
}

/** The `handline://pair` link for a pairing; the parts a link has none of are left out. */
export function buildPairLink(p: PairLink): string {
  const q = new URLSearchParams({ host: p.host, code: p.code });
  if (p.fp) q.set('fp', p.fp);
  if (p.signer) q.set('sg', p.signer);
  if (p.relay) for (const [k, v] of Object.entries(p.relay)) q.set(k, v);
  for (const a of p.more ?? []) q.append('a', a);
  // A space is %20 here, as every reader and the links people already hold have it, not the + of a form.
  return `handline://pair?${[...q].map(([k, v]) => `${k}=${encodeURIComponent(v)}`).join('&')}`;
}

/** An invite link's ticket (base64url, as the account server makes it) and the hash after it, from either form; null for anything else. */
export function parseJoinLink(text: string): { ticket: string; hash: string } | null {
  const m = /^(?:https?:\/\/[^/\s]+\/|handline:\/\/)join\/(?<ticket>[A-Za-z0-9_-]+)(?<hash>#\S*)?$/.exec(text.trim())?.groups;
  return m?.ticket ? { ticket: m.ticket, hash: m.hash ?? '' } : null;
}

/** The https invite link of a ticket, as the page and the app's Join take it. */
export const buildJoinLink = (j: { ticket: string; hash: string }): string => `https://handline.dev/join/${j.ticket}${j.hash}`;
