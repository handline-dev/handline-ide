import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test, { after } from 'node:test';
import { readFrame, readRoute, place, writeFrame, writeRoute, type Display, type Frame } from '#src/window-state.ts';

const made: string[] = [];
const dir = () => {
  const d = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-ws-'));
  made.push(d);
  return d;
};
after(() => made.forEach((d) => fs.rmSync(d, { recursive: true, force: true })));
const frame = (o: Partial<Frame> = {}): Frame => ({ x: 100, y: 80, width: 1280, height: 860, maximized: false, fullScreen: false, ...o });

test('a route is kept and read without being taken; a missing or odd file is no route', () => {
  const f = path.join(dir(), 'route.txt');
  assert.equal(readRoute(f), '');
  writeRoute(f, '#/agents/a?x=1');
  assert.equal(readRoute(f), '#/agents/a?x=1');
  assert.equal(readRoute(f), '#/agents/a?x=1', 'read twice: the file stays');
  writeRoute(f, 'javascript:alert(1)');
  assert.equal(readRoute(f), '');
  writeRoute(f, '#/tasks/12 ; x');
  assert.equal(readRoute(f), '');
});

test('a frame round-trips; garbage or a tiny size is no frame', () => {
  const f = path.join(dir(), 'window.json');
  assert.equal(readFrame(f), null);
  writeFrame(f, frame({ maximized: true }));
  assert.deepEqual(readFrame(f), frame({ maximized: true }));
  fs.writeFileSync(f, '{"x":1');
  assert.equal(readFrame(f), null);
  writeFrame(f, frame({ width: 10 }));
  assert.equal(readFrame(f), null);
});

const disp = (id: number, [x, y]: [number, number], [width, height] = [1920, 1080]): Display => ({
  id,
  bounds: { x, y, width, height },
  workArea: { x, y: y + 25, width, height: height - 25 },
});
const d1 = disp(1, [0, 0]);
const d2 = disp(2, [1920, 0]);
const on = (d: Display) => ({ id: d.id, bounds: d.bounds });
const rect = ([x, y]: [number, number], [width, height] = [1280, 860]) => ({ x, y, width, height });
const centred = rect([320, 25 + Math.round((1055 - 860) / 2)]);

test('a window opens on the display it was saved on', () => {
  const p = place(frame({ x: 2100, y: 100, display: on(d2) }), [d1, d2], d1);
  assert.deepEqual(p.bounds, rect([2100, 100]));
  assert.equal(p.display.id, 2);
});

test('a display moved in the arrangement carries the window with it', () => {
  const moved = disp(2, [0, -1080]);
  assert.deepEqual(place(frame({ x: 2100, y: 100, display: on(d2) }), [d1, moved], d1).bounds, rect([180, -980]));
});

test('a display left of or above the main one keeps negative coordinates', () => {
  const left = disp(3, [-1920, -200]);
  assert.deepEqual(place(frame({ x: -1800, y: -100, display: on(left) }), [d1, left], d1).bounds, rect([-1800, -100]));
});

test('a gone display, or no saved frame, opens the window centred on the main one', () => {
  const p = place(frame({ x: 2100, y: 100, display: on(d2) }), [d1], d1);
  assert.deepEqual(p.bounds, centred);
  assert.equal(p.display.id, 1);
  assert.deepEqual(place(null, [d1, d2], d1).bounds, centred);
});

test('a frame bigger than its display shrinks to fit inside the work area', () => {
  const small = disp(2, [1920, 0], [1440, 900]);
  const p = place(frame({ x: 1900, y: 0, width: 2000, height: 1200, display: on(small) }), [d1, small], d1);
  assert.deepEqual(p.bounds, rect([1920, 25], [1440, 875]));
});

test('the same monitor plugged back in with a new id is found by its bounds', () => {
  const p = place(frame({ x: 2100, y: 100, display: on(d2) }), [d1, disp(9, [1920, 0])], d1);
  assert.equal(p.display.id, 9);
  assert.deepEqual(p.bounds, rect([2100, 100]));
});

test('an old file with no display takes the display it overlaps most', () => {
  const p = place(frame({ x: 1700, y: 100 }), [d1, d2], d1);
  assert.equal(p.display.id, 2);
  assert.deepEqual(p.bounds, rect([1920, 100]));
});

test('maximized and full screen are kept with the display', () => {
  const f = path.join(dir(), 'window.json');
  writeFrame(f, frame({ maximized: true, fullScreen: true, display: on(d2) }));
  assert.deepEqual(readFrame(f), frame({ maximized: true, fullScreen: true, display: on(d2) }));
});
