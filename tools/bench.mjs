#!/usr/bin/env node
// Runs a recorded scenario with isolated named apps and a local account server.
// A run has one shared LAN: devices on it use their own ports on IPv6 loopback.
import { spawn, execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { setTimeout as sleep } from 'node:timers/promises';
import { createInterface } from 'node:readline/promises';
import { devices } from './bench/devices.mjs';
import { expectations } from './bench/expect.mjs';
import { beginRun, ownerIsRunning, preflight, saveRun, serverEnv } from './bench/run-state.mjs';
import { isMissing } from './bench/results.mjs';
import { finishRun } from './bench/cleanup.mjs';
import { LEASE, readLease, touch } from './app-lease.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const scratch = path.join(root, '.bench');
const server = path.join(scratch, 'server');
const bin = path.join(scratch, 'bin');
const manifestFile = path.join(scratch, 'run.json');
const stateDir = path.join(process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline'), 'app-instances');
const stateFile = (name) => path.join(stateDir, `${path.basename(root)}--${name}.json`);
const args = process.argv.slice(2);
const option = (name, fallback) => {
  const index = args.indexOf(name);
  if (index < 0) return fallback;
  if (!args[index + 1] || args[index + 1].startsWith('--')) throw new Error(`${name} needs a value`);
  return args[index + 1];
};
const run = (file, argv, opts = {}) => execFileSync(file, argv, { cwd: root, stdio: 'inherit', ...opts });
const reason = (error) => String(error?.message ?? error).replace(/\s+/g, ' ').slice(0, 500);

async function localServer(sha, onStart) {
  fs.mkdirSync(server, { recursive: true });
  const source = path.join(server, sha);
  const part = `${source}.part`;
  if (!fs.existsSync(source)) {
    fs.rmSync(part, { recursive: true, force: true });
    fs.mkdirSync(part);
    const archive = spawn('git', ['archive', sha], { cwd: root, stdio: ['ignore', 'pipe', 'inherit'] });
    const unpack = spawn('tar', ['-x', '-C', part], { stdio: ['pipe', 'inherit', 'inherit'] });
    archive.stdout.pipe(unpack.stdin);
    const exited = (child) => new Promise((resolve, reject) => {
      child.once('error', reject);
      child.once('exit', (code) => code === 0 ? resolve() : reject(new Error(`process exited ${code}`)));
    });
    await Promise.all([exited(archive), exited(unpack)]);
    fs.renameSync(part, source);
  }
  run('pnpm', ['install', '--ignore-workspace', '--frozen-lockfile'], { cwd: source });
  run('pnpm', ['install', '--ignore-workspace', '--frozen-lockfile'], { cwd: path.join(source, 'apps/site') });
  const log = path.join(scratch, 'server.log');
  const out = fs.openSync(log, 'w');
  const child = spawn(path.join(source, 'scripts/bench-local.sh'), [], { cwd: source, env: serverEnv(scratch), stdio: ['ignore', out, out], detached: true });
  onStart(child, source);
  fs.closeSync(out);
  let failure;
  child.once('exit', (code) => { failure = `local server exited ${code}`; });
  for (let attempt = 0; attempt < 180; attempt++) {
    if (failure) {
      throw new Error(failure);
    }
    const output = fs.readFileSync(log, 'utf8');
    const base = output.match(/^BASE_URL=(.+)$/m)?.[1]?.trim();
    const keyFile = output.match(/^BENCH_KEY_FILE=(.+)$/m)?.[1]?.trim();
    const site = output.match(/^SITE_URL=(.+)$/m)?.[1]?.trim();
    if (base && keyFile && site) {
      try {
        await fetch(base);
        const siteReady = await fetch(site);
        if (!siteReady.ok) throw new Error('site is starting');
        return { child, base, keyFile, site };
      } catch { /* still starting */ }
    }
    await sleep(1000);
  }
  throw new Error('local server did not become ready');
}

export async function main(scenario) {
  if (args[0] !== 'run' || !args[1]) throw new Error('usage: node tools/bench.mjs run SCENARIO --record FILE [--step] [--keep] [--server-ref REF]');
  const recording = option('--record');
  if (!recording) throw new Error('--record needs an output file');
  const manifest = beginRun(manifestFile);
  // While this run lives, its devices are in use however long no app.mjs command reaches them.
  const inUse = setInterval(() => {
    for (const device of readLease(manifestFile)?.devices ?? []) {
      touch(path.join(path.dirname(device.home), LEASE));
      touch(path.join(stateDir, 'phones', `${path.basename(root)}--${device.name}.json`));
    }
  }, 60_000);
  inUse.unref();
  let local;
  let runId;
  let recordingStarted = false;
  let cleanupError;
  let runError;
  const started = [];
  const app = (...argv) => run('node', ['tools/app.mjs', ...argv]);
  let stepNumber = 0;
  const diagnosticFailures = [];
  const step = async (description, action) => {
    const number = ++stepNumber;
    let result;
    try { result = await action(); } catch (error) {
      throw new Error(`FAIL step ${number} "${description}": ${reason(error)}`, { cause: error });
    }
    console.log(`PASS step ${number} "${description}"`);
    await sleep(2000);
    if (args.includes('--step')) {
      const input = createInterface({ input: process.stdin, output: process.stdout });
      await input.question('Press Enter to continue. ');
      input.close();
    }
    return result;
  };
  step.notBuilt = async (description, what, action) => {
    try { return await step(description, action); } catch (error) {
      if (!isMissing(error.cause)) throw error;
      console.log(`NOT BUILT step ${stepNumber} "${description}": ${what}: ${reason(error.cause ?? error)}`);
    }
  };
  step.privacy = async (description, what, built, action) => {
    if (await built()) return step(description, action);
    console.log(`NOT BUILT step ${++stepNumber} "${description}": ${what}`);
  };
  step.diagnostic = async (description, action) => {
    try { await step(description, action); } catch (error) {
      diagnosticFailures.push(error.message);
      console.log(error.message);
    }
  };
  try {
    preflight(stateDir, path.basename(root));
    const ref = option('--server-ref', 'bench-server-src');
    const serverSha = execFileSync('git', ['rev-parse', '--verify', `${ref}^{commit}`], { cwd: root, encoding: 'utf8' }).trim();
    if (!/^[a-f0-9]{40}$/.test(serverSha)) throw new Error('invalid server commit');
    const appSha = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim();
    console.log(`App ${appSha}; server ${serverSha}`);
    local = await localServer(serverSha, (child, source) => {
      local = { child };
      Object.assign(manifest, { serverPid: child.pid, serverDir: source });
      saveRun(manifestFile, manifest);
    });
    Object.assign(manifest, { base: local.base, keyFile: local.keyFile });
    saveRun(manifestFile, manifest);
    const key = fs.readFileSync(local.keyFile, 'utf8').trim();
    const api = async (method, route, body) => {
      const result = await fetch(`${local.base}${route}`, {
        method, headers: { authorization: `Bearer ${key}`, 'content-type': 'application/json' },
        ...(body === undefined ? {} : { body: JSON.stringify(body) }),
      });
      if (!result.ok) throw new Error(`bench ${method} ${route} returned ${result.status}`);
      return result.status === 204 ? null : result.json();
    };
    runId = (await api('POST', '/bench/runs')).run;
    manifest.runId = runId;
    saveRun(manifestFile, manifest);
    for (const person of scenario.people) await api('POST', `/bench/runs/${runId}/people`, person);
    run('tools/build-bench.sh', [bin]);
    for (const [index, device] of scenario.devices.entries()) {
      if (fs.existsSync(stateFile(device.name))) throw new Error(`${device.name} already has an instance; stop it before this run`);
      try {
        app('start', '--name', device.name, '--slot', String(index), '--slots', String(scenario.devices.length), '--account-server', local.base,
          '--bench-bin', bin, '--bench-addresses', device.network === 'lan' ? '::1' : '', '--bench-run', '--keep-on-error', ...(index ? ['--no-build'] : []));
      } finally {
        if (fs.existsSync(stateFile(device.name))) started.push({ name: device.name, home: JSON.parse(fs.readFileSync(stateFile(device.name), 'utf8')).home });
        manifest.devices = started;
        saveRun(manifestFile, manifest);
      }
    }
    app('record', 'start', '--bench-run');
    recordingStarted = true;
    const recordFile = path.join(stateDir, `${path.basename(root)}.record.json`);
    if (fs.existsSync(recordFile)) manifest.recordingPid = JSON.parse(fs.readFileSync(recordFile, 'utf8')).pid;
    saveRun(manifestFile, manifest);
    let boardName = scenario.devices.find((entry) => entry.board)?.name ?? scenario.devices[0].name;
    const device = devices(scenario.devices, stateFile, app, bin, local.base, () => device(boardName));
    const board = (name) => { device(name); boardName = name; };
    const person = (name) => {
      if (!scenario.people.some((entry) => entry.name === name)) throw new Error(`unknown person ${name}`);
      return { name, signInNext: () => api('POST', `/bench/runs/${runId}/next`, { name }) };
    };
    await scenario.run({ app, api, base: local.base, site: local.site, runId, step, root, device, person, board, expect: expectations(device) });
    if (diagnosticFailures.length) throw new Error(diagnosticFailures.join('\n'));
  } catch (error) {
    runError = error;
  } finally {
    if (recordingStarted) {
      try { app('record', 'stop', '--out', path.resolve(recording)); } catch (error) { cleanupError = error; }
    }
    const finished = await finishRun(started, !!runError || !!cleanupError || args.includes('--keep'),
      (device, keepHome) => app('stop', '--name', device.name, ...(keepHome ? ['--keep-home'] : [])), async () => {
        if (!local || !runId) return;
        const key = fs.readFileSync(local.keyFile, 'utf8').trim();
        const result = await fetch(`${local.base}/bench/runs/${runId}`, { method: 'DELETE', headers: { authorization: `Bearer ${key}` } });
        if (!result.ok) throw new Error(`server returned ${result.status}`);
      });
    cleanupError ??= finished.failure;
    const keep = finished.keep;
    if (keep) {
      for (const device of started) {
        const clusters = `${device.home}-clusters`;
        const logs = [path.join(path.dirname(device.home), 'data', 'daemon.log')];
        if (fs.existsSync(clusters)) for (const id of fs.readdirSync(clusters)) {
          const log = path.join(clusters, id, 'daemon.log');
          if (fs.existsSync(log)) logs.push(log);
        }
        console.log(`${device.name}: home ${device.home}; daemon logs ${logs.join(', ')}`);
      }
    }
    if (keep && local && runId) {
      const recordFile = path.join(stateDir, `${path.basename(root)}.record.json`);
      const recordingPid = fs.existsSync(recordFile) ? JSON.parse(fs.readFileSync(recordFile, 'utf8')).pid : null;
      Object.assign(manifest, { status: cleanupError ? 'cleanup-failed' : 'kept', devices: started, recordingPid });
      saveRun(manifestFile, manifest);
      local.child.unref();
      console.log(`Server run ${runId} kept; node tools/bench.mjs clean disposes it.`);
    }
    if (local && (!keep || !runId)) {
      try { process.kill(-local.child.pid, 'SIGTERM'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
      local.child.unref();
    }
    if (!keep || !runId) fs.rmSync(manifestFile, { force: true });
  }
  if (runError) {
    if (cleanupError) console.error(`Cleanup: ${cleanupError.message}`);
    throw runError;
  }
  if (cleanupError) throw cleanupError;
}

async function cli() {
  if (args[0] === 'list') {
    for (const file of fs.readdirSync(path.join(root, 'tools/scenarios')).filter((file) => file.endsWith('.mjs')).sort()) console.log(file.slice(0, -4));
    return;
  }
  if (args[0] === 'clean') {
    if (fs.existsSync(manifestFile)) {
      const kept = JSON.parse(fs.readFileSync(manifestFile, 'utf8'));
      if (ownerIsRunning(kept)) throw new Error('the bench run is still active');
      if (kept.runId) {
      const key = fs.readFileSync(kept.keyFile, 'utf8').trim();
      const result = await fetch(`${kept.base}/bench/runs/${kept.runId}`, { method: 'DELETE', headers: { authorization: `Bearer ${key}` } });
      if (!result.ok && result.status !== 404) throw new Error(`server returned ${result.status}`);
      }
      for (const device of kept.devices) {
        const file = stateFile(device.name);
        if (!fs.existsSync(file)) continue;
        const state = JSON.parse(fs.readFileSync(file, 'utf8'));
        if ((!state.kept && !['running', 'cleanup-failed'].includes(kept.status)) || state.home !== device.home) throw new Error(`${device.name} no longer names the kept instance`);
        run('node', ['tools/app.mjs', 'stop', '--name', device.name]);
      }
      let command = '';
      if (kept.serverPid) {
        try { command = execFileSync('ps', ['-p', String(kept.serverPid), '-o', 'command='], { encoding: 'utf8' }).trim(); } catch { /* already stopped */ }
        if (command && !command.includes(path.join(kept.serverDir, 'scripts/bench-local.sh'))) throw new Error('server pid no longer names the bench server');
        if (command) process.kill(-kept.serverPid, 'SIGTERM');
      }
      const recordFile = path.join(stateDir, `${path.basename(root)}.record.json`);
      if (kept.recordingPid && fs.existsSync(recordFile)) {
        const recording = JSON.parse(fs.readFileSync(recordFile, 'utf8'));
        if (recording.pid !== kept.recordingPid) throw new Error('the recording no longer names the kept run');
        run('node', ['tools/app.mjs', 'record', 'discard']);
      }
      fs.rmSync(manifestFile);
    }
    return;
  }
  if (!/^[a-z][a-z0-9-]*$/.test(args[1] ?? '')) throw new Error('usage: node tools/bench.mjs run SCENARIO --record FILE');
  await main(await import(`./scenarios/${args[1]}.mjs`));
}
cli().catch((error) => { console.error(error.message); process.exitCode = 1; });
