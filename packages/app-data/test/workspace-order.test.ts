import { expect, it } from 'vitest';
import { inWorkspaceOrder } from '#src/workspace-order.ts';

it("workspaces stand in the person's order, a new one last and a gone one ignored", () => {
  const keys = (order: string[]) => inWorkspaceOrder([{ key: 'w1' }, { key: 'w2' }, { key: 'w3' }, { key: 'w4' }], order).map((w) => w.key);
  expect(keys([])).toEqual(['w1', 'w2', 'w3', 'w4']);
  expect(keys(['w3', 'gone', 'w1'])).toEqual(['w3', 'w1', 'w2', 'w4']);
});
