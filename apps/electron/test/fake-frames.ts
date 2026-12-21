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

const main = { processId: 1, parent: null };
const quad = [0, 100, 400, 100, 400, 400, 0, 400];
/** A page with a frame from another site from 100 down, and what each answers when asked what is under a point (web-paint/frames.ts). */
export const payFrame = {
  frames: [main, { processId: 2, parent: main }],
  answer(method: string, p: Record<string, unknown>, session?: string): unknown {
    if (method === 'DOM.getNodeForLocation') return { backendNodeId: !session && Number(p.y) >= 100 ? 2 : 1, frameId: session ?? 'main' };
    if (method === 'DOM.describeNode') return { node: p.backendNodeId === 2 ? { frameId: 'pay' } : {} };
    if (method === 'DOM.getBoxModel') return { model: { content: quad, border: quad, width: 400, height: 300 } };
    return method === 'Target.attachToTarget' ? { sessionId: 'in-pay' } : {};
  },
};
