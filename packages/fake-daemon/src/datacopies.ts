// The fake daemon's data.status: which machines keep the tasks and chats, and per workspace where its folders are held.
// A shared machine keeps a copy; one offline has stopped.
import type { Methods } from '@handline/contract';
import { Failure } from '#src/errors.ts';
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

  constructor(host: ModuleHost) {
    this.host = host;
  }

  private nodes = (): { id: string; name: string; online: boolean; on: boolean }[] =>
    (this.host.admin.lentNodes(this.host.iso()) as { id: string; name: string; online: boolean; on: boolean }[]).map(
      ({ id, name, online, on }) => ({ id, name, online, on }),
    );

  /** Each shared machine's copy, by node id. */
  private keeping(): [string, Omit<Copy, 'node' | 'main'>][] {
    return this.nodes()
      .filter((n) => this.host.admin.shares.mode(n.id) !== 'off')
      .map((n, i) => [
        n.id,
        n.online
          ? { state: 'behind', behind_s: [40, 12, 3][i % 3] }
          : { state: 'stopped', since: new Date(Date.parse(this.host.iso()) - 2 * 3_600_000).toISOString() },
      ]);
  }

  private status(): Reply {
    const chats: Copy[] = [
      { node: MASTER_NODE, main: true, state: 'live' },
      ...this.keeping().map(([node, c]): Copy => ({ node, main: false, ...c })),
    ];
    const workspaces = this.host.spaces.list().map((w) => {
      const name = (w as { name?: string }).name ?? w.key;
      return { workspace: w.key, node: this.host.spaces.machineOf(w.key), folders: CODE[name] ?? [folder(name, `octo-fake/${name}`, 0)] };
    });
    const shareable = this.nodes().some((n) => this.host.admin.shares.mode(n.id) === 'off');
    return { chats, shareable, workspaces };
  }

  call(method: string): unknown {
    if (method === 'data.status') return this.status();
    throw new Failure('refused', `the fake daemon does not serve ${method}`, { gate: 'unsupported' });
  }
}

const copies = new WeakMap<ModuleHost, FakeDataCopies>();
export function dataCopiesOf(d: ModuleHost): FakeDataCopies {
  let c = copies.get(d);
  if (!c) copies.set(d, (c = new FakeDataCopies(d)));
  return c;
}
