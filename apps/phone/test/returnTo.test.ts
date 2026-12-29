import { expect, it } from 'vitest';
import { returnTo } from '#src/shell/returnTo.ts';

it('goes back to an open screen of its own id, and leaves the screens without one as they are', () => {
  const seen: unknown[] = [];
  const router = returnTo({
    getStateForAction: (_, action) => {
      seen.push(action.payload);
      return null;
    },
  });
  const options = { routeNames: [], routeParamList: {}, routeGetIdList: { Chat: () => 'a' } };
  router.getStateForAction({} as never, { type: 'NAVIGATE', payload: { name: 'Chat' } }, options);
  router.getStateForAction({} as never, { type: 'NAVIGATE', payload: { name: 'Settings' } }, options);
  router.getStateForAction({} as never, { type: 'POP', payload: { count: 1 } }, options);
  expect(seen).toEqual([{ name: 'Chat', pop: true }, { name: 'Settings' }, { count: 1 }]);
});
