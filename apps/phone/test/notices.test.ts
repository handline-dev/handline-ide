import { expect, it, vi } from 'vitest';
import { screenOf } from '#src/notices.ts';

vi.mock('#link', () => ({ Link: {} }));
vi.mock('#src/shell/nav.ts', () => ({ nav: {} }));
vi.mock('#src/shell/session.ts', () => ({ clusters: {} }));

it('opens a subjectless preferences notice on the proposal card', () => {
  expect(screenOf({ cluster: 'work', kind: 'proposal', id: '42' })).toEqual(['Item', { row: 'turn:proposal:42' }]);
});
