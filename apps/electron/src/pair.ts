// The app pairs itself: it is the founder's own process, so it proves the founder key to the daemon's local socket, asks for a code,
// and trades the code for a device token on a second connection. The key is read here, used for those two calls and dropped: it is
// never logged, never handed to the page and never stored again. Only the device token is kept.
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { PROTOCOL, type Transport } from '@handline/client';

/** The founder's key file in the protected store (handline/infra/protected.py: one folder per home, named by its path). */
/** The daemon names the folder by the home's real path (a symlinked temp folder included). */
const realpath = (p: string): string => {
  try {
    return fs.realpathSync(p);
  } catch {
    return path.resolve(p);
  }
};

/** The home's folder in the protected store. */
export const protectedDir = (userHome: string, home: string): string =>
  path.join(userHome, '.config', 'handline', 'protected', realpath(home).replace(/[^A-Za-z0-9]/g, '-'));

export function founderKeyFile(userHome: string, home: string): string {
  return path.join(protectedDir(userHome, home), 'founder-keys', 'key');
}

/** The device token of the app on data folder `data`, beside the founder key, in the folder agent sessions are refused a read of: one
 * per data folder, so a dev instance on its own (HANDLINE_DATA) stays its own device. */
export const deviceTokenFile = (userHome: string, home: string, data: string): string => {
  const of = createHash('sha256').update(path.resolve(data)).digest('hex').slice(0, 12);
  return path.join(protectedDir(userHome, home), 'founder-keys', `device-${of}`);
};

export interface PairDeps {
  /** The founder key, or null while there is none (the daemon has not run yet). */
  readKey(): string | null;
  /** A connection to the daemon's local socket. */
  open(): Promise<Transport>;
  name: string;
}

export interface Kept {
  token: string;
  device: string;
}

/** A kept token; `memoryOnly` when no page ever wrote it to its storage: one without it may lie there, and is replaced. */
type Filed = Kept & { memoryOnly?: boolean };

export class NoFounderKey extends Error {
  constructor() {
    super('your key is not there yet');
  }
}

export interface Reply {
  result?: Record<string, unknown>;
  error?: { message: string; data?: { reason?: string } };
}

/** One call on a fresh connection, then it closes. */
export async function once(open: () => Promise<Transport>, calls: [string, Record<string, unknown>][]): Promise<Reply> {
  const t = await open();
  try {
    let last: Reply = {};
    let id = 0;
    for (const [method, params] of calls) {
      last = await new Promise<Reply>((ok, fail) => {
        const timer = setTimeout(() => fail(new Error(`${method}: Handline service did not answer`)), 10_000);
        t.onmessage = (m) => {
          clearTimeout(timer);
          ok(JSON.parse(m) as Reply);
        };
        t.onclose = () => {
          clearTimeout(timer);
          fail(new Error(`${method}: Handline service closed the connection`));
        };
        t.send(JSON.stringify({ jsonrpc: '2.0', id: ++id, method, params }));
      });
      if (last.error) throw new Error(`${method}: ${last.error.data?.reason ?? last.error.message}`);
    }
    return last;
  } finally {
    t.onclose = null;
    t.close();
  }
}

const rid = () => `app-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;

/** Pairs this computer and returns its device token. Throws NoFounderKey when the daemon has not made the key yet. */
export async function pairSelf(d: PairDeps, replaces?: string): Promise<Kept> {
  const key = d.readKey();
  if (!key) throw new NoFounderKey();
  const paired = await once(d.open, [
    ['hello', { client: 'electron-pair', protocol: PROTOCOL, key }],
    ['device.pair', { name: d.name, request_id: rid() }],
  ]);
  const code = paired.result?.code;
  if (typeof code !== 'string') throw new Error('device.pair gave no code'); // copy-ok: the method's name
  const redeemed = await once(d.open, [['device.redeem', { code, name: d.name, request_id: rid(), ...(replaces ? { replaces } : {}) }]]);
  const { token, device } = redeemed.result ?? {};
  if (typeof token !== 'string' || typeof device !== 'string') throw new Error('device.redeem gave no token');
  return { token, device };
}

/** Whether the daemon still lists this device (a revoked one is gone). Null when it could not ask. */
export async function stillPaired(d: PairDeps, device: string): Promise<boolean | null> {
  const key = d.readKey();
  if (!key) return null;
  try {
    const r = await once(d.open, [
      ['hello', { client: 'electron-pair', protocol: PROTOCOL, key }],
      ['devices.list', {}],
    ]);
    const list = r.result?.devices;
    return Array.isArray(list) ? list.some((x) => (x as { id?: string }).id === device) : null;
  } catch {
    return null;
  }
}

/** The kept token: one small file, readable by this user only. */
export class TokenFile {
  private file: string;
  constructor(file: string) {
    this.file = file;
  }
  read(): Filed | null {
    try {
      const v = JSON.parse(fs.readFileSync(this.file, 'utf8')) as Partial<Filed>;
      if (typeof v.token !== 'string' || typeof v.device !== 'string') return null;
      return { token: v.token, device: v.device, ...(v.memoryOnly === true && { memoryOnly: true }) };
    } catch {
      return null;
    }
  }
  write(k: Filed): void {
    fs.mkdirSync(path.dirname(this.file), { recursive: true, mode: 0o700 });
    const tmp = `${this.file}.${process.pid}.tmp`;
    fs.writeFileSync(tmp, JSON.stringify(k), { mode: 0o600 });
    fs.renameSync(tmp, this.file);
  }
  /** Takes the token an older app kept at `old`, a plain file any agent session could read, unless one is kept here; then deletes it. */
  adopt(old: string): void {
    const was = new TokenFile(old).read();
    if (was && !this.read()) this.write({ token: was.token, device: was.device });
    fs.rmSync(old, { force: true });
  }
}

/** The token to hand the page: the kept one while the daemon still lists it, else a new pairing, in
 * place of the kept one, whose token dies. Retries while the daemon makes its key. */
export async function ensureToken({
  d,
  file,
  wait,
  tries = 30,
  refused = false,
}: {
  d: PairDeps;
  file: TokenFile;
  wait: (ms: number) => Promise<void>;
  tries?: number;
  refused?: boolean;
}): Promise<string> {
  const kept = file.read();
  if (kept?.memoryOnly && !refused && (await stillPaired(d, kept.device)) !== false) return kept.token;
  for (let i = 1; ; i++) {
    try {
      const k = await pairSelf(d, kept?.device);
      file.write({ ...k, memoryOnly: true });
      return k.token;
    } catch (e) {
      if (!(e instanceof NoFounderKey) || i >= tries) throw e;
      await wait(1000);
    }
  }
}
