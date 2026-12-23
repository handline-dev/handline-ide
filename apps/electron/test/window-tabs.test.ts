import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { MAIN, readWindows, TabWindows, tabIdsOf, windowAt, writeWindows } from '#src/window-tabs.ts';

const frame = { x: 10, y: 20, width: 900, height: 700, maximized: false, fullScreen: false };

test('the main window holds every tab no extra window does', () => {
  const reg = new TabWindows();
  assert.equal(reg.ownerOf('a'), MAIN);
  const { id } = reg.open(['a', 'b']);
  assert.equal(reg.ownerOf('a'), id);
  assert.equal(reg.ownerOf('c'), MAIN);
  assert.deepEqual(reg.view(MAIN), { id: MAIN, main: true, tabs: [], away: ['a', 'b'] });
  assert.deepEqual(reg.view(id), { id, main: false, tabs: ['a', 'b'], away: ['a', 'b'] });
});

test('a tab is in exactly one window: opening or moving takes it from the one that held it', () => {
  const reg = new TabWindows();
  const one = reg.open(['a', 'b']).id;
  const two = reg.open(['b']);
  assert.deepEqual(reg.view(one).tabs, ['a']);
  assert.deepEqual(reg.view(two.id).tabs, ['b']);
  assert.deepEqual(reg.move(['a'], two.id), { emptied: [one] });
  assert.equal(reg.has(one), false);
  assert.deepEqual(reg.view(two.id).tabs, ['b', 'a']);
  assert.equal(reg.move(['a'], 'nope'), null);
});

test('moving a tab to the window that holds it changes nothing, even its only tab', () => {
  const reg = new TabWindows();
  const { id } = reg.open(['a']);
  assert.deepEqual(reg.move(['a'], id), { emptied: [] });
  assert.deepEqual(reg.view(id).tabs, ['a']);
});

test('moving tabs to the main window empties an extra window, which goes', () => {
  const reg = new TabWindows();
  const { id } = reg.open(['a']);
  assert.deepEqual(reg.move(['a'], MAIN), { emptied: [id] });
  assert.equal(reg.ownerOf('a'), MAIN);
  assert.deepEqual(reg.ids(), []);
});

test('closing an extra window gives its tabs back to the main window; a forgotten tab goes nowhere', () => {
  const reg = new TabWindows();
  const { id } = reg.open(['a', 'b']);
  assert.deepEqual(reg.close(id), ['a', 'b']);
  assert.equal(reg.ownerOf('a'), MAIN);
  const two = reg.open(['c']).id;
  assert.deepEqual(reg.forget(['c']), [two]);
  assert.deepEqual(reg.view(MAIN).away, []);
});

test('window ids are not reused while a window holds them', () => {
  const reg = new TabWindows();
  const one = reg.open(['a']).id;
  const two = reg.open(['b']).id;
  reg.close(one);
  assert.notEqual(reg.open(['c']).id, two);
});

test('what an extra window holds survives a relaunch, with its frame', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'windows-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'windows.json');
  const reg = new TabWindows();
  const { id } = reg.open(['a', 'b'], frame);
  reg.open(['c']);
  writeWindows(file, reg);
  const back = readWindows(file);
  assert.deepEqual(back.view(id), reg.view(id));
  assert.deepEqual(back.frameOf(id), { ...frame });
  assert.equal(back.frameOf('w2'), null);
  assert.equal(back.open(['d']).id, 'w3');
  back.close('w3');
  back.close(id);
  const again = readWindows(file);
  assert.equal(again.open(['e']).id, 'w3'); // saved before w3 opened: next was 3
});

test('a saved file that is wrong reads as no extra windows, or drops the wrong entries', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'windows-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'windows.json');
  assert.deepEqual(readWindows(file).ids(), []);
  fs.writeFileSync(file, '{not json');
  assert.deepEqual(readWindows(file).ids(), []);
  const raw = {
    extras: [
      { id: 'w1', tabs: ['a'], frame: null },
      { id: 'w2', tabs: ['a', 'b'], frame: { x: 1, y: 2, width: 10, height: 10 } },
      { id: 'w3', tabs: [] },
      { id: 'main', tabs: ['z'] },
      { id: 'w1', tabs: ['y'] },
    ],
  };
  const reg = TabWindows.from(raw);
  assert.deepEqual(reg.ids(), ['w1', 'w2']);
  assert.deepEqual(reg.view('w2').tabs, ['b']);
  assert.equal(reg.frameOf('w2'), null);
});

test('tab ids: distinct short strings, a few of them', () => {
  assert.deepEqual(tabIdsOf(['a', 'a', 'b']), ['a', 'b']);
  assert.equal(tabIdsOf([]), null);
  assert.equal(tabIdsOf('a'), null);
  assert.equal(tabIdsOf([1]), null);
  assert.equal(tabIdsOf(['']), null);
  assert.equal(tabIdsOf(['x'.repeat(513)]), null);
  assert.equal(tabIdsOf(Array.from({ length: 201 }, (_, i) => `t${i}`)), null);
});

test('a screen point is in the extra window over the main one it overlaps, or in none', () => {
  const main = { x: 0, y: 0, width: 1000, height: 800 };
  const extra = { x: 900, y: 100, width: 400, height: 300 };
  const all: [string, typeof main][] = [
    [MAIN, main],
    ['w1', extra],
  ];
  assert.equal(windowAt({ x: 950, y: 150 }, all), 'w1');
  assert.equal(windowAt({ x: 100, y: 100 }, all), MAIN);
  assert.equal(windowAt({ x: 1500, y: 100 }, all), null);
  assert.equal(windowAt({ x: 1300, y: 100 }, all), null);
});
