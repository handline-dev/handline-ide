// The fake daemon's groups inside a workspace (go/data/team/groups.go): groups.change, groups.undo and groups.changes. A group is a name and a
// place in the workspace's order; an agent's is kept on its view, so every row of it says which, and a temp's row says its agent's.
import type { GroupChange, GroupOp, Topic, Workspace, WorkspaceGroup } from '@handline/contract';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';
import { view, type Session, type TaskCounter } from '#src/session.ts';
import { Grouping, type Touched } from '#src/grouping.ts';

interface Kept {
  groups: Map<number, { name: string; place: number }>;
  /** Newest first. */
  changes: GroupChange[];
  touched: Map<number, Touched>;
}
interface Host {
  iso(): string;
  sessions: Map<string, Session>;
  tasks: TaskCounter;
  spaces: { list(): Workspace[] };
  emit(topic: Topic, type: string, f?: { agent?: string; data?: Record<string, unknown> }): void;
}
type Params = Record<string, unknown>;
type By = { key: string; role: string };

const METHODS = ['groups.change', 'groups.undo', 'groups.changes'];
const SAID_MAX = 200;

const state = (reason: string) => refused({ gate: 'state', reason });
const saidOf = (p: Params) =>
  typeof p.said === 'string' ? [...p.said.split(/\s+/).filter(Boolean).join(' ')].slice(0, SAID_MAX).join('') : '';

export class FakeGroups {
  private kept = new Map<string, Kept>();
  private nextGroup = 1;
  private nextChange = 1;
  private host: Host;

  constructor(host: Host) {
    this.host = host;
  }

  owns = (method: string): boolean => METHODS.includes(method);

  /** Workspace `ws`'s groups in their order, as workspaces.list carries them. */
  of = (ws: string): WorkspaceGroup[] => {
    const groups = this.kept.get(ws)?.groups ?? new Map<number, { name: string; place: number }>();
    return [...groups].sort(([a, x], [b, y]) => x.place - y.place || a - b).map(([id, { name }]) => ({ id, name }));
  };

  /** An agent left the roster: each group it was the last of goes, and a workspace gone takes its groups and their history. */
  left(): void {
    const there = new Set(this.host.spaces.list().map((w) => w.key));
    for (const [ws, k] of this.kept) {
      if (!there.has(ws)) this.kept.delete(ws);
      else {
        const { groups } = this.grouping(ws).withoutEmpty();
        if (groups.size === k.groups.size) continue;
        k.groups = groups;
        this.host.emit('workspaces', 'workspaces.changed', { data: {} });
      }
    }
  }

  call({ method, p, by }: { method: string; p: Params; by: By }): unknown {
    if (method !== 'groups.changes' && by.role !== 'agent' && by.role !== 'owner')
      throw refused({ gate: 'role', reason: "the owner and the workspace's agents change its groups" });
    const ws = this.workspace(p.workspace, by);
    const key = by.role === 'agent' ? by.key : OWNER;
    if (method === 'groups.change') return this.change({ ws, op: this.opOf(ws, p.op), by: key, said: saidOf(p) });
    if (method === 'groups.undo') return this.undo({ ws, id: p.change, by: key, said: saidOf(p) });
    const n = Number(p.limit);
    return { changes: (this.kept.get(ws)?.changes ?? []).slice(0, Number.isInteger(n) && n >= 1 && n <= 200 ? n : 50) };
  }

  change({ ws, op, by = OWNER, said = '' }: { ws: string; op: GroupOp; by?: string; said?: string }) {
    const was = this.grouping(ws);
    const is = was.clone();
    const what = is.apply(op, () => this.nextGroup++) + was.gone(is.dropEmpty(), op.op === 'remove' ? Number(op.group) : 0);
    const r = this.keep({ ws, was, is, row: { by, op: op.op, what, said, undoes: null } });
    return op.op === 'make' ? { ...r, group: this.nextGroup - 1 } : r;
  }

  private undo({ ws, id, by, said }: { ws: string; id: unknown; by: string; said: string }) {
    if (!Number.isInteger(id)) throw invalidParams("change is a change's id", 'change');
    const k = this.kept.get(ws);
    const undone = k?.changes.find((c) => c.id === id);
    const touched = k?.touched.get(id as number);
    if (!undone || !touched) throw new Failure('not_found', `no change ${String(id)} of this workspace's groups`, { what: 'change' });
    if (undone.undone_by !== null) throw state(`change ${String(id)} was undone by change ${String(undone.undone_by)}`);
    const was = this.grouping(ws);
    const is = was.clone();
    const why = is.takeBack(touched);
    if (why) throw state(`change ${String(id)} cannot be undone: ${why}`);
    const made = touched.groups.find((t) => !t.before)?.id ?? 0;
    const what = `undid: ${undone.what}${was.gone(is, made)}`;
    const r = this.keep({ ws, was, is, row: { by, op: 'undo', what, said, undoes: id } });
    if (r.change === null) throw state(`change ${String(id)} cannot be undone: nothing of it stands`);
    undone.undone_by = r.change;
    return r;
  }

  /** Writes what differs between `was` and `is`, and keeps it as a change; one that changes nothing is none. */
  private keep({ ws, was, is, row }: { ws: string; was: Grouping; is: Grouping; row: Omit<GroupChange, 'id' | 'at' | 'undone_by'> }) {
    const touched = was.diff(is);
    if (!touched.groups.length && !touched.agents.length) return { change: null, said: row.what };
    const k: Kept = this.kept.get(ws) ?? { groups: new Map(), changes: [], touched: new Map() };
    this.kept.set(ws, k);
    k.groups = is.groups;
    const id = this.nextChange++;
    k.changes.unshift({ id, at: this.host.iso(), ...row, undone_by: null });
    k.touched.set(id, touched);
    for (const a of touched.agents) this.place(a.key, a.after);
    this.host.emit('workspaces', 'workspaces.changed', { data: {} });
    return { change: id, said: row.what };
  }

  /** Puts an agent, and its temps with it, in `group`, 0 for none, and tells each row. */
  private place(agent: string, group: number): void {
    for (const [key, s] of this.host.sessions) {
      if (key !== agent && s.fx.view?.hired_from !== agent) continue;
      const { group: _, ...rest } = s.fx.view ?? {};
      s.fx = { ...s.fx, view: group ? { ...rest, group } : rest };
      this.host.emit('agents', 'agent.changed', { agent: key, data: view(s, this.host.tasks) as unknown as Record<string, unknown> });
    }
  }

  private all = () => [...this.host.sessions.values()].map((s) => view(s, this.host.tasks));
  private rows = (ws: string) => this.all().filter((a) => a.workspace === ws);

  private grouping(ws: string): Grouping {
    const all = this.all();
    return new Grouping({
      groups: new Map(this.kept.get(ws)?.groups),
      in: new Map(all.filter((a) => a.workspace === ws && !a.hired_from).map((a) => [a.key, a.group ?? 0])),
      names: new Map(all.map((a) => [a.key, a.name])),
      temps: new Map(all.flatMap((a) => (a.hired_from ? [[a.key, a.hired_from] as const] : []))),
    });
  }

  private workspace(ref: unknown, by: By): string {
    if (typeof ref !== 'string' || !/^w\d+$/.test(ref)) throw invalidParams('workspace is a workspace key, such as w1', 'workspace');
    if (!this.host.spaces.list().some((w) => w.key === ref)) throw new Failure('not_found', `no workspace ${ref}`, { what: 'workspace' });
    if (by.role === 'agent' && !this.rows(ref).some((a) => a.key === by.key))
      throw refused({ gate: 'not_self', reason: "an agent changes and reads only its own workspace's groups" });
    return ref;
  }

  /** A contract GroupOp, its agents as their keys: a key, or a name in this workspace. */
  private opOf(ws: string, raw: unknown): GroupOp {
    const op = (raw ?? {}) as GroupOp;
    const agent = (word: unknown): string => {
      const a = this.host.sessions.has(String(word)) ? String(word) : this.rows(ws).find((x) => x.name === word)?.key;
      if (!a) throw invalidParams(`"${String(word)}" names no one you can reach`, 'op');
      return a;
    };
    const named = () => {
      if (!Number.isInteger(op.group) || op.group === 0) throw invalidParams("group is a group's id, as workspaces.list gives it", 'op');
    };
    switch (op.op) {
      case 'make':
        return { ...op, agents: (op.agents ?? []).map(agent) };
      case 'move':
        if (op.group === undefined) throw invalidParams('a move names its group, null for none', 'op');
        if (op.group !== null) named();
        return { ...op, agent: agent(op.agent) };
      case 'rename':
      case 'remove':
        named();
        return op;
      case 'reorder':
        if (!(op.groups ?? []).every(Number.isInteger)) throw invalidParams("groups are the groups' ids in their new order", 'op');
        return op;
      default:
        throw invalidParams('op is make, move, rename, remove or reorder', 'op');
    }
  }
}
