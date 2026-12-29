import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { writeApp } from '#src/app-state.ts';
import { AutoUpdate } from '#src/auto-update.ts';
import { SettingsFile } from '#src/mode.ts';
import { Follow } from '#src/pkg-follow.ts';
import { Install } from '#src/pkg-install.ts';
import { UpdateFlow } from '#src/update-flow.ts';

const dirs: string[] = [];
after(() => dirs.forEach((dir) => fs.rmSync(dir, { recursive: true, force: true })));

function mac() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'auto-update-'));
  dirs.push(dir);
  const file = new SettingsFile(path.join(dir, 'settings.json'));
  const state = { window: false };
  const auto = new AutoUpdate(file, file.read(), { windowOpen: () => state.window });
  return { dir, file, auto, state };
}

test('an update starts by itself only with the switch on and no window open; the switch is on unless turned off, and kept', () => {
  const { file, auto, state } = mac();
  assert.equal(auto.on(), true);
  assert.equal(auto.held(), null);
  state.window = true;
  assert.equal(auto.held(), 'a window is open');
  auto.set(false);
  assert.equal(auto.held(), 'automatic updates off');
  state.window = false;
  assert.equal(auto.held(), 'automatic updates off');
  assert.equal(file.read().autoUpdate, false);
  assert.equal(new AutoUpdate(file, file.read(), { windowOpen: () => false }).on(), false, 'kept across a start');
  auto.set(true);
  assert.equal(auto.held(), null);
  assert.equal(file.read().autoUpdate, undefined);
});

test('nothing installs by itself while the app is not in Applications, window or not', () => {
  const { file } = mac();
  const auto = new AutoUpdate(file, file.read(), { windowOpen: () => false, misplaced: () => true });
  assert.equal(auto.held(), 'the app is not in Applications');
  assert.equal(auto.heldClosed(), 'the app is not in Applications');
});

test("a joined Mac installs its master's release by itself only when allowed, and at a press either way", async () => {
  for (const [on, window] of [
    [true, false],
    [true, true],
    [false, false],
    [false, true],
  ] as const) {
    const { auto, state } = mac();
    auto.set(on);
    state.window = window;
    const installs: string[] = [];
    const f = new Follow({
      current: '0.40.0',
      flow: new UpdateFlow(),
      install: async (v) => {
        installs.push(v);
        return 'installing';
      },
      installing: { state: () => ({ at: 'none' }), drop: () => undefined, pressed: () => undefined },
      mayInstall: () => !auto.held(),
      page: () => '',
    });
    f.take({ version: '0.45.0', install: 'idle' });
    assert.deepEqual(installs, on && !window ? ['0.45.0'] : [], `switch ${on}, window ${window}`);
    if (on && !window) continue;
    await f.press();
    assert.deepEqual(installs, ['0.45.0'], `a press: switch ${on}, window ${window}`);
  }
});

test("a runner home's app.json says whether the master's build may be taken, again when the switch or a window changes", () => {
  const { dir, auto, state } = mac();
  const said: boolean[] = [];
  const say = () => {
    writeApp(dir, { version: '0.40.0', ready: '', channel: 'stable', own: 'stable', may_install: !auto.held() });
    const text = fs.readFileSync(path.join(dir, 'app.json'), 'utf8');
    const written = JSON.parse(text) as { may_install: boolean };
    said.push(written.may_install);
  };
  auto.onChange(say);
  say();
  auto.set(false);
  auto.set(true);
  state.window = true;
  auto.changed();
  assert.deepEqual(said, [true, false, true, false]);
});

test('an install nobody asked for does not restart over a window opened meanwhile, nor retry by itself then; a press makes it theirs', () => {
  const flow = new UpdateFlow();
  let allowed = true;
  const runs: string[] = [];
  const later: (() => void)[] = [];
  const install = new Install(
    flow,
    (_want, version) => void runs.push(version),
    () => undefined,
  );
  const begin = () => install.begin({ from: 'master', version: '0.45.0' }, '0.45.0', () => allowed);
  flow.onChange(() => undefined);
  const first = begin()!;
  install.running(first);
  allowed = false;
  assert.equal(install.restarts(first), false);
  assert.equal(install.state.at, 'none');
  allowed = true;
  const second = begin()!;
  allowed = false;
  install.pressed();
  assert.equal(install.restarts(second), true);
  install.drop();
  allowed = true;
  const failing = new UpdateFlow(Date.now, (again) => {
    later.push(again);
    return () => undefined;
  });
  const retried = new Install(
    failing,
    (_want, version) => void runs.push(version),
    () => undefined,
  );
  const turn = retried.begin({ from: 'master', version: '0.46.0' }, '0.46.0', () => allowed)!;
  retried.fail(turn, { reason: 'offline', version: '0.46.0' });
  allowed = false;
  later[0]();
  assert.deepEqual(runs, []);
  assert.equal(retried.state.at, 'none');
});
