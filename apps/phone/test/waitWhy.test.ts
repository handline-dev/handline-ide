import { expect, it } from 'vitest';
import type { Directory } from '@handline/app-core/shared';
import { waitWhy } from '#src/task/waitWhy.ts';

const dir = { agents: [{ key: 'a6', name: 'web-copy', workspace: 'w1' }], people: [], workspaces: [] } as unknown as Directory;
const why = (hold_reason: string | null) => waitWhy(dir, { waiting: null, block_reason: null, hold_reason });

it('names the agent a task waits for, without the leading "waiting:"', () => {
  expect(why('waiting: <@a6> is on it; starts when it finishes')).toBe('web-copy is on it; starts when it finishes');
  expect(why('behind another, which <@a6> holds')).toBe('behind another, which web-copy holds');
  expect(why(null)).toBeNull();
});
