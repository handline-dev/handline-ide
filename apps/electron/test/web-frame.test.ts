import { test } from 'node:test';
import assert from 'node:assert/strict';
import { focusedFrame, FRAME_MS } from '#src/web-frame.ts';
import { fakeFrames } from '#test/fake-frames.ts';

test('a frame that answers after the wait was over is let go of', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const { send, asked } = fakeFrames({ focus: [{ id: 'other', otherSite: true }] });
  let answer = () => undefined as void;
  const slow = async (method: string, params: object, session?: string) => {
    if (method === 'Target.attachToTarget') await new Promise<void>((r) => (answer = r));
    return send(method, params, session);
  };
  const found = focusedFrame(slow);
  for (let i = 0; i < 50; i++) await Promise.resolve();
  t.mock.timers.tick(FRAME_MS);
  await assert.rejects(found, /did not answer/);
  answer();
  for (let i = 0; i < 50; i++) await Promise.resolve();
  const after = asked.slice(asked.findIndex((a) => a.method === 'Target.attachToTarget')).map((a) => a.method);
  assert.deepEqual(after, ['Target.attachToTarget', 'Target.detachFromTarget']);
  assert.equal(asked.filter((a) => a.method === 'Target.setAutoAttach').at(-1)?.params.autoAttach, false);
});
