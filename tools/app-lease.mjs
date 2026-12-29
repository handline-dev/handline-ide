// What a test run of the app leaves on this Mac carries a lease: a JSON file saying what it is and which checkout made it. A watcher
// of its own (tools/app-reap.mjs), which outlives the run, ends and removes the thing once that checkout is gone or nothing has
// touched the lease for its kind's idle time: a run nobody stopped does not stay.
import { spawn, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const HOUR = 3_600_000;
/** How long each kind may sit untouched. A derived folder of Xcode's goes only with its checkout. */
export const IDLE_MS = { app: 2 * HOUR, phone: 2 * HOUR, record: 2 * HOUR, build: 24 * HOUR, derived: Infinity };
/** The longest one recording runs. */
export const RECORD_MS = HOUR / 2;
/** The lease file inside a leased folder. */
export const LEASE = 'lease.json';

export const readLease = (file) => {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
};

/** SIGINT to the recorder, only if the pid is still one: a pid is reused. */
export function stopRecording(pid) {
  if (!pid) return;
  const command = spawnSync('ps', ['-o', 'command=', '-p', String(pid)], { encoding: 'utf8' }).stdout;
  if (!/record-run|recordVideo/.test(command)) return;
  try {
    process.kill(pid, 'SIGINT');
  } catch {
    /* gone between the two */
  }
}

/** Says the leased thing is in use now. */
export function touch(file) {
  const now = new Date();
  try {
    fs.utimesSync(file, now, now);
  } catch {
    /* reaped already */
  }
}

/** Starts the watcher of a lease; it ends when the file is gone. */
export function watch(file) {
  spawn('node', [path.join(import.meta.dirname, 'app-reap.mjs'), file], { cwd: os.tmpdir(), detached: true, stdio: 'ignore' }).unref();
}

/** A link to every lease, so a sweep finds them whatever temp folder the run that made each had. */
const registry = () => path.join(process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline'), 'app-leases');

/** The lease files there are now; a link to one that is gone is dropped. */
export function leases() {
  const dir = registry();
  return (fs.existsSync(dir) ? fs.readdirSync(dir) : []).flatMap((name) => {
    const link = path.join(dir, name);
    try {
      const file = fs.readlinkSync(link);
      if (fs.existsSync(file)) return [file];
      fs.unlinkSync(link);
    } catch {
      /* another sweep took it */
    }
    return [];
  });
}

/** Writes the lease `data` ({ kind, top, ... }) to file, lists it and watches it. */
export function lease(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(data, null, 2));
  fs.mkdirSync(registry(), { recursive: true });
  try {
    fs.symlinkSync(path.resolve(file), path.join(registry(), createHash('sha256').update(path.resolve(file)).digest('hex').slice(0, 16)));
  } catch (e) {
    if (e.code !== 'EEXIST') throw e;
  }
  watch(file);
}
