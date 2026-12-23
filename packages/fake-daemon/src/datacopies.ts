// The fake daemon's data.status and data.keep_copy: which machines keep the tasks and chats, and per workspace where its folders are held.
// A machine that is On and linked keeps a copy from the start; one offline has stopped.
import type { Methods } from '@handline/contract';
import { badRequest, Failure } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import type { ModuleHost } from '#src/modules.ts';

type Reply = Methods['data.status']['result'];
type Copy = Reply['chats'][number];
type Folder = Reply['workspaces'][number]['folders'][number];

const folder = (name: string, repo: string | null, only: number): Folder => ({
  folder: name,
  copies: repo ? 2 : 1,
  repo,
  branches_only_here: repo ? only : 0,
});

/** The seeded workspaces' folders, by workspace name; any other has one folder of its own name. */
const CODE: Record<string, Folder[]> = {
  handline: [
    folder('handline-ide', 'octo-fake/handline-ide', 4),
    folder('handline-server', 'octo-fake/handline-server', 0),
    folder('notes', null, 0),
  ],
  site: [folder('site', null, 0)],
  personal: [folder('personal', null, 0)],
  keep: [folder('keep', 'octo-fake/keep', 1)],
  harbor: [folder('harbor', 'octo-fake/harbor', 0)],
};

export class FakeDataCopies {
  private host: ModuleHost;
  /** The machines that keep a copy, by node id; set on first read from the machines the cluster has. */
  private kept: Map<string, Omit<Copy, 'node' | 'main'>> | null = null;

  constructor(host: ModuleHost) {
    this.host = host;
  }

  private nodes = (): { id: string; name: string; online: boolean; on: boolean }[] =>
    (this.host.admin.lentNodes(this.host.iso()) as { id: string; name: string; online: boolean; on: boolean }[]).map(
      ({ id, name, online, on }) => ({ id, name, online, on }),
    );

  private keeping(): Map<string, Omit<Copy, 'node' | 'main'>> {
    if (this.kept) return this.kept;
    this.kept = new Map();
    this.nodes()
      .filter((n) => n.on || !n.online)
      .slice(0, 3)
      .forEach((n, i) =>
        this.kept!.set(
          n.id,
          n.online
            ? { state: 'behind', behind_s: [40, 12, 3][i] }
            : { state: 'stopped', since: new Date(Date.parse(this.host.iso()) - 2 * 3_600_000).toISOString() },
        ),
      );
    return this.kept;
  }

  private status(): Reply {
    const chats: Copy[] = [
      { node: MASTER_NODE, main: true, state: 'live' },
      ...[...this.keeping()].map(([node, c]): Copy => ({ node, main: false, ...c })),
    ];
    const workspaces = this.host.spaces.list().map((w) => {
      const name = (w as { name?: string }).name ?? w.key;
      return { workspace: w.key, node: this.host.spaces.machineOf(w.key), folders: CODE[name] ?? [folder(name, `octo-fake/${name}`, 0)] };
    });
    return { chats, workspaces };
  }

  call(method: string, p: Record<string, unknown>, ok: (said: string) => unknown): unknown {
    if (method === 'data.status') return this.status();
    if (method !== 'data.keep_copy') throw new Failure('refused', `the fake daemon does not serve ${method}`, { gate: 'unsupported' });
    const node = String(p.node);
    if (typeof p.on !== 'boolean') throw badRequest('on is true or false', 'on');
    const n = this.nodes().find((m) => m.id === node);
    if (!n) throw new Failure('not_found', `no such machine: ${node}`, { what: 'node' });
    if (p.on && !n.online) throw new Failure('refused', 'it is not linked to this main computer now', { gate: 'node' });
    if (p.on) this.keeping().set(node, { state: 'behind', behind_s: 5 });
    else this.keeping().delete(node);
    this.host.emit('nodes', 'nodes.changed');
    return ok(p.on ? 'Keeping a copy.' : 'Copy stopped.');
  }
}

const copies = new WeakMap<ModuleHost, FakeDataCopies>();
export function dataCopiesOf(d: ModuleHost): FakeDataCopies {
  let c = copies.get(d);
  if (!c) copies.set(d, (c = new FakeDataCopies(d)));
  return c;
}
