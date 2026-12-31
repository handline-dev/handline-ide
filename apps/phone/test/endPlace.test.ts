import { expect, test } from 'vitest';
import { EndPlace } from '#src/chat/endPlace.ts';

const VIEW = 600;
const at = (fromEnd: number, content = 2000) => ({ content, view: VIEW, offset: content - VIEW - fromEnd });
const opened = () => {
  const p = new EndPlace();
  p.scrolled(at(0));
  return p;
};

test('a new line pulls the list only while the person is at its end', () => {
  const p = opened();
  expect(p.pulls).toBe(true);
  p.dragged();
  p.scrolled(at(60));
  p.letGo(at(60).offset);
  p.measured({ content: 2100 });
  expect(p.pulls).toBe(false);
});

test('nothing pulls the list under the finger, at its end too', () => {
  const p = opened();
  p.touched();
  expect(p.pulls).toBe(false);
  p.dragged();
  p.lifted();
  p.scrolled(at(5));
  expect(p.pulls).toBe(false);
  p.letGo(at(0).offset);
  expect(p.pulls).toBe(false);
  p.rested();
  expect(p.pulls).toBe(true);
});

test('a pull that ends as the finger drags does not count as the drag coming to rest', () => {
  const p = opened();
  p.touched();
  p.dragged();
  p.scrolled(at(0));
  expect(p.rested()).toBe(false);
  expect(p.pulls).toBe(false);
  p.scrolled(at(200));
  p.letGo(at(200).offset);
  expect(p.pulls).toBe(false);
});

test('a line that came while the list followed does not end the following', () => {
  const p = opened();
  p.measured({ content: 2300 });
  p.scrolled({ content: 2300, view: VIEW, offset: 1450 });
  expect(p.pulls).toBe(true);
});

test('one who throws the list to its end follows, though a line comes on the way', () => {
  const p = opened();
  p.dragged();
  p.scrolled(at(500));
  expect(p.following).toBe(false);
  p.letGo(at(0).offset);
  p.measured({ content: 2100 });
  p.scrolled(at(100, 2100));
  p.scrolled(at(110, 2100));
  p.rested();
  expect(p.pulls).toBe(true);
});

test('a short pull up thrown farther up leaves the end', () => {
  const p = opened();
  p.dragged();
  p.scrolled(at(10));
  p.letGo(at(400).offset);
  expect(p.following).toBe(false);
});

test('an opened fold holds the place, and closing it at the end follows again', () => {
  const p = opened();
  p.leave();
  p.resized(2000);
  p.resized(2300);
  expect(p.pulls).toBe(false);
  p.resized(2000);
  expect(p.pulls).toBe(true);
});

test('a jump from the end is not ended by lines that turn out shorter on the way', () => {
  const p = opened();
  p.resized(2000);
  p.jumps();
  p.resized(1990);
  expect(p.following).toBe(false);
  p.landed(false);
  expect(p.following).toBe(false);
});

test('a jump by itself is not the person moving the list; a touch and the way to the end are', () => {
  const jumped = opened();
  jumped.jumps();
  jumped.landed(true);
  expect(jumped.moved).toBe(false);
  jumped.touched();
  expect(jumped.moved).toBe(true);
  const sent = opened();
  sent.toEnd();
  expect(sent.moved).toBe(true);
});
