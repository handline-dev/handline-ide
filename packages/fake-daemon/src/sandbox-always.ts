// The fake daemon's sandbox allowances a person answered Always allow for: a workspace's list, read by sandbox.always and taken off by
// sandbox.always_remove, and an Always on the approve of a sandbox ask putting its entry there (FakeSandboxAlways).
import type { Methods, Timestamp, Topic } from '@handline/contract';
import { Failure, invalidParams } from '#src/errors.ts';

/** What the list reads of the daemon: its clock, its events and its workspaces. */
interface Host {
  iso(): Timestamp;
  emit(topic: Topic, type: string): void;
  readonly spaces: { list(): { key: string; name: string }[] };
}

type Entry = Methods['sandbox.always']['result']['entries'][number];
type Ok = (said: string, extra?: object) => object;
const KINDS = ['host', 'command', 'write', 'cert'];

export class FakeSandboxAlways {
  private readonly lists = new Map<string, Entry[]>();
  private readonly host: Host;
  constructor(host: Host) {
    this.host = host;
  }

  private changed = () => this.host.emit('agents', 'sandbox.always_changed');
  private iso = () => this.host.iso();
  /** A workspace's key from the key or name a call gave; not_found for one that is none. */
  private keyOf(ref: unknown): string {
    const ws = this.host.spaces.list().find((w) => w.key === ref || w.name === ref);
    if (!ws) throw new Failure('not_found', `no such workspace: ${String(ref)}`, { what: 'workspace' });
    return ws.key;
  }

  owns = (method: string) => /^sandbox\.always(_remove)?$/.test(method);

  call(method: string, p: Record<string, unknown>, ok: Ok): unknown {
    const workspace = this.keyOf(p.workspace);
    if (method === 'sandbox.always') return { entries: this.lists.get(workspace) ?? [] };
    if (typeof p.kind !== 'string' || !KINDS.includes(p.kind)) throw invalidParams('kind is host, command, write or cert', 'kind');
    if (typeof p.value !== 'string') throw invalidParams("value is the entry's value, empty for cert", 'value');
    const list = this.lists.get(workspace) ?? [];
    const kept = list.filter((e) => e.kind !== p.kind || e.value !== p.value);
    if (kept.length === list.length) return ok('Not on the list.', { removed: false });
    this.lists.set(workspace, kept);
    this.changed();
    return ok('Taken off.', { removed: true });
  }

  /** Puts an entry on a workspace's list (a key), newest first; an entry already there stays as it was. */
  keep(workspace: string, kind: Entry['kind'], value: string): void {
    const list = this.lists.get(workspace) ?? [];
    if (list.some((e) => e.kind === kind && e.value === value)) return;
    this.lists.set(workspace, [{ kind, value, since: this.iso() }, ...list]);
    this.changed();
  }
}
