// Pairing a device: `device.pair` gives a code and a `handline://pair?host=&fp=&code=` uri; `redeemPairing` trades the code for a token.
// The fingerprint is the SHA-256 of the listener's self-signed certificate, which the transport must check. A plain listener on a
// Tailscale name has neither: Tailscale's tunnel encrypts it, served as ws://.
import { RpcError } from '#src/errors.ts';
import type { ErrorCode } from '#src/protocol.ts';
import type { Transport } from '#src/transport.ts';

export interface PairingOffer {
  host: string; // address of the listener, host:port
  fingerprint: string | null; // lower-case hex SHA-256 of the certificate; null for a plain Tailscale listener
  code: string;
}

/** A Tailscale MagicDNS name (*.ts.net); `host` is host:port. A bare 100.64.0.0/10 address is not trusted: it is also carrier-grade NAT
 * space, and a phone off the tailnet would send its token in the clear to whatever answers there. A ts.net name does not resolve off it. */
export function isTailscaleHost(host: string): boolean {
  return host.replace(/:\d+$/, '').replace(/\.$/, '').toLowerCase().endsWith('.ts.net');
}

const LOOPBACK = new Set(['localhost', '127.0.0.1', '[::1]', '::1']);

/** This machine's own loopback name or address, `host` with or without its port. A bare IPv6 address (several colons, no brackets) has
 * no port to take off: `::1:7462` is another address, not `::1` on a port. */
export function isLoopbackHost(host: string): boolean {
  const bare = !host.startsWith('[') && host.split(':').length > 2;
  return LOOPBACK.has(bare ? host : host.replace(/:\d+$/, ''));
}

/** A machine's own addresses, as a URL's host is written: localhost and *.localhost (a last dot too), 127.x, [::1], the wildcards
 * 0.0.0.0 and [::], which reach the machine itself, and the IPv4 ones mapped into IPv6. */
const OWN_HOST = /^((.+\.)?localhost\.?|127(\.\d{1,3}){3}|0\.0\.0\.0|\[::1?\]|\[::ffff:(7f[0-9a-f]{2}:[0-9a-f]{1,4}|0:0)\])$/;

/** Whether the address is a machine's own: only a machine's own session reaches it. */
export function isLoopbackUrl(url: string): boolean {
  try {
    return OWN_HOST.test(new URL(url).hostname.toLowerCase());
  } catch {
    return false;
  }
}

/** Whether a door on `host` (with or without its port) may be reached without a pinned certificate: a loopback link stays on this
 * machine, and Tailscale encrypts its own link and knows the machine at its other end. Anywhere else a plain link would carry the
 * device token in clear text. */
export function isPrivateLinkHost(host: string): boolean {
  return isLoopbackHost(host) || isTailscaleHost(host);
}

export function parsePairingUri(uri: string): PairingOffer {
  const u = new URL(uri);
  const host = u.searchParams.get('host'),
    fp = u.searchParams.get('fp'),
    code = u.searchParams.get('code');
  if (u.protocol !== 'handline:' || u.hostname !== 'pair' || !host || !code) throw new Error('not a Handline connect link');
  if (fp) return { host, fingerprint: fp.toLowerCase(), code };
  if (!isTailscaleHost(host))
    throw new Error(
      `this connect link has no certificate fingerprint, and ${host} is not a Tailscale name (*.ts.net), so it cannot be trusted`,
    );
  return { host, fingerprint: null, code };
}

/** Where the listener serves its WebSocket: wss with a pinned certificate, ws for a plain Tailscale listener (`pinned` false). */
export const listenerUrl = (host: string, { pinned = true } = {}): string => `${pinned ? 'wss' : 'ws'}://${host}/rpc`;

/** Trades a pairing code for a device token. `connect` must verify the listener's fingerprint. An unpaired connection may call nothing but
 * device.redeem, hello included, so this is the first and only message sent. */
export async function redeemPairing({
  connect,
  code,
  deviceName,
  timeoutMs = 10_000,
  replaces,
}: {
  connect: () => Promise<Transport>;
  code: string;
  deviceName: string;
  timeoutMs?: number;
  replaces?: string;
}): Promise<{ token: string; device: string }> {
  const t = await connect();
  const request_id = `pair-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const reply = await new Promise<Reply>((ok, fail) => {
    timer = setTimeout(() => fail(new RpcError('transport', 'the listener did not answer')), timeoutMs);
    t.onmessage = (m) => {
      try {
        ok(JSON.parse(m));
      } catch {
        fail(new RpcError('transport', 'the listener sent something that is not JSON'));
      }
    };
    t.onclose = () => fail(new RpcError('transport', 'the listener closed the connection'));
    t.send(
      JSON.stringify({
        jsonrpc: '2.0',
        id: 1,
        method: 'device.redeem',
        params: { code, name: deviceName, request_id, ...(replaces ? { replaces } : {}) },
      }),
    );
  }).finally(() => {
    clearTimeout(timer);
    t.onclose = null;
    t.close();
  });
  if (reply.error)
    throw new RpcError(
      (reply.error.data?.code ?? 'refused') as ErrorCode,
      reply.error.data?.reason ?? reply.error.message,
      reply.error.data,
    );
  return { token: reply.result!.token, device: reply.result!.device };
}

interface Reply {
  result?: { token: string; device: string };
  error?: { message: string; data?: { code?: string; gate?: string; reason?: string } };
}
