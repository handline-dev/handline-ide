import { expect, it } from 'vitest';
import { draftsKey } from '#src/changes/lineDrafts.ts';

it('drafts are kept apart per cluster: a joined cluster has its own task of the same number and agent of the same name', () => {
  expect(draftsKey('', 'task:12')).toBe('linecomments/task:12');
  expect(draftsKey('a1b2c3d4', 'task:12')).toBe('linecomments/@a1b2c3d4/task:12');
  expect(draftsKey('a1b2c3d4', 'agent:team.builder')).toBe('linecomments/@a1b2c3d4/agent:team.builder');
  expect(draftsKey('a1b2c3d4', 'agent:x')).not.toBe(draftsKey('e5f6a7b8', 'agent:x'));
});
