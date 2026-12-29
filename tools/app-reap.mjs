// Ends and removes what a lease (tools/app-lease.mjs) names, once it is due. Run as `node tools/app-reap.mjs LEASE` it watches that
// one; `sweep` does the same for every lease left on this Mac, which covers a watcher a restart took away. Only what carries a lease
// is ever touched.
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { dispose, sleep } from './app-instance.mjs';
import { IDLE_MS, LEASE, lease, leases, readLease, stopRecording } from './app-lease.mjs';
import { phoneEnd } from './app-phone.mjs';

/** Whether the lease's checkout is gone or it sat idle too long. */
export function due(file, data, now = Date.now()) {
  if (!fs.existsSync(data.top)) return true;
  return now - fs.statSync(file).mtimeMs > (data.idleMs ?? IDLE_MS[data.kind]);
}

/** Ends the recorders of one recording and removes its frames. */
export function endRecording(dir) {
  const data = readLease(path.join(dir, LEASE));
  stopRecording(data?.pid);
  for (const phone of readLease(path.join(dir, 'phones.json')) ?? []) stopRecording(phone.pid);
  if (data && readLease(data.recordFile)?.dir === dir) fs.rmSync(data.recordFile, { force: true });
  fs.rmSync(dir, { recursive: true, force: true });
}

const REAP = {
  app(file, data) {
    // A copy of a scratch folder names the original, which is not this lease's to remove. No port either: by now it may be another's.
    if (data.root !== fs.realpathSync(path.dirname(file))) return;
    dispose({ root: data.root, home: data.home });
    if (readLease(data.stateFile)?.root === data.root) fs.rmSync(data.stateFile, { force: true });
  },
  phone(file, data) {
    phoneEnd(data);
    fs.rmSync(file, { force: true });
  },
  record: (file) => endRecording(path.dirname(file)),
  build: (file) => fs.rmSync(path.dirname(file), { recursive: true, force: true }),
  derived: (file) => fs.rmSync(path.dirname(file), { recursive: true, force: true }),
};

/** Reaps the lease if it is due; true when nothing is left to watch. */
export function reapIfDue(file) {
  const data = readLease(file);
  if (!data) return !fs.existsSync(file); // half written: look again
  if (!REAP[data.kind]) return true; // not a lease
  if (!due(file, data)) return false;
  REAP[data.kind](file, data);
  return true;
}

/** Leases Xcode's derived folder of every checkout of the phone app that is there now; its watcher removes it after the checkout goes.
 *  A folder whose checkout was gone before this first saw it gets no lease, and stays. */
function leaseDerived(derivedData) {
  const suffix = '/apps/phone/ios/Handline.xcworkspace';
  for (const name of fs.existsSync(derivedData) ? fs.readdirSync(derivedData) : []) {
    const dir = path.join(derivedData, name);
    if (!name.startsWith('Handline-') || fs.existsSync(path.join(dir, LEASE))) continue;
    const r = spawnSync('plutil', ['-extract', 'WorkspacePath', 'raw', path.join(dir, 'info.plist')], { encoding: 'utf8' });
    const workspace = r.stdout.trim();
    if (r.status !== 0 || !workspace.endsWith(suffix)) continue;
    const top = workspace.slice(0, -suffix.length);
    if (fs.existsSync(top)) lease(path.join(dir, LEASE), { kind: 'derived', top });
  }
}

/** A leftover that cannot be removed or leased must not stop this run. */
function attempt(what, f) {
  try {
    f();
  } catch (e) {
    console.error(`could not clear ${what}: ${e.message}`);
  }
}

/** Reaps every due lease, then leases Xcode's new derived folders. */
export function sweep(derivedData = path.join(os.homedir(), 'Library/Developer/Xcode/DerivedData')) {
  for (const file of leases()) attempt(file, () => reapIfDue(file));
  attempt(derivedData, () => leaseDerived(derivedData));
}

if (process.argv[1] && fs.realpathSync(process.argv[1]) === import.meta.filename) {
  const file = process.argv[2];
  const tick = Number(process.env.HANDLINE_LEASE_TICK_MS ?? 60_000);
  for (let done = false; !done; ) {
    try {
      done = reapIfDue(file);
    } catch {
      /* still being written to by what was just killed: the next look tries again */
    }
    // Until the next look, only for the lease going: a watcher ends soon after what it watched was removed by another.
    for (let waited = 0; !done && waited < tick && fs.existsSync(file); waited += 200) await sleep(Math.min(200, tick));
  }
}
