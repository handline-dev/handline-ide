#!/usr/bin/env node
// Runs a recorded scenario with isolated named apps and a local account server.
import { spawn, execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { setTimeout as sleep } from 'node:timers/promises';
import { createInterface } from 'node:readline/promises';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const scratch = path.join(root, '.bench');
const server = path.join(scratch, 'server');
const bin = path.join(scratch, 'bin');
const args = process.argv.slice(2);
const option = (name, fallback) => {
  const index = args.indexOf(name);
  if (index < 0) return fallback;
  if (!args[index + 1] || args[index + 1].startsWith('--')) throw new Error(`${name} needs a value`);
  return args[index + 1];
};
const run = (file, argv, opts = {}) => execFileSync(file, argv, { cwd: root, stdio: 'inherit', ...opts });

async function localServer(ref) {
  fs.mkdirSync(server, { recursive: true });
  const archive = spawn('git', ['archive', ref], { cwd: root, stdio: ['ignore', 'pipe', 'inherit'] });
  const unpack = spawn('tar', ['-x', '-C', server], { stdio: ['pipe', 'inherit', 'inherit'] });
  archive.stdout.pipe(unpack.stdin);
  const exited = (child) => new Promise((resolve, reject) => {
    child.once('error', reject);
    child.once('exit', (code) => code === 0 ? resolve() : reject(new Error(`process exited ${code}`)));
  });
  await Promise.all([exited(archive), exited(unpack)]);
  run('pnpm', ['install', '--ignore-workspace', '--frozen-lockfile'], { cwd: server });
  run('pnpm', ['install', '--ignore-workspace', '--frozen-lockfile'], { cwd: path.join(server, 'apps/site') });
  const child = spawn(path.join(server, 'scripts/bench-local.sh'), [], { cwd: server, stdio: ['ignore', 'pipe', 'pipe'], detached: true });
  let output = '';
  child.stdout.on('data', (chunk) => { output += chunk; });
  child.stderr.on('data', (chunk) => { output += chunk; });
  let failure;
  child.once('exit', (code) => { failure = `local server exited ${code}`; });
  for (let attempt = 0; attempt < 180; attempt++) {
    if (failure) {
      child.stdout.destroy();
      child.stderr.destroy();
      throw new Error(failure);
    }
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
  process.kill(-child.pid, 'SIGTERM');
  throw new Error('local server did not become ready');
}

export async function main(scenario) {
  if (args[0] !== 'run' || args[1] !== 'invite-join') throw new Error('usage: node tools/bench.mjs run invite-join --record FILE [--step] [--server-ref REF]');
  const recording = option('--record');
  if (!recording) throw new Error('--record needs an output file');
  const ref = option('--server-ref', 'bench-server-src');
  const serverSha = execFileSync('git', ['rev-parse', ref], { cwd: root, encoding: 'utf8' }).trim();
  const appSha = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim();
  console.log(`App ${appSha}; server ${serverSha}`);
  let local;
  let runId;
  let recordingStarted = false;
  let cleanupError;
  let runError;
  const app = (...argv) => run('node', ['tools/app.mjs', ...argv]);
  const step = async (description, action) => {
    const result = await action();
    console.log(description);
    await sleep(2000);
    if (args.includes('--step')) {
      const input = createInterface({ input: process.stdin, output: process.stdout });
      await input.question('Press Enter to continue. ');
      input.close();
    }
    return result;
  };
  try {
    local = await localServer(ref);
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
    await api('POST', `/bench/runs/${runId}/people`, { name: 'ana', plan: 'active' });
    await api('POST', `/bench/runs/${runId}/people`, { name: 'ben' });
    run('tools/build-bench.sh', [bin]);
    run('tools/build-hl.sh', []);
    app('start', '--name', 'Ana', '--account-server', local.base, '--bench-bin', bin, '--bench-addresses', '');
    app('start', '--name', 'Ben', '--account-server', local.base, '--bench-bin', bin, '--bench-addresses', '', '--no-build');
    app('record', 'start');
    recordingStarted = true;
    await scenario({ app, api, base: local.base, site: local.site, runId, step, root });
    const counts = await api('GET', `/bench/runs/${runId}/signins`);
    if (counts.signins.ben !== 1) throw new Error(`Ben signed in ${counts.signins.ben} times, expected one`);
  } catch (error) {
    runError = error;
  } finally {
    if (recordingStarted) {
      try { app('record', 'stop', '--out', path.resolve(recording)); } catch (error) { cleanupError = error; }
    }
    try { app('stop', '--all'); } catch { /* report the original failure */ }
    if (local && runId) {
      try {
        const key = fs.readFileSync(local.keyFile, 'utf8').trim();
        const result = await fetch(`${local.base}/bench/runs/${runId}`, { method: 'DELETE', headers: { authorization: `Bearer ${key}` } });
        if (!result.ok) throw new Error(`server returned ${result.status}`);
      } catch (error) { cleanupError ??= error; }
    }
    if (local) {
      try { process.kill(-local.child.pid, 'SIGTERM'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
      local.child.stdout.destroy();
      local.child.stderr.destroy();
      local.child.unref();
    }
  }
  if (runError) {
    if (cleanupError) console.error(`Cleanup: ${cleanupError.message}`);
    throw runError;
  }
  if (cleanupError) throw cleanupError;
}

const { inviteJoin } = await import('./scenarios/invite-join.mjs');
main(inviteJoin).catch((error) => { console.error(error.message); process.exitCode = 1; });
