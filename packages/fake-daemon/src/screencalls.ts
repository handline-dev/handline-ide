// The screen calls that also change the agent's view row of the source.
import type { Call } from '#src/modules.ts';
import { view } from '#src/session.ts';

/** screen.close: the source's hold and watches end, and it leaves the agent's view. */
export function closeScreen({ d, c, method, p, ok }: Call): unknown {
  const value = d.screens.call({ method, p, c, who: c.caller.name, ok });
  const s = d.sessions.get(String(p.agent));
  const screens = s?.fx.view?.screens;
  if (s && screens?.some((x) => x.source === p.source)) {
    s.fx.view = { ...s.fx.view, screens: screens.filter((x) => x.source !== p.source) };
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
  }
  return value;
}

export const HOLDING = ['screen.take', 'screen.release', 'screen.detach'];

/** screen.take, screen.release and a holder's screen.detach: the agent's view row of the source carries who holds it now. */
export function holdScreen({ d, c, method, p, ok }: Call): unknown {
  const value = d.screens.call({ method, p, c, who: c.caller.name, ok });
  const s = d.sessions.get(String(p.agent));
  const screens = s?.fx.view?.screens;
  const row = screens?.find((x) => x.source === p.source);
  const holder = d.screens.holderOf(String(p.agent), String(p.source));
  if (s && screens && row && row.holder?.name !== holder?.name) {
    const { holder: _, ...rest } = row;
    const next = holder ? { ...rest, holder } : rest;
    s.fx.view = { ...s.fx.view, screens: screens.map((x) => (x === row ? next : x)) };
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
  }
  return value;
}

/** screen.stop (or its undo) and screen.need: the agent's view row of the source carries when it was stopped, or what it waits for. */
export function markScreen({ d, c, method, p, ok }: Call): unknown {
  const agent = method === 'screen.need' ? c.caller.name : String(p.agent ?? ''); // screen.need is the agent's own call: it names no agent
  const s = d.sessions.get(agent);
  const screens = s?.fx.view?.screens;
  const source = String(p.source);
  const row = screens?.find((x) => x.source === source);
  if (s && screens && row) {
    const { stopped: _s, needs: _n, needs_for: _f, ...rest } = row;
    let next: typeof row = { ...rest, needs: 'login' as const, needs_for: String(p.for ?? '') };
    if (method === 'screen.stop') next = p.undo === true ? rest : { ...rest, stopped: d.iso() };
    s.fx.view = { ...s.fx.view, screens: screens.map((x) => (x === row ? next : x)) };
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
  }
  return method === 'screen.stop' ? ok(p.undo === true ? 'gave it back' : 'stopped') : ok('waiting for the person', { done: false });
}
