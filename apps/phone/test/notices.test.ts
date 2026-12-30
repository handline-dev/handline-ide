import { expect, it, vi } from 'vitest';
import { screenOf } from '#src/notices.ts';

vi.mock('#link', () => ({ Link: {} }));
vi.mock('#src/shell/nav.ts', () => ({ nav: {} }));
vi.mock('#src/shell/session.ts', () => ({ clusters: {} }));

it('opens a subjectless preferences notice on the proposal card', () => {
  expect(screenOf({ cluster: 'work', kind: 'proposal', id: '42' })).toEqual(['Item', { row: 'turn:proposal:42' }]);
});

it('opens an ask to share a Mac at its Requests item', () => {
  expect(screenOf({ cluster: 'team', kind: 'share_ask', id: 'd-1' })).toEqual(['Item', { row: 'share_ask:d-1' }]);
  expect(screenOf({ cluster: 'team', kind: 'share_ask', id: '' })).toBeNull();
});

it('opens a new Mac approval at its Requests item', () => {
  expect(screenOf({ cluster: 'team', kind: 'device_ask', id: 'ask-id' })).toEqual(['Item', { row: 'device_ask:ask-id' }]);
  expect(screenOf({ cluster: 'team', kind: 'device_ask', id: '' })).toBeNull();
});

it('opens a device gone offline on Requests', () => {
  expect(screenOf({ cluster: 'team', kind: 'offline_device', id: 'n-air@1' })).toEqual(['Tabs', { screen: 'RequestsTab' }]);
});
