import { OFFICE_CATALOG } from '@handline/contract';
import type { OfficeLayout, OfficeOp, OfficePiece } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { askToHang } from '#src/officehang.ts';

const agent = 'handline.architect'; // local-ref-ok: a fixture agent name
const floor = { x0: 0, z0: 0, x1: 5, z1: 4 };
const link = (ref: string): NonNullable<OfficeOp['pin']> => ({ kind: 'link', ref: `https://example.com/${ref}` });

function piece(kind: 'desk' | 'board', id: string, shift: number[]): OfficePiece {
  const entry = OFFICE_CATALOG.find((entry) => entry.id === kind)!;
  return { id, kind, shift, args: { ...entry.args, ...(kind === 'desk' && { seat: 0 }) }, bounds: entry.bounds, solid: [...entry.solid] };
}

function arrange(d: FakeDaemon, { full = false } = {}) {
  const ws = d.spaces.list().find((w) => w.name === 'handline')!.key;
  const layout: OfficeLayout = {
    v: 1,
    w: floor.x1,
    d: floor.z1,
    wallH: 1,
    entry: [2.5, 4],
    flip: false,
    floor,
    fixed: [{ from: [0, -0.01, 0], to: [floor.x1, 0, floor.z1], kind: 'floor' }],
    fixed_solid: full ? [floor] : [],
    pieces: [piece('desk', 'p1', [2, 3]), piece('board', 'p2', [9, 3])],
    next: 2,
  };
  d.offices.arrange(ws, layout);
  return (pin: NonNullable<OfficeOp['pin']>, target: Pick<OfficeOp, 'piece' | 'at'> = {}) =>
    askToHang(d, { ws, agent, op: { op: 'hang', pin, ...target }, said: '' });
}

export const HANG_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  'hang-preview': (d) => {
    const ask = arrange(d);
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
    const picture = d.uploads.add('sketch.png', png);
    ask({ kind: 'picture', ref: picture.id, title: 'Sketch' }, { at: [4, 3] });
    ask(link('guide'));
    ask(link('notes'), { piece: 'p2' });
  },
  'hang-preview-full': (d) => {
    arrange(d, { full: true })(link('release'));
  },
  // Both cards offer the same square. Allow one, then answer the other with the place originally shown.
  'hang-preview-race': (d) => {
    const ask = arrange(d);
    ask(link('agenda'));
    ask(link('minutes'));
  },
};
