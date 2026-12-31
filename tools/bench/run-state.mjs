import fs from 'node:fs';
import path from 'node:path';

export function preflight(stateDir, worktree) {
  const instances = fs.existsSync(stateDir) ? fs.readdirSync(stateDir).filter((file) => file.startsWith(`${worktree}--`) && file.endsWith('.json')) : [];
  const phonesDir = path.join(stateDir, 'phones');
  const phones = fs.existsSync(phonesDir) ? fs.readdirSync(phonesDir).filter((file) => file.startsWith(`${worktree}--`)) : [];
  if (instances.length || phones.length || fs.existsSync(path.join(stateDir, `${worktree}.record.json`))) {
    throw new Error('another named instance or recording exists in this worktree');
  }
}

// wrangler dev binds a service by Worker name through a registry all of a user's servers share: beside another bench server,
// this one's relay asks that one's account Worker for its key and refuses every token. Each server gets a registry of its own.
export function serverEnv(dir) {
  return { ...process.env, WRANGLER_REGISTRY_PATH: fs.mkdtempSync(path.join(dir, 'registry-')) };
}

export function beginRun(file) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const state = { owner: process.pid, status: 'running', devices: [] };
  try { fs.writeFileSync(file, JSON.stringify(state), { flag: 'wx', mode: 0o600 }); }
  catch (error) {
    if (error.code === 'EEXIST') throw new Error('a bench run exists; clean it before starting another');
    throw error;
  }
  return state;
}

export function saveRun(file, state) {
  const temporary = `${file}.${process.pid}.part`;
  fs.writeFileSync(temporary, JSON.stringify(state), { mode: 0o600 });
  fs.renameSync(temporary, file);
}

export function ownerIsRunning(state) {
  if (state.status !== 'running' || !Number.isInteger(state.owner) || state.owner <= 0) return false;
  try { process.kill(state.owner, 0); return true; }
  catch (error) { if (error.code === 'ESRCH') return false; throw error; }
}
