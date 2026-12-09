// How the app starts its daemon and pairs with one that comes up late: the parts of own.ts that are not Electron's.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import { daemonEnv, detachedSpawn, exitReason, markPathTimedOut, type Cmd, type Exited, type Owner } from '#src/owner.ts';

/** Starts the daemon on its own: a session of its own (detached), nothing on its stdin and its output in daemon.log, and not waited on,
 * so it keeps running when the app quits. Gives why it exited, from what it wrote to `logFile` since. */
export function spawnDetached(cmd: Cmd, { log, logFile }: { log: number; logFile: string }, home: string): Exited {
  markPathTimedOut(home, { timedOut: !!cmd.pathTimedOut });
  const from = fs.fstatSync(log).size;
  let why: string | null = null;
  const p = spawn(cmd.file, cmd.args, { ...detachedSpawn(log), env: cmd.env ?? daemonEnv(process.env, cmd.path) });
  p.on('error', (e) => {
    why = `Handline service did not start: ${e.message}`;
    fs.writeSync(log, `${new Date().toISOString()} app: ${why}\n`);
  });
  p.on('exit', (code, signal) => (why ??= exitReason(loggedSince(logFile, from), code, signal)));
  p.unref();
  return () => why;
}

/** What a log holds from `from` on, at most its last 64 KB. */
function loggedSince(file: string, from: number): string {
  try {
    const fd = fs.openSync(file, 'r');
    try {
      const start = Math.max(from, fs.fstatSync(fd).size - 65_536);
      const buf = Buffer.alloc(Math.max(0, fs.fstatSync(fd).size - start));
      fs.readSync(fd, buf, 0, buf.length, start);
      return buf.toString('utf8');
    } finally {
      fs.closeSync(fd);
    }
  } catch {
    return '';
  }
}

/** Pairs with a daemon that comes up after ready() gave up on it (slow, or started again from elsewhere), then tells who listens. */
export class LatePair {
  paired = false;
  pairing = false;
  private listeners: (() => void)[] = [];
  /** `pair` says whether it paired; one that did not is tried again at the next change to running. */
  constructor(owner: Owner, due: () => boolean, pair: () => Promise<boolean>) {
    owner.onChange(() => {
      if (owner.state !== 'running' || !due() || this.paired || this.pairing) return;
      this.pairing = true;
      void pair()
        .then((ok) => {
          this.paired = ok;
          if (ok) for (const f of this.listeners) f();
        })
        .finally(() => (this.pairing = false));
    });
  }
  on(f: () => void): void {
    this.listeners.push(f);
  }
}
