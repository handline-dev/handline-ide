// The clusters this Mac joined past the one its own home joined (own-join.ts; docs/several-machines.md): per cluster an engine, a
// handlined in its own home joined to that master, runs its agents. The page reaches each master itself (pinned certificate, the
// engine's device token). "Make this Mac the master" promotes the engine in its own home.
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import type { ShellCluster } from '@handline/app-core/shared';
import { masterOf, type DaemonClient } from '@handline/client';
import { joinLink, loopbackDoor, masterUrl, type Door, type KeptCluster, type OfferInput, type SettingsFile } from '#src/mode.ts';
import { nodeIdOf, type Joined } from '#src/joined.ts';
import type { Cmd } from '#src/owner.ts';
import type { OwnJoin } from '#src/own-join.ts';
import { masterAsk, type MasterAsk } from '#src/pkg-follow.ts';
import { inviteId, inviteOf, type Invite } from '#src/invite.ts';
import type { Provider } from '#src/browser-signin.ts';

/** The engine's daemon, as owner.ts keeps one. */
export interface Engine {
  start(): Promise<void>;
  stop(): Promise<void>;
  /** Stops looking after it, once it is stopped for good. */
  close(): void;
  readonly state: string;
  readonly reason: string;
  onChange(f: () => void): void;
}

/** The shell's connection to a cluster's master with the engine's device token. */
export type MasterLink = Pick<DaemonClient, 'start' | 'close' | 'call' | 'onState' | 'state' | 'hello' | 'subscribe' | 'onEvent' | 'onGap'>;

export interface ClusterDeps {
  /** This Mac's own home: the engines' homes are beside it. */
  home: string;
  file: Pick<SettingsFile, 'read' | 'write'>;
  /** The node of the master a join link reaches, as its hello names it; '' when it does not answer or names none. */
  masterNode(link: string): Promise<string>;
  /** `hl device join <link>` on an engine's home, an invite's with the person's `name`; rejects with hl's reason. */
  join(link: string, home: string, name?: string): Promise<void>;
  /** `hl device join <invite> --sign-in-only` on an engine's home, with the browser's `code` for a new sign-in: the account's email. */
  signIn(link: string, home: string, code?: string): Promise<string>;
  /** The one-time code a browser sign-in at `server` with `provider` gives (browser-signin.ts). */
  browserCode(server: string, provider: Provider): Promise<string>;
  /** What the engine's home joined (joined.ts joinedOf), or, made that cluster's master, itself at its port; null for neither. */
  joined(home: string, port: number | undefined): Joined | null;
  /** The engine's protected store, removed with its home on Leave. */
  store(home: string): string;
  /** Listens on `port` to serve as master once made it; none for a cluster kept without one. */
  engine(home: string, port: number | undefined): Engine;
  /** Each connect goes by what the home holds then: a master that moved, or this Mac's engine made it. */
  link(current: () => Joined, relay: () => string | null): MasterLink;
  /** The mark the engine's runner leaves once its master no longer knows this Mac's device, with the worktrees whose work it could
   * not push; null for none. */
  removed(home: string): { kept: string[] } | null;
  /** A free port for a new engine. */
  port(): Promise<number>;
  /** node.promote on the engine's socket. */
  promote(home: string): Promise<{ number: number; handed_over: boolean }>;
  /** The list changed: a join, a leave, a master that answers or stops answering, a name learned. */
  changed(): void;
  /** This Mac's own home: a first join joins it, not a new engine; its cluster is the page's own ('' here). */
  own?: { join: OwnJoin; joined(): Joined | null; obeys(host: string, node: string): boolean; client(): Pick<MasterLink, 'call'> };
}

/** Where the engine of cluster `id` keeps its home: beside this Mac's own (~/.handline-clusters/<id>). */
export const engineHome = (home: string, id: string): string => path.join(`${path.resolve(home)}-clusters`, id);

interface Live {
  id: string;
  home: string;
  port: number | undefined;
  /** Read again at each change of the connection: its master and the owner's machines change as it moves. */
  joined: Joined;
  engine: Engine;
  starting: Promise<void>;
  link: MasterLink;
  /** A promote not answered yet: Leave and a second promote wait for its answer. */
  promoting: boolean;
}

/** The app around the engines, as each engine's heartbeat tells its master (app.json in its home): this app's version, the newer
 * one its update channel has ready ('' for none), that channel and its build's own ('' for a build that reads no updates). */
export interface AppState {
  version: string;
  ready: string;
  channel: string;
  own: string;
  /** How much of its update download is done, 0 to 100, while it downloads or holds a downloaded update. */
  progress?: number;
}

export class Clusters {
  private live = new Map<string, Live>();
  private app: AppState | null = null;
  /** What app.json says in each home, as written last. */
  private said = new Map<string, string>();
  private joining: Promise<unknown> = Promise.resolve();
  /** The invite sign-ins under way, by cluster id. */
  private signingIn = new Map<string, Promise<string>>();
  private d: ClusterDeps;
  constructor(d: ClusterDeps) {
    this.d = d;
  }

  /** At launch: an engine and a connection for each cluster kept. A kept one whose home joined nothing is dropped; one kept without a
   * port (joined before engines listened) gets one. */
  async start(): Promise<void> {
    for (const c of this.kept()) {
      const home = engineHome(this.d.home, c.id);
      const port = c.port ?? (await this.d.port());
      const j = this.d.joined(home, port);
      const removed = j?.led ? null : this.d.removed(home);
      if (removed) {
        this.forget(c.id, home, removed.kept);
        continue;
      }
      if (!j) {
        this.keep(this.kept().filter((k) => k.id !== c.id));
        continue;
      }
      if (port !== c.port) this.keep(this.kept().map((k) => (k.id === c.id ? { ...k, port } : k)));
      this.run({ id: c.id, home, port, joined: j });
    }
  }

  list(): ShellCluster[] {
    const names = new Map(this.kept().map((c) => [c.id, c.name]));
    return [...this.live.values()].map((l) => ({
      id: l.id,
      name: names.get(l.id) || l.joined.master.host,
      daemon: masterUrl(l.joined.master),
      ...relayOf(relayDoor(l)),
      token: l.joined.master.token,
      reachable: l.link.state === 'open',
      master: !!l.joined.led,
    }));
  }

  /** What cluster `id`'s engine home joined, now, and this Mac's node id there, and its relay door now; null for a cluster not joined. */
  engine(id: string): { joined: Joined; node: string; relay: string | null } | null {
    const l = this.live.get(id);
    return l ? { joined: l.joined, node: nodeIdOf(l.home), relay: relayDoor(l) } : null;
  }

  /** Each joined cluster's link to its master. */
  masters(): MasterLink[] {
    return [...this.live.values()].map((l) => l.link);
  }

  /** A daemon whose relay door the list carries started or stopped. */
  daemonChanged(): void {
    this.d.changed();
  }

  /** The doors the page may open, each with the certificate it pins: every cluster's master and the owner's machines it named, and the
   * engines' relay doors. */
  doors(): Door[] {
    const own = this.d.own?.joined();
    const live = [...this.live.values()];
    return [
      ...[...(own ? [own] : []), ...live.map((l) => l.joined)].flatMap((j) => [
        { addr: j.master.host, fp: j.master.fingerprint ?? '' },
        ...j.doors,
      ]),
      ...live.flatMap((l) => (l.port && !l.joined.led ? [{ addr: loopbackDoor(l.port), fp: '' }] : [])),
    ];
  }

  /** Joins the link's cluster: the first join takes this Mac's own home (OwnJoin), a later one (or one on a master of others' machines)
   * a new engine home. A master this Mac obeys already is refused before anything is made, whatever address or certificate the link
   * names it by. */
  join(i: OfferInput): Promise<ShellCluster> {
    const run = this.joining.then(() => this.joinNow(i)); // one at a time: two at once could both take the own home
    this.joining = run.catch(() => undefined);
    return run;
  }

  /** An invite's sign-in, on the engine home its ticket names: the email kept there already, else with `provider` a new browser
   * sign-in kept there; '' with no provider and none kept. A home whose sign-in fails is removed, so a home there is signed in. */
  signInInvite(link: string, provider?: Provider): Promise<string> {
    const i = inviteOf(link);
    if (!i) return Promise.reject(new Error('not an invite link'));
    const id = inviteId(i);
    const running = this.signingIn.get(id); // a second press, or the sheet opened again, waits on the sign-in already asked
    if (running) return running;
    const run = this.signInNow(link, i, provider).finally(() => this.signingIn.delete(id));
    this.signingIn.set(id, run);
    return run;
  }

  /** An invite declined after its sign-in: the home the sign-in made goes, unless this Mac joined with it. */
  async declineInvite(link: string): Promise<void> {
    const i = inviteOf(link);
    if (!i) throw new Error('not an invite link');
    const id = inviteId(i);
    await this.signingIn.get(id)?.catch(() => undefined);
    await this.joining; // a join under way keeps its home
    if (this.live.has(id)) return;
    const home = engineHome(this.d.home, id);
    if (fs.existsSync(home)) this.remove(home);
  }

  private async signInNow(link: string, i: Invite, provider?: Provider): Promise<string> {
    const home = engineHome(this.d.home, inviteId(i));
    if (this.live.has(inviteId(i))) throw new Error('This Mac is already in that cluster');
    if (fs.existsSync(home)) {
      try {
        return await this.d.signIn(link, home);
      } catch (e) {
        if (!provider) throw e;
        this.remove(home); // a kept sign-in that no longer works gives way to a new one
      }
    }
    if (!provider) return '';
    const code = await this.d.browserCode(i.server, provider);
    fs.mkdirSync(home, { recursive: true });
    try {
      return await this.d.signIn(link, home, code);
    } catch (e) {
      this.remove(home);
      throw e;
    }
  }

  /** Joins an invite's cluster as `name` on the home its sign-in made: never this Mac's own home, which keeps its board. */
  private async joinInvite(link: string, i: Invite, name: string): Promise<ShellCluster> {
    const id = inviteId(i);
    const home = engineHome(this.d.home, id);
    if (this.live.has(id)) throw new Error('This Mac is already in that cluster');
    if (!fs.existsSync(home)) throw new Error('Sign in first');
    if (!name) throw new Error('Name needed');
    const port = await this.d.port();
    await this.d.join(link, home, name);
    const j = this.d.joined(home, port);
    if (!j) throw new Error('the join kept no credential');
    this.keep([...this.kept(), { id, name: '', port }]);
    return this.run({ id, home, port, joined: j });
  }

  private async joinNow(i: OfferInput): Promise<ShellCluster> {
    const invite = inviteOf(i.link ?? '');
    if (invite) return this.joinInvite(i.link!, invite, i.name?.trim() ?? '');
    const link = joinLink(i); // a bad link throws before anything is made
    const node = await this.d.masterNode(link);
    const own = this.d.own?.joined();
    if (own && this.d.own?.obeys(new URL(link).searchParams.get('host') ?? '', node))
      throw new Error(`This Mac is already in ${own.master.host}`);
    const twin = node ? [...this.live.values()].find((l) => masterNodeOf(l) === node) : undefined;
    if (twin) throw new Error(`This Mac is already in ${this.list().find((c) => c.id === twin.id)?.name ?? twin.joined.master.host}`);
    if (this.d.own && (await this.d.own.join.takes())) {
      this.fresh(this.d.home); // before the join, whose restart makes it a runner: never the last master's ask, nor no app.json
      const j = await this.d.own.join.join(link);
      return { id: '', name: j.master.host, daemon: masterUrl(j.master), token: j.master.token, reachable: false, master: false };
    }
    const id = crypto.randomBytes(4).toString('hex');
    const port = await this.d.port();
    const home = engineHome(this.d.home, id);
    fs.mkdirSync(path.dirname(home), { recursive: true });
    fs.mkdirSync(home); // throws for an id taken already, whose home is not this join's to remove
    let j: Joined | null;
    try {
      await this.d.join(link, home);
      j = this.d.joined(home, port);
      if (!j) throw new Error('the join kept no credential');
    } catch (e) {
      this.remove(home);
      throw e;
    }
    this.keep([...this.kept(), { id, name: '', port }]);
    return this.run({ id, home, port, joined: j });
  }

  /** Leaves a cluster: Off there, so its agents here hand over, then this Mac's device revoked, the engine stopped and its home
   * removed. A master that does not answer, or refuses, is no reason to stay: the device stays listed there until its owner revokes it. */
  async leave(id: string): Promise<void> {
    if (id === '' && this.d.own) {
      await this.d.own.join.leave();
      return this.clear(this.d.home);
    }
    const l = this.live.get(id);
    if (!l) throw new Error('this Mac has not joined that cluster');
    if (l.joined.led) throw new Error("this Mac is that cluster's master: make another of its devices the master first");
    if (l.promoting) throw new Error("this Mac is being made that cluster's master");
    this.live.delete(id); // a second Leave meanwhile finds nothing to leave
    this.d.changed();
    if (l.link.state === 'open') {
      // The revoke ends this very connection, and a call on a lost one waits for a reconnect that never comes: closing it fails the call.
      l.link.onState((s) => s !== 'open' && l.link.close());
      const device = l.joined.master.device;
      const node = nodeIdOf(l.home);
      if (node)
        await l.link.call('setting.set', { key: 'on', device: node, value: false, request_id: `leave-off-${id}` }).catch(() => undefined);
      await l.link.call('device.revoke', { device, request_id: `leave-revoke-${id}` }).catch(() => undefined);
    }
    await this.end(l, this.d.removed(l.home)?.kept ?? []);
  }

  /** Drops each cluster whose master no longer knows this Mac's device (revoked there, or taken by a join again): its engine's runner
   * marks its home so once it has ended its sessions, so removing the device on the master leaves nothing running here. */
  async dropRemoved(): Promise<void> {
    for (const l of [...this.live.values()]) {
      const removed = l.joined.led || l.promoting ? null : this.d.removed(l.home);
      if (!removed || this.live.get(l.id) !== l) continue;
      this.live.delete(l.id);
      this.d.changed();
      await this.end(l, removed.kept).catch((e: unknown) => console.error(`clusters: ${l.id} was removed and is not dropped:`, e));
    }
  }

  /** Stops a cluster's engine and forgets it, taken off the list already. */
  private async end(l: Live, kept: string[]): Promise<void> {
    l.link.close();
    await l.starting; // a stop asked while it starts would wait on the start and stop nothing
    await l.engine.stop();
    if (l.engine.state !== 'stopped') {
      this.live.set(l.id, l); // still listed, so it can be tried again
      this.d.changed();
      throw new Error(`its engine did not stop: ${l.engine.reason}`);
    }
    l.engine.close();
    this.forget(l.id, l.home, kept);
  }

  /** Drops a cluster from the kept list and removes its engine's home, which stays on disk while it holds work not pushed. */
  private forget(id: string, home: string, kept: string[]): void {
    this.keep(this.kept().filter((k) => k.id !== id));
    if (kept.length) console.error(`clusters: ${home} stays on disk: ${kept.join(', ')} hold work that was not pushed`);
    else this.remove(home);
  }

  /** The shell's connection came up or changed: the own home's board and its workspaces still to add follow it. */
  ownConnected(): void {
    this.d.own?.join.connected();
  }

  /** Makes this Mac that cluster's master: its engine takes the board over, handed by the master or, when it is gone, from its copy, and
   * starts again as master. The connection follows by itself, as it follows any master that moves. */
  async promote(id: string): Promise<{ number: number; handed_over: boolean }> {
    const l = this.live.get(id);
    if (!l) throw new Error('this Mac has not joined that cluster');
    if (l.joined.led) throw new Error("this Mac is that cluster's master already");
    if (l.promoting) throw new Error("this Mac is being made that cluster's master");
    l.promoting = true;
    try {
      return await this.d.promote(l.home);
    } finally {
      l.promoting = false;
      l.joined = this.d.joined(l.home, l.port) ?? l.joined;
      this.d.changed();
    }
  }

  private run({ id, home, port, joined }: { id: string; home: string; port: number | undefined; joined: Joined }): ShellCluster {
    this.say(home);
    const engine = this.d.engine(home, port);
    const now = { joined }; // the link reads it at each connect, so it exists before the link
    const link = this.d.link(
      () => now.joined,
      () => relayDoor({ engine, port, joined: now.joined }),
    );
    const l: Live = Object.assign(now, {
      id,
      home,
      port,
      engine,
      starting: engine.start(),
      link,
      promoting: false,
    });
    this.live.set(id, l);
    engine.onChange(() => this.live.get(id) === l && this.d.changed());
    link.onState((s) => {
      l.joined = this.d.joined(home, port) ?? l.joined;
      if (s === 'open') this.learnName(id, link);
      this.d.changed();
    });
    void untilUp(() => (this.live.get(id) === l ? link.start() : Promise.resolve()));
    this.d.changed();
    return this.list().find((c) => c.id === id)!;
  }

  /** The homes whose runner obeys a master, each with the shell's connection to it: the own home once joined (the shell's own
   * connection), then each engine's. */
  private runners(): { home: string; link: Pick<MasterLink, 'call'> }[] {
    const own = this.d.own?.joined() ? [{ home: this.d.home, link: this.d.own.client() }] : [];
    return [...own, ...[...this.live.values()].map((l) => ({ home: l.home, link: l.link }))];
  }

  /** Tells each runner's master, through its heartbeat, what this app runs and has ready. */
  tellApp(a: AppState): void {
    this.app = a;
    for (const r of this.runners()) this.say(r.home);
  }

  /** app.json in `home`, written only when it would change. */
  private say(home: string): void {
    if (!this.app) return;
    const text = JSON.stringify(this.app);
    if (this.said.get(home) === text) return;
    if (writeApp(home, this.app)) this.said.set(home, text);
  }

  /** A home about to become a runner: no ask of a master it obeyed before, and app.json as this app is now. */
  private fresh(home: string): void {
    this.clear(home);
    this.say(home);
  }

  /** Neither file in `home`: its runner is gone, and what it kept is no master's ask any more. */
  private clear(home: string): void {
    this.said.delete(home);
    for (const f of ['app.json', 'app-update.json']) fs.rmSync(path.join(home, f), { force: true });
  }

  /** What a master asks of this app through a runner (app-update.json, where it keeps node.heartbeat's app_update), with the shell's
   * connection to that master; null while no master asks (none reached, or one that runs no release). */
  masterAsk(): { ask: MasterAsk; link: Pick<MasterLink, 'call'> } | null {
    for (const r of this.runners()) {
      try {
        const text = fs.readFileSync(path.join(r.home, 'app-update.json'), 'utf8');
        const ask = masterAsk(JSON.parse(text));
        if (ask) return { ask, link: r.link };
      } catch {
        /* none asked through this runner */
      }
    }
    return null;
  }

  /** Update pressed here: the master that asks updates every machine, this Mac with them. */
  async updateAll(): Promise<void> {
    const m = this.masterAsk();
    if (!m) throw new Error('the master is not reached');
    const r = await m.link.call('devices.update_all', {});
    if (r.updated.length === 0) throw new Error(r.refused[0] ? `${r.refused[0].name}: ${r.refused[0].reason}` : 'nothing to update');
  }

  /** The cluster's name, as its master's hello gives it, kept for when it does not answer. */
  private learnName(id: string, link: MasterLink): void {
    const name = (link.hello?.capabilities as { cluster_name?: unknown } | undefined)?.cluster_name;
    if (typeof name !== 'string' || !name) return;
    const kept = this.kept();
    if (kept.find((c) => c.id === id)?.name === name) return;
    this.keep(kept.map((c) => (c.id === id ? { ...c, name } : c)));
  }

  private kept(): KeptCluster[] {
    return this.d.file.read().clusters ?? [];
  }

  private keep(clusters: KeptCluster[]): void {
    this.d.file.write({ ...this.d.file.read(), clusters });
  }

  private remove(home: string): void {
    fs.rmSync(this.d.store(home), { recursive: true, force: true });
    fs.rmSync(home, { recursive: true, force: true });
  }
}

/** Where an engine's daemon carries a connection to its master over the relay; null while it does not run, so the device token is not
 * sent to whatever else took its port, and once it is the master itself. */
const relayDoor = (l: Pick<Live, 'engine' | 'port' | 'joined'>): string | null =>
  l.port && !l.joined.led && l.engine.state === 'running' ? loopbackDoor(l.port) : null;

/** A cluster's relay door, as the page opens it. */
export const relayOf = (door: string | null): Pick<ShellCluster, 'relay'> => (door ? { relay: `ws://${door}/rpc` } : {});

/** The node of the master an engine obeys: its link's hello, or what its home kept of it before that answered. */
const masterNodeOf = (l: Live): string => masterOf(l.link.hello)?.node ?? l.joined.floor?.node ?? '';

/** app.json in an engine's home, replaced whole so its heartbeat never reads half of it. A write that fails leaves the master with what
 * it heard last: it never stops a join, an engine's start or the app's own update. */
function writeApp(home: string, a: AppState): boolean {
  const file = path.join(home, 'app.json');
  try {
    const { version, ready, channel, own, progress } = a;
    fs.writeFileSync(`${file}.tmp`, JSON.stringify({ version, ready, channel, own, progress }), { mode: 0o600 });
    fs.renameSync(`${file}.tmp`, file);
    return true;
  } catch (e) {
    console.error(`clusters: ${file} not written:`, e);
    return false;
  }
}

/** Runs `f` until it stops throwing, two seconds apart. */
export async function untilUp(f: () => Promise<unknown>): Promise<void> {
  for (;;) {
    try {
      return void (await f());
    } catch {
      await new Promise((r) => setTimeout(r, 2000));
    }
  }
}

/** The environment of a cluster engine's processes (its daemon, and the hl that joins it): this app's, on the engine's home, with
 * none of the HANDLINE_ variables that name this Mac's own daemon (its socket, listener, tmux server, binaries); a test's stand-in
 * user home stays. */
export function engineEnv(home: string, pathVar?: string): NodeJS.ProcessEnv {
  const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('HANDLINE_') || k === 'HANDLINE_TEST_ROOT'));
  return { ...env, ...(pathVar ? { PATH: pathVar } : {}), HANDLINE_HOME: home };
}

export interface EngineOpts {
  env: (k: string) => string | undefined;
  root: string;
  home: string;
  listen: string | undefined;
  /** This Mac's own home: the engine serves the network_addresses chosen there, read live, never copied into its own, and its sessions
   * log in with the account folders there, by path (a login is keyed by its folder's path). */
  ownHome: string;
}

/** The engine's command: its home, this Mac's own logins, its door once made the master, and the addresses this Mac's own daemon was
 * told to serve. */
export function engineCmd(o: EngineOpts, pathVar: string): Cmd {
  return {
    file: o.env('HANDLINED') ?? `${o.root}/go/handlined`,
    args: ['-home', o.home, ...(o.listen ? ['-listen', o.listen, '-addresses-home', o.ownHome] : [])],
    env: { ...engineEnv(o.home, pathVar), HANDLINE_ACCOUNTS_HOME: path.resolve(o.ownHome) },
  };
}
