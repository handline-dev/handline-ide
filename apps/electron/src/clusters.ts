// The clusters this Mac joined (docs/several-machines.md): per cluster the shell runs an engine, a handlined in its own home joined
// to that cluster's master, so it runs that cluster's agents once set to Run. The page reaches each master itself (pinned certificate,
// the engine's device token). "Make this Mac the master" promotes the engine in its own home; this Mac's own daemon stays as it is.
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import type { ShellCluster } from '@handline/app-core';
import type { DaemonClient } from '@handline/client';
import { joinLink, masterUrl, type Door, type KeptCluster, type OfferInput, type SettingsFile } from '#src/mode.ts';
import type { Joined } from '#src/joined.ts';
import type { Cmd } from '#src/owner.ts';
import { askedChannel } from '#src/channel-pick.ts';
import type { UpdateChannel } from '#src/update-channel.ts';

/** The engine's daemon, as owner.ts keeps one. */
export interface Engine {
  start(): Promise<void>;
  stop(): Promise<void>;
  /** Stops looking after it, once it is stopped for good. */
  close(): void;
  readonly state: string;
  readonly reason: string;
}

/** The shell's connection to a cluster's master with the engine's device token. */
export type MasterLink = Pick<DaemonClient, 'start' | 'close' | 'call' | 'onState' | 'state' | 'hello' | 'subscribe' | 'onEvent' | 'onGap'>;

export interface ClusterDeps {
  /** This Mac's own home: the engines' homes are beside it. */
  home: string;
  file: Pick<SettingsFile, 'read' | 'write'>;
  /** `hl device join <link>` on an engine's home; rejects with hl's reason. */
  join(link: string, home: string): Promise<void>;
  /** What the engine's home joined (joined.ts joinedOf), or, made that cluster's master, itself at its port; null for neither. */
  joined(home: string, port: number | undefined): Joined | null;
  /** The engine's protected store, removed with its home on Leave. */
  store(home: string): string;
  /** Listens on `port` to serve as master once made it; none for a cluster kept without one. */
  engine(home: string, port: number | undefined): Engine;
  /** Each connect goes by what the home holds then: a master that moved, or this Mac's engine made it. */
  link(current: () => Joined): MasterLink;
  /** A free port for a new engine. */
  port(): Promise<number>;
  /** node.promote on the engine's socket. */
  promote(home: string): Promise<{ number: number; handed_over: boolean }>;
  /** The list changed: a join, a leave, a master that answers or stops answering, a name learned. */
  changed(): void;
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
  /** Told each time a connect to the master fails, so a Run asked before the link opened is not left waiting. */
  failed: Set<(e: unknown) => void>;
}

/** The app around the engines, as each engine's heartbeat tells its master (app.json in its home): this app's version, the newer
 * one its update channel has ready ('' for none), that channel and its build's own ('' for a build that reads no updates). */
export interface AppState {
  version: string;
  ready: string;
  channel: string;
  own: string;
}

/** What a master asked of this app through an engine: app-update.json, where its runner keeps node.heartbeat's app_update. */
export interface AppUpdate {
  version: string;
  auto: boolean;
}

export class Clusters {
  private live = new Map<string, Live>();
  private app: AppState | null = null;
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
      token: l.joined.master.token,
      reachable: l.link.state === 'open',
      master: !!l.joined.led,
    }));
  }

  /** Each joined cluster's link to its master. */
  masters(): MasterLink[] {
    return [...this.live.values()].map((l) => l.link);
  }

  /** The doors the page may open, each with the certificate it pins: every cluster's master and the owner's machines it named. */
  doors(): Door[] {
    return [...this.live.values()].flatMap((l) => [
      { addr: l.joined.master.host, fp: l.joined.master.fingerprint ?? '' },
      ...l.joined.doors,
    ]);
  }

  /** Joins the cluster whose Connect a device made the link: a new engine home joins its master, then its engine starts. */
  async join(i: OfferInput): Promise<ShellCluster> {
    const link = joinLink(i); // a bad link throws before anything is made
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

  /** Sets this Mac to Run in that cluster, through the shell's connection to its master (a join's Let it run agents on this Mac). */
  async lend(id: string): Promise<void> {
    const l = this.live.get(id);
    if (!l) throw new Error('this Mac has not joined that cluster');
    if (l.link.state !== 'open') await opened(l);
    await l.link.call('device.set', { device: l.joined.master.device, lending: 'run', request_id: `join-run-${id}` });
  }

  /** Leaves a cluster: Off there, so its agents here hand over, then this Mac's device revoked, the engine stopped and its home
   * removed. A master that does not answer, or refuses, is no reason to stay: the device stays listed there until its owner revokes it. */
  async leave(id: string): Promise<void> {
    const l = this.live.get(id);
    if (!l) throw new Error('this Mac has not joined that cluster');
    if (l.joined.led) throw new Error("this Mac is that cluster's master: make another of its machines the master first");
    if (l.promoting) throw new Error("this Mac is being made that cluster's master");
    this.live.delete(id); // a second Leave meanwhile finds nothing to leave
    this.d.changed();
    if (l.link.state === 'open') {
      // The revoke ends this very connection, and a call on a lost one waits for a reconnect that never comes: closing it fails the call.
      l.link.onState((s) => s !== 'open' && l.link.close());
      const device = l.joined.master.device;
      await l.link.call('device.set', { device, lending: 'off', request_id: `leave-off-${id}` }).catch(() => undefined);
      await l.link.call('device.revoke', { device, request_id: `leave-revoke-${id}` }).catch(() => undefined);
    }
    l.link.close();
    await l.starting; // a stop asked while it starts would wait on the start and stop nothing
    await l.engine.stop();
    if (l.engine.state !== 'stopped') {
      this.live.set(id, l); // still listed, so Leave can be tried again
      this.d.changed();
      throw new Error(`its engine did not stop: ${l.engine.reason}`);
    }
    l.engine.close();
    this.keep(this.kept().filter((k) => k.id !== id));
    this.remove(l.home);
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
    if (this.app) writeApp(home, this.app);
    const engine = this.d.engine(home, port);
    const now = { joined }; // the link reads it at each connect, so it exists before the link
    const link = this.d.link(() => now.joined);
    const l: Live = Object.assign(now, {
      id,
      home,
      port,
      engine,
      starting: engine.start(),
      link,
      promoting: false,
      failed: new Set<(e: unknown) => void>(),
    });
    this.live.set(id, l);
    link.onState((s) => {
      l.joined = this.d.joined(home, port) ?? l.joined;
      if (s === 'open') this.learnName(id, link);
      this.d.changed();
    });
    const tell = (e: unknown) => {
      l.failed.forEach((f) => f(e));
      throw e;
    };
    void untilUp(() => (this.live.get(id) === l ? link.start().catch(tell) : Promise.resolve()));
    this.d.changed();
    return this.list().find((c) => c.id === id)!;
  }

  /** Tells each engine's master, through its heartbeat, what this app runs and has ready. */
  tellApp(a: AppState): void {
    if (this.app && JSON.stringify(this.app) === JSON.stringify(a)) return; // a download's progress changes nothing here
    this.app = a;
    for (const l of this.live.values()) writeApp(l.home, a);
  }

  /** The app update a master asked for through any engine; one asked by an Update before one on Auto. */
  appUpdate(): AppUpdate | null {
    const asked = [...this.live.values()].flatMap((l) => {
      try {
        const text = fs.readFileSync(path.join(l.home, 'app-update.json'), 'utf8');
        const u = JSON.parse(text) as Partial<AppUpdate>;
        return typeof u.version === 'string' && u.version ? [{ version: u.version, auto: u.auto === true }] : [];
      } catch {
        return [];
      }
    });
    return asked.find((u) => !u.auto) ?? asked[0] ?? null;
  }

  /** The update channel a master asked this app to read through an engine (app-channel.json, node.heartbeat's app_channel): a
   * channel, null for the build's own; undefined when none asked. Each file is taken once: the runner writes it again while the ask
   * stands, so a pick made here later is not undone by an ask already taken. */
  appChannel(): UpdateChannel | null | undefined {
    let asked: UpdateChannel | null | undefined;
    for (const l of this.live.values()) {
      const file = path.join(l.home, 'app-channel.json');
      try {
        const text = fs.readFileSync(file, 'utf8');
        fs.rmSync(file, { force: true });
        const pick = askedChannel(pickOf(text));
        if (pick !== undefined) asked = pick;
      } catch {
        /* none asked through this engine */
      }
    }
    return asked;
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

/** The link to the master opens, or its next connect fails. */
function opened(l: Live): Promise<void> {
  return new Promise((ok, fail) => {
    const done = () => {
      off();
      l.failed.delete(no);
    };
    const off = l.link.onState((s) => {
      if (s !== 'open') return;
      done();
      ok();
    });
    const no = (e: unknown) => {
      done();
      return fail(new Error(`the master did not answer: ${e instanceof Error ? e.message : String(e)}`));
    };
    l.failed.add(no);
  });
}

/** app.json in an engine's home, replaced whole so its heartbeat never reads half of it. A write that fails leaves the master with what
 * it heard last: it never stops a join, an engine's start or the app's own update. */
function writeApp(home: string, a: AppState): void {
  const file = path.join(home, 'app.json');
  try {
    fs.writeFileSync(`${file}.tmp`, JSON.stringify({ version: a.version, ready: a.ready, channel: a.channel, own: a.own }), {
      mode: 0o600,
    });
    fs.renameSync(`${file}.tmp`, file);
  } catch (e) {
    console.error(`clusters: ${file} not written:`, e);
  }
}

/** The pick of app-channel.json's text: '' (the build's own) is null. */
function pickOf(text: string): unknown {
  const pick = (JSON.parse(text) as { pick?: unknown }).pick;
  return pick === '' ? null : pick;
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
