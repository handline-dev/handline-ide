// The daemon's listener can bind loopback or the Tailscale address. Until the person chooses addresses, the app uses the Tailscale
// address when it is up, so a phone on the tailnet reaches the same daemon; else loopback.
import { execFile } from 'node:child_process';
import type os from 'node:os';

type Ifaces = ReturnType<typeof os.networkInterfaces>;

const inTailnet = (a: string): boolean => {
  const m = /^100\.(?<b>\d{1,3})\.\d{1,3}\.\d{1,3}$/.exec(a)?.groups?.b;
  return m !== undefined && Number(m) >= 64 && Number(m) <= 127;
};

/** The machine's Tailscale IPv4 address: an address in 100.64.0.0/10 on a `utun*` (macOS) or `tailscale*` interface, as the daemon counts it. */
export function tailscaleAddress(ifaces: Ifaces): string | null {
  for (const [name, list] of Object.entries(ifaces)) {
    if (!/^(utun|tailscale)/.test(name)) continue;
    for (const i of list ?? []) if (i.family === 'IPv4' && inTailnet(i.address)) return i.address;
  }
  return null;
}

/** host:port the daemon's listener binds and the window reaches: HANDLINE_LISTEN if set, else loopback once the person has chosen the
 * addresses devices connect on (the daemon serves those on this port itself), else the Tailscale address, else loopback. */
export function listenAddress(named: string | undefined, ifaces: Ifaces, { port = 7443, chosen = false } = {}): string {
  return named ?? `${(!chosen && tailscaleAddress(ifaces)) || '127.0.0.1'}:${port}`;
}

/** The daemon's door for a window on this machine: loopback on the listener's port, which needs no network and no firewall exception. */
export function windowDaemon(listen: string): string {
  return `ws://127.0.0.1:${listen.slice(listen.lastIndexOf(':') + 1)}/rpc`;
}

/** Whether config.yaml has network_addresses set to something: the person chose the addresses devices connect on. */
export function addressesChosen(configYaml: string): boolean {
  return /^network_addresses:[ \t]*[^\s#]/m.test(configYaml);
}

/** This machine's MagicDNS name (`host.tailnet.ts.net`) out of `tailscale status --json`, or null. Phones allow plain ws:// only for *.ts.net names. */
export function magicDnsName(statusJson: string): string | null {
  try {
    const name = (JSON.parse(statusJson) as { Self?: { DNSName?: unknown } }).Self?.DNSName;
    const n = typeof name === 'string' ? name.replace(/\.$/, '') : '';
    return n.endsWith('.ts.net') ? n : null;
  } catch {
    return null;
  }
}

/** Where the Tailscale command line is: on the PATH, or inside the Mac app. */
export const TAILSCALE_CLIS = ['tailscale', '/Applications/Tailscale.app/Contents/MacOS/Tailscale'];

export const onTailnet = (hostPort: string): boolean => inTailnet(hostPort.split(':')[0] ?? '');

/** `name.ts.net:port` for the listener when Tailscale is up and names this machine, else null (the pairing link then carries the address). */
export async function advertised(listen: string): Promise<string | null> {
  for (const cli of TAILSCALE_CLIS) {
    const out = await new Promise<string>((resolve) =>
      execFile(cli, ['status', '--json'], { timeout: 5000, encoding: 'utf8' }, (err, o) => resolve(err ? '' : o)),
    );
    const name = magicDnsName(out);
    if (name) return `${name}:${listen.split(':')[1] ?? '7443'}`;
  }
  return null;
}

/** The listener's address and advertised name as the network is now; a daemon start asks again, because the Tailscale address can leave
 * while the app runs (another macOS user's sign-in on the same Mac takes it) and the daemon refuses a plain listener on an address gone. */
export async function addressNow(
  listenNow: () => string | undefined,
  name: (listen: string) => Promise<string | null> = advertised,
): Promise<{ listen: string | undefined; advertise: string | null }> {
  const listen = listenNow();
  return { listen, advertise: listen && onTailnet(listen) ? await name(listen) : null };
}
