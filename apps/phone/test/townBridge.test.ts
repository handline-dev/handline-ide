import { expect, it } from 'vitest';
import { fromPage, toPage } from '#src/town/bridge.ts';

it('reads the two messages the page sends', () => {
  expect(fromPage('{"type":"ready"}')).toEqual({ type: 'ready' });
  expect(fromPage('{"type":"agent","agent":"ui"}')).toEqual({ type: 'agent', agent: 'ui' });
});

it('ignores text that is not a page message', () => {
  for (const text of [
    '',
    'x',
    'null',
    '3',
    '{"type":"agent"}',
    '{"type":"agent","agent":""}',
    '{"type":"agent","agent":7}',
    '{"type":"scene"}',
  ]) {
    expect(fromPage(text)).toBeNull();
  }
});

it('writes a message as one JSON text', () => {
  expect(JSON.parse(toPage({ type: 'visible', visible: false }))).toEqual({ type: 'visible', visible: false });
});
