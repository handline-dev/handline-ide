// The fake daemon's live screen sources (screen.attach, screen.close and the rest): one fixed frame per source, who holds it, and, for an agent a
// seed marks busy, its clicks and typing sent to watchers every couple of seconds.
import type { Conn } from '#src/conn.ts';
import { badRequest, refused } from '#src/errors.ts';
import { FRAME, TARGETS } from '#src/screenframe.ts';
import { SIM_FRAME } from '#src/simframe.ts';

type Holder = { kind: 'agent' | 'person' | 'device'; name: string; since: string | null };
type Notify = (c: Conn, method: string, params: unknown) => void;
const STEP_MS = 1800;

export class FakeScreens {
  private holders = new Map<string, Holder>();
  private watchers = new Map<string, Set<Conn>>();
  private timer: ReturnType<typeof setInterval> | undefined;
  private step = 0;
  /** `busy`: the agent and source whose demo clicks play while someone watches. */
  busy: { agent: string; source: string } | null = null;

  private notify: Notify;
  private iso: () => string;
  constructor(notify: Notify, iso: () => string) {
    this.notify = notify;
    this.iso = iso;
  }

  owns = (method: string) =>
    ['screen.attach', 'screen.detach', 'screen.take', 'screen.release', 'screen.close', 'screen.input'].includes(method);

  /** The person or device holding the source, absent while its agent drives it. */
  holderOf = (agent: string, source: string): Holder | undefined => this.holders.get(`${agent}/${source}`);

  call({
    method,
    p,
    c,
    who,
    ok,
  }: {
    method: string;
    p: Record<string, unknown>;
    c: Conn;
    who: string;
    ok: (said: string, extra?: object) => object;
  }): unknown {
    const agent = String(p.agent);
    const source = String(p.source);
    const closing = method === 'screen.close' && source === 'window'; // a window has no pictures: only a close names it
    if (source !== 'browser' && source !== 'sim' && !closing) throw badRequest('source is browser or sim', 'source');
    const key = `${agent}/${source}`;
    const holder = () => this.holders.get(key) ?? { kind: 'agent' as const, name: agent, since: null };
    const tell = () => this.send(key, 'screen_holder', { agent, source, holder: holder() });
    if (method === 'screen.attach') {
      this.watchers.set(key, (this.watchers.get(key) ?? new Set()).add(c));
      this.tick();
      return { agent, source, seq: 0, frame: source === 'sim' ? SIM_FRAME : FRAME, holder: holder(), in_use: this.busy?.agent === agent };
    }
    if (method === 'screen.detach') {
      this.watchers.get(key)?.delete(c);
      if (holder().name === who) {
        this.holders.delete(key); // who leaves gives back what they took
        tell();
      }
      return {};
    }
    if (method === 'screen.take') {
      this.holders.set(key, { kind: 'person', name: who, since: this.iso() });
      tell();
      return ok(`you have <@${agent}>'s ${source}`, { holder: holder() });
    }
    if (method === 'screen.release') {
      const held = this.holders.get(key);
      if (held && held.name !== who)
        throw refused({ gate: 'input_holder', reason: `${held.name} has the ${source === 'sim' ? 'device' : 'page'}` });
      if (held) {
        this.holders.delete(key);
        tell();
      }
      return ok(`${agent} has its ${source === 'sim' ? 'device' : 'page'} back`, { holder: holder() });
    }
    if (method === 'screen.close') return this.close({ agent, source, who, ok });
    const kind = (p.event as { kind?: unknown } | undefined)?.kind;
    if ((kind === 'button' || kind === 'rotate') && source !== 'sim') throw badRequest('a page has no buttons to press or turn', 'event');
    if (kind === 'nav' && source !== 'browser') throw refused({ gate: 'unsupported', reason: 'a device has no address to move' });
    return ok('sent');
  }

  /** screen.close: refused while another holds it; else its watchers are told it ended, and its hold and watches end. */
  private close({ agent, source, who, ok }: { agent: string; source: string; who: string; ok: (said: string) => object }) {
    const key = `${agent}/${source}`;
    const held = this.holders.get(key);
    if (held && held.name !== who)
      throw refused({ gate: 'input_holder', reason: `${held.name} has the ${source === 'sim' ? 'device' : 'page'}` });
    this.send(key, 'screen_ended', { agent, source });
    this.holders.delete(key);
    this.watchers.delete(key);
    if (this.busy?.agent === agent && this.busy.source === source) {
      this.busy = null;
      clearInterval(this.timer);
      this.timer = undefined;
    }
    return ok(`closed <@${agent}>'s ${source}`);
  }

  private send(key: string, method: string, params: object) {
    for (const c of this.watchers.get(key) ?? []) this.notify(c, method, params);
  }

  /** While someone watches the busy source and the agent holds it, its next click or typing goes out. */
  private tick() {
    if (this.timer || !this.busy) return;
    this.timer = setInterval(() => {
      const { agent, source } = this.busy!;
      const key = `${agent}/${source}`;
      if (this.holders.has(key) || !this.watchers.get(key)?.size) return;
      const t = TARGETS[this.step++ % TARGETS.length];
      this.send(key, 'screen_action', { agent, source, act: t.kind, box: t.box, at: this.iso() });
    }, STEP_MS);
    this.timer.unref?.();
  }
}
