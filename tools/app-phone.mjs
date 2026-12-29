// A person's iPhone in the bench of tools/app.mjs: an iPhone simulator of its own, booted for one name, with the phone app of this checkout
// installed, and filmed with simctl next to that person's Mac app. The phone reaches the account server from the invite link it is given
// (the link carries the server), so nothing here sets one. A test simulator is created and deleted by name, never one somebody else holds.
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { CHROME, FFMPEG } from './app-bench.mjs';
import { sleep } from './app-instance.mjs';
import { stopRecording } from './app-lease.mjs';

const DEVICE_TYPE = process.env.HANDLINE_BENCH_PHONE_TYPE ?? 'com.apple.CoreSimulator.SimDeviceType.iPhone-17';
const RUNTIME = process.env.HANDLINE_BENCH_PHONE_RUNTIME ?? 'com.apple.CoreSimulator.SimRuntime.iOS-27-2';
const COLUMN_WIDTH = 360;
const STRIP = 28;

const simctl = (...args) => {
  const r = spawnSync('xcrun', ['simctl', ...args], { encoding: 'utf8' });
  if (r.status !== 0) throw new Error(`simctl ${args[0]} failed: ${r.stderr.trim()}`);
  return r.stdout.trim();
};

/** The state file of a person's phone: its own folder, so the Mac instances of a worktree never read it as theirs. */
export const phoneStateFile = (stateDir, worktree, name) => path.join(stateDir, 'phones', `${worktree}--${name}.json`);

/** The bundle id of a built phone app. */
export function bundleIdOf(app) {
  const r = spawnSync('/usr/libexec/PlistBuddy', ['-c', 'Print :CFBundleIdentifier', path.join(app, 'Info.plist')], { encoding: 'utf8' });
  if (r.status !== 0) throw new Error(`${app} is not a built app (no Info.plist)`);
  return r.stdout.trim();
}

/** Builds the phone app of this checkout for the simulator, as a Release build that carries its own JavaScript (no Metro); returns the .app.
 *  The simulator signs it to run locally, with no account: an unsigned app cannot use the Keychain and never gets past Retry. */
export function buildPhoneApp(top, derived) {
  const ios = path.join(top, 'apps/phone/ios');
  if (!fs.existsSync(path.join(ios, 'Handline.xcworkspace')))
    throw new Error('apps/phone/ios is missing: pnpm --dir apps/phone run prebuild');
  const args = ['-workspace', 'Handline.xcworkspace', '-scheme', 'Handline', '-configuration', 'Release', '-sdk', 'iphonesimulator'];
  const r = spawnSync(
    'xcodebuild',
    [...args, '-destination', 'generic/platform=iOS Simulator', '-derivedDataPath', derived, 'build'],
    {
      cwd: ios,
      stdio: ['ignore', 2, 2],
    },
  );
  if (r.status !== 0) throw new Error('the phone app did not build');
  return path.join(derived, 'Build/Products/Release-iphonesimulator/Handline.app');
}

/** Boots a simulator made for this person, installs the app and starts it; returns the state to keep. */
export async function phoneStart({ name, app, owner, created }) {
  const udid = simctl('create', `bench-${name}`, DEVICE_TYPE, RUNTIME);
  try {
    created({ name, udid, owner, recorder: null }); // leased before the slow steps: a run cut off in them leaves nothing unlisted
    simctl('boot', udid);
    simctl('bootstatus', udid, '-b');
    simctl('install', udid, app);
    const bundle = bundleIdOf(app);
    simctl('launch', udid, bundle);
    spawnSync('open', ['-a', 'Simulator', '--args', '-CurrentDeviceUDID', udid]);
    return { name, udid, bundle, owner, recorder: null };
  } catch (e) {
    spawnSync('xcrun', ['simctl', 'delete', udid]);
    throw e;
  }
}

/** Shuts the person's simulator down and deletes it. */
export function phoneEnd(state) {
  stopRecording(state.recorder);
  spawnSync('xcrun', ['simctl', 'shutdown', state.udid]);
  spawnSync('xcrun', ['simctl', 'delete', state.udid]);
}

/** Starts filming the person's simulator into dir; returns its pid and first-frame time. */
export async function phoneRecordStart(state, dir) {
  const child = spawn(
    'xcrun',
    ['simctl', 'io', state.udid, 'recordVideo', '--codec=h264', '--force', path.join(dir, `phone-${state.name}.mov`)],
    {
      stdio: ['ignore', 'ignore', 'pipe'],
      detached: true,
    },
  );
  const started = await new Promise((resolve, reject) => {
    let output = '';
    child.stderr.on('data', (chunk) => {
      output += chunk;
      if (output.includes('Recording started')) resolve(Date.now());
    });
    child.once('error', reject);
    child.once('exit', () => reject(new Error(`phone recording failed: ${output.trim()}`)));
  });
  child.stderr.unref();
  child.unref();
  return { pid: child.pid, started };
}

/** Ends the filming and waits for the movie to be written. */
export async function phoneRecordStop(pid, file) {
  stopRecording(pid); // simctl finishes the movie on an interrupt
  for (let i = 0; i < 100; i++) {
    await sleep(200);
    try {
      process.kill(pid, 0);
    } catch {
      return;
    }
  }
  throw new Error(`the movie ${file} was not finished`);
}

/** A name strip as a picture (Chrome draws it, ffmpeg here has no text filter). */
function stripPicture(text, file) {
  const html = `<body style="margin:0;display:flex;align-items:center;padding:0 12px;height:${STRIP}px;background:#1c1c1e;color:#fff;font:600 15px -apple-system,sans-serif">${text.replace(/[<&]/g, '')}`;
  const r = spawnSync(
    CHROME,
    [
      '--headless=new',
      '--disable-gpu',
      `--screenshot=${file}`,
      `--window-size=${COLUMN_WIDTH},${STRIP}`,
      `data:text/html,${encodeURIComponent(html)}`,
    ],
    {
      stdio: 'ignore',
    },
  );
  if (r.status !== 0 || !fs.existsSync(file)) throw new Error('the name strip was not drawn');
}

/** Adds each person's phone movie to the Mac video as a column on the right, under a name strip; returns nothing, writes out. */
export function joinPhones(dir, macVideo, phones, out, height) {
  const meta = JSON.parse(fs.readFileSync(path.join(dir, 'meta.json'), 'utf8'));
  const inputs = ['-i', macVideo];
  const filters = [];
  const columns = [];
  phones.forEach((p, i) => {
    const strip = path.join(dir, `phone-strip-${p.name}.png`);
    stripPicture(`${p.name} · iPhone`, strip);
    inputs.push('-loop', '1', '-framerate', '10', '-i', strip, '-i', path.join(dir, `phone-${p.name}.mov`));
    const stripIn = 1 + i * 2;
    const movieIn = 2 + i * 2;
    filters.push(`[${stripIn}:v]scale=${COLUMN_WIDTH}:${STRIP},setsar=1[s${i}]`);
    const offset = (p.started - meta.started) / 1000;
    const align = offset >= 0 ? `setpts=PTS-STARTPTS,tpad=start_mode=clone:start_duration=${offset}` : `trim=start=${-offset},setpts=PTS-STARTPTS`;
    filters.push(
      `[${movieIn}:v]${align},scale=${COLUMN_WIDTH}:${height - STRIP}:force_original_aspect_ratio=decrease,pad=${COLUMN_WIDTH}:${height - STRIP}:(ow-iw)/2:0:#1c1c1e,setsar=1[m${i}]`,
    );
    filters.push(`[s${i}][m${i}]vstack=inputs=2[p${i}]`);
    columns.push(`[p${i}]`);
  });
  filters.push(`[0:v]${columns.join('')}hstack=inputs=${phones.length + 1},format=yuv420p[out]`);
  const r = spawnSync(
    FFMPEG,
    [
      '-y',
      '-v',
      'error',
      ...inputs,
      '-filter_complex',
      filters.join(';'),
      '-map',
      '[out]',
      '-t',
      String(meta.seconds),
      '-r',
      '10',
      out,
    ],
    {
      encoding: 'utf8',
    },
  );
  if (r.status !== 0) throw new Error(`ffmpeg failed: ${r.stderr}`);
}
