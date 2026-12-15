// What a web tab's page answers web-frame.ts over DevTools: `focus` is the way from the main frame to the one with the page's focus.
export type Asked = { method: string; params: Record<string, unknown>; session?: string };
type Frame = { id: string; otherSite?: boolean };

export function fakeFrames({ focus = [], took = () => true }: { focus?: Frame[]; took?: () => unknown } = {}) {
  const asked: Asked[] = [];
  const frames: Frame[] = [{ id: 'main' }, ...focus];
  let at = 0;
  const processOf = (i: number) =>
    frames
      .slice(0, i + 1)
      .reverse()
      .find((f) => f.otherSite)?.id;
  const send = async (method: string, given: object = {}, session?: string): Promise<unknown> => {
    const params = given as Record<string, unknown>;
    asked.push({ method, params, session });
    if (method === 'Page.getFrameTree') return { frameTree: { frame: { id: 'main' } } };
    if (method === 'Target.attachToTarget') return { sessionId: `in-${String(params.targetId)}` };
    if (method === 'Page.createIsolatedWorld') {
      at = frames.findIndex((f) => f.id === params.frameId);
      const own = processOf(at);
      if (session !== (own && `in-${own}`)) throw new Error('No frame for given id found');
      return { executionContextId: at };
    }
    if (method === 'Runtime.evaluate' && !params.awaitPromise) return { result: frames[at + 1] ? { objectId: 'frame' } : {} };
    if (method === 'Runtime.evaluate') return { result: { value: took() } };
    if (method === 'DOM.describeNode') return { node: { frameId: frames[at + 1].id } };
    return { did: method };
  };
  return { send, asked };
}
