// This Mac's own home joining a cluster, as `hl device join` does on a machine without the app (docs/several-machines.md section 1): its
// daemon starts again as a runner, which sets its board aside unchanged, and the page's board is the cluster's. Its workspaces go to the
// cluster as projects on this Mac. Leaving removes the credential only, and its daemon starts again on the board it set aside.
import fs from 'node:fs';
import { RpcError } from '@handline/client';
import type { AccountTeam } from '#src/account.ts';
import { nodeIdOf, type Joined, type Removed } from '#src/joined.ts';
import { removedNote, type ShellNote } from '#src/notes.ts';

export interface OwnJoinDeps {
  home: string;
  /** Where the workspaces still to add are kept until each is added (outside the home, which agents write). */
  pending: string;
  /** What the own home joined now; null for nothing. */
  joined(): Joined | null;
  /** The own board's workspaces, read as its founder before the join. */
  workspaces(): Promise<Workspace[]>;
  /** Whether the own daemon is the master of another machine: then a join makes an engine, and its board stays. */
  leadsOthers(): Promise<boolean>;
  /** `hl device join <link>` on `home`; rejects with hl's reason. */
  join(link: string, home: string): Promise<void>;
  /** Whether the own daemon runs a board of its own now, not as a runner. */
  runsBoard(): Promise<boolean>;
  /** Whether the master `j` names refuses this Mac's device: it was removed there. */
  refused(j: Joined): Promise<boolean>;
  /** Starts the own daemon again: a runner once joined, the master of its own board once left. */
  restart(): Promise<void>;
  /** A call at the master the own home obeys, through the shell's connection. */
  call(method: string, params: Record<string, unknown>): Promise<unknown>;
  /** Calls made at master `j` on a connection of their own, closed after, given up after a while: Leave's revoke ends the connection
   * it goes on, and the shell's must not dial again with the revoked token. */
  once(j: Joined, calls: (call: (method: string, params: Record<string, unknown>) => Promise<unknown>) => Promise<void>): Promise<void>;
  /** Removes the master credential from the own home's protected store, and nothing else there. */
  forget(): void;
  /** The own home joined or left: the page goes to its new board; whether it loads again for it. */
  changed(): boolean;
  /** The name the master the own home obeys gives its cluster; '' when it said none. */
  clusterName(): string;
  /** Keeps a note the page shows once, the page that loads next unless `tell` gives it to this one. */
  note(note: ShellNote): void;
  tell(): void;
  /** The mark the own home's runner left when its cluster removed it; null for none. */
  removed(): Removed | null;
  clearRemoved(): void;
  log(line: string): void;
}

export interface Workspace {
  name: string;
  folder: string;
}

export class OwnJoin {
  private d: OwnJoinDeps;
  private copying: Promise<void> | null = null;
  /** The join, Leave or settling under way, until the daemon has started again for it. */
  private moving: Promise<unknown> | null = null;
  /** The device token whose join the daemon is known to have followed. */
  private followed = '';
  /** The device token joined with at the timer's last look. */
  private seen = '';
  /** A join from the app is under way: it starts the daemon again itself. */
  private joining = false;
  constructor(d: OwnJoinDeps) {
    this.d = d;
  }

  /** Whether a join takes the own home: it joined nothing, and is the master of no other machine. */
  async takes(): Promise<boolean> {
    return !this.d.joined() && !(await this.d.leadsOthers());
  }

  /** Whether the cluster the own home joined removed this Mac: a join may take the home from it. */
  async lost(): Promise<boolean> {
    const j = this.d.joined();
    return !!j && (!!this.d.removed() || (await this.d.refused(j)));
  }

  /** Follows a join made beside the open app (`hl device join`): the daemon still on its own board starts again as a runner, and the page
   * goes to the cluster. Waits out a move already under way. Whether the home came to its cluster meanwhile. */
  async settle(): Promise<boolean> {
    if (this.moving) return this.settled();
    const j = this.d.joined();
    if (!j || this.joining || j.master.token === this.followed) return false;
    const board = await this.d.runsBoard();
    if (this.moving) return this.settled();
    if (!board || this.joining) return false;
    await this.move(async () => {
      this.followed = j.master.token; // once: a daemon that does not come up as a runner is not started over and over
      try {
        await this.d.restart();
      } finally {
        this.moved(`Joined ${j.master.host}`);
      }
    });
    return true;
  }

  /** settle, from the app's timer: only for a join seen twice in a row, as a daemon that hands its board to another Mac joins it and
   * then starts again by itself. */
  async look(): Promise<void> {
    const token = this.d.joined()?.master.token ?? '';
    const again = token !== '' && token === this.seen;
    this.seen = token;
    if (again) await this.settle();
  }

  private async settled(): Promise<boolean> {
    await this.moving?.catch(() => undefined);
    return !!this.d.joined();
  }

  private move<T>(f: () => Promise<T>): Promise<T> {
    const run = f().finally(() => {
      if (this.moving === run) this.moving = null;
    });
    this.moving = run;
    return run;
  }

  /** Joins the own home to the link's master; its workspaces are read first and added once its daemon runs as a runner. A home whose
   * cluster removed it (lost) set its board aside already, so it brings none. */
  async join(link: string): Promise<Joined> {
    return this.takeHome(async () => {
      await this.d.join(link, this.d.home);
      const joined = this.d.joined();
      if (!joined) throw new Error('the join kept no credential');
      return joined;
    });
  }

  async openAccount(open: (useOwnHome: boolean) => Promise<AccountTeam>): Promise<AccountTeam> {
    if (!(await this.takes())) return open(false);
    let result: AccountTeam | undefined;
    await this.takeHome(async () => {
      result = await open(true);
      return result.ok && result.status === 'ready' && result.id === '' ? this.d.joined() : null;
    });
    return result ?? { ok: false, code: 'unavailable' };
  }

  private async takeHome<T extends Joined | null>(join: () => Promise<T>): Promise<T> {
    const list = this.d.joined() ? [] : await this.d.workspaces();
    writeJson(this.d.pending, list);
    let j: T;
    this.joining = true;
    try {
      j = await join();
    } catch (e) {
      fs.rmSync(this.d.pending, { force: true });
      throw e;
    } finally {
      this.joining = false;
    }
    if (!j) {
      fs.rmSync(this.d.pending, { force: true });
      return j;
    }
    this.d.clearRemoved(); // of the cluster it was in before
    this.followed = j.master.token;
    this.moved(`Joined ${j.master.host}`);
    void this.move(() => this.d.restart())
      .then(() => this.copy())
      .catch((e: unknown) => this.d.log(`the daemon did not start again as a runner after the join: ${String(e)}`));
    return j;
  }

  /** Leaves the cluster the own home joined: Off there and this Mac's device revoked, as an engine's Leave does, then the credential
   * goes and the daemon starts again on the board it set aside. A master that does not answer is no reason to stay. */
  async leave(): Promise<void> {
    if (this.moving) await this.settled(); // a join's restart: the one after the credential goes must be another
    return this.move(() => this.leaveNow());
  }

  private async leaveNow(): Promise<void> {
    const j = this.d.joined();
    if (!j) throw new Error('this Mac has not joined a cluster');
    const node = nodeIdOf(this.d.home);
    const name = this.d.clusterName() || j.master.host;
    this.d.forget(); // first: the revoke ends the shell's connection at the master, which must not dial it again with that token
    fs.rmSync(this.d.pending, { force: true });
    await this.d
      .once(j, async (call) => {
        if (node)
          await call('setting.set', { key: 'on', device: node, value: false, request_id: `leave-off-${node}` }).catch(() => undefined);
        await call('device.revoke', { device: j.master.device, request_id: `leave-revoke-${node}` });
      })
      .catch(() => undefined);
    try {
      await this.d.restart();
    } finally {
      this.d.clearRemoved(); // its runner may mark the revoke as a removal before the restart: a Leave is said as one
      this.moved(`Left ${name}`);
    }
  }

  /** The page goes to the own home's new board and shows `note` there, or here when it stays. */
  private moved(note: ShellNote): void {
    this.d.note(note);
    if (!this.d.changed()) this.d.tell();
  }

  /** The shell's connection came up or changed: the page follows the board, and workspaces a quit left are added. */
  connected(): void {
    if (this.moving) return; // the join or Leave under way moves the page itself, once the daemon is back
    const removed = this.d.joined() ? null : this.d.removed();
    if (removed) {
      this.d.clearRemoved();
      this.moved(removedNote(removed, '', { own: true }));
    } else this.d.changed();
    void this.copy();
  }

  /** Adds each workspace still pending to the cluster, on this Mac, once: one whose folder the cluster has on this Mac already is
   * skipped. Tried again until the master answers; one the master refuses is dropped and logged. */
  copy(): Promise<void> {
    this.copying ??= this.copyAll().finally(() => (this.copying = null));
    return this.copying;
  }

  private async copyAll(): Promise<void> {
    for (;;) {
      if (!this.d.joined()) return;
      try {
        return await this.copyOnce();
      } catch (e) {
        if (e instanceof RpcError && e.code !== 'transport') return this.d.log(`workspaces not added to the cluster: ${e.message}`);
        await new Promise((r) => setTimeout(r, 2000));
      }
    }
  }

  private async copyOnce(): Promise<void> {
    const file = this.d.pending;
    let left = readJson(file);
    if (!left) return;
    const node = nodeIdOf(this.d.home);
    const there = ((await this.d.call('workspaces.list', {})) as { workspaces: { machine?: string; folders?: string[] }[] }).workspaces;
    const has = (w: Workspace) => there.some((t) => t.machine === node && (t.folders ?? []).includes(w.folder));
    for (const w of [...left]) {
      if (!has(w)) {
        await this.create(w, node);
      }
      left = left.filter((x) => x !== w);
      writeJson(file, left);
    }
    fs.rmSync(file, { force: true });
  }

  /** workspace.create on this Mac; a name the cluster has taken already gives way to one made from the folder's. */
  private async create(w: Workspace, node: string): Promise<void> {
    const create = (name?: string) =>
      this.d.call('workspace.create', {
        ...(name && { name }),
        folder: w.folder,
        machine: node,
        request_id: `join-copy-${node}-${name ?? ''}${w.folder}`,
      });
    try {
      await create(w.name).catch((e: unknown) => {
        if (e instanceof RpcError && e.code === 'bad_request' && e.data?.field === 'name') return create();
        throw e;
      });
    } catch (e) {
      if (!(e instanceof RpcError) || e.code === 'transport') throw e;
      this.d.log(`workspace ${w.name} (${w.folder}) not added to the cluster: ${e.message}`);
    }
  }
}

function readJson(file: string): Workspace[] | null {
  try {
    const v = JSON.parse(fs.readFileSync(file, 'utf8')) as unknown;
    return Array.isArray(v) ? v.filter((w): w is Workspace => typeof w?.name === 'string' && typeof w?.folder === 'string') : null;
  } catch {
    return null;
  }
}

function writeJson(file: string, v: Workspace[]): void {
  fs.writeFileSync(`${file}.tmp`, JSON.stringify(v));
  fs.renameSync(`${file}.tmp`, file);
}
