// The shell's side of window.handline (docs/electron-bridge.md): what the page last said, and the check each call passes.
// Electron's own objects are injected, so this runs under node.
import { PAGE_SETTINGS, type Fail, type ShellCluster, type ShellDaemon, type UpdateLooked } from '@handline/app-core';
import type { Methods } from '@handline/client';
import type { CliState } from '#src/cli.ts';
import { UPDATE_ACTS, type UpdateAct, type UpdateView } from '#src/update-flow.ts';
import { doorsOf, type Door, type OfferInput } from '#src/mode.ts';
import { isChannel, type UpdateChannel } from '#src/update-channel.ts';

export const CHANNELS = {
  screen: 'handline:screen',
  unsent: 'handline:unsent',
  minSize: 'handline:minSize',
  navigate: 'handline:navigate',
  fullScreen: 'handline:full-screen',
  deviceToken: 'handline:device-token',
  pairAgain: 'handline:pairAgain',
  openPath: 'handline:openPath',
  openIn: 'handline:openIn',
  openInApps: 'handline:openInApps',
  compose: 'handline:compose',
  cancelCompose: 'handline:cancelCompose',
  follow: 'handline:follow',
  checkUpdate: 'handline:checkUpdate',
  build: 'handline:build',
  restartDaemon: 'handline:restartDaemon',
  cli: 'handline:cli',
  linkCli: 'handline:linkCli',
  clusters: 'handline:clusters',
  joinCluster: 'handline:joinCluster',
  leaveCluster: 'handline:leaveCluster',
  promoteCluster: 'handline:promoteCluster',
  update: 'handline:update',
  updateChannel: 'handline:updateChannel',
  setUpdateChannel: 'handline:setUpdateChannel',
  setDownloadAhead: 'handline:setDownloadAhead',
  daemon: 'handline:daemon',
  startDaemon: 'handline:startDaemon',
  stopDaemon: 'handline:stopDaemon',
  updateAct: 'handline:updateAct',
  token: 'handline:token',
  pickFolder: 'handline:pickFolder',
  settingsGet: 'handline:settingsGet',
  settingsSet: 'handline:settingsSet',
  capturePreview: 'handline:capturePreview',
  pickElement: 'handline:pickElement',
  cancelPick: 'handline:cancelPick',
  webTab: 'handline:webTab',
  webTabsReady: 'handline:webTabsReady',
  webTabNotice: 'handline:webTabNotice',
  webTabSize: 'handline:webTabSize',
  webTabDevTools: 'handline:webTabDevTools',
  deviceShot: 'handline:deviceShot',
  deviceTap: 'handline:deviceTap',
  deviceList: 'handline:deviceList',
  deviceSwipe: 'handline:deviceSwipe',
  deviceText: 'handline:deviceText',
  keepDoors: 'handline:keepDoors',
  note: 'handline:note',
  macAccess: 'handline:macAccess',
  fixMacAccess: 'handline:fixMacAccess',
} as const;

/** The part of an IPC event this checks: the frame that sent it. */
export interface Sender {
  senderFrame: { url: string; parent: unknown } | null;
}

export type Reply = { ok: true } | Fail<'bad_request'>;
const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });

/** True only for the window's top frame, on the origin the shell serves. */
export function fromWindow(e: Sender, origin: string): boolean {
  const f = e.senderFrame;
  if (!f || f.parent !== null) return false;
  try {
    return new URL(f.url).origin === origin;
  } catch {
    return false;
  }
}

const MAX_NAME = 512;

/** What the page last told the shell. `unsent` is null until the page has called it once: until then the shell probes the page itself. */
export class Page {
  agent: string | null = null;
  unsent: boolean | null = null;
  private origin: string;
  constructor(origin: string) {
    this.origin = origin;
  }

  screen(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isObject(arg, ['agent'])) return bad('screen takes { agent }');
    const agent = arg.agent;
    if (agent !== null && (typeof agent !== 'string' || agent.length > MAX_NAME)) return bad('agent is a name or null');
    this.agent = agent;
    return { ok: true };
  }

  setUnsent(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'boolean') return bad('unsent takes true or false');
    this.unsent = arg;
    return { ok: true };
  }
}

export interface ConnectionDeps {
  /** The follow-main state, or null in a build that does not follow main. */
  follow(): { sha: string; state: 'current' | 'available' | 'updating' | 'ready' | 'failed'; next: string | null } | null;
  /** The build the app is, and whether the daemon here is one it can move onto that build. */
  build(): { sha: string | null; canRestart: boolean };
  /** Moves the daemon onto the app's build; rejects with the reason. */
  restartDaemon(): Promise<void>;
  /** Looks for a newer build now; settles when the look is done, with what an installed app's release look found. */
  check(): Promise<UpdateLooked | null>;
  /** Pairs the app with its daemon again: the new token, or why not. */
  pairAgain(): Promise<{ token: string | null; failure: string | null }>;
}

/** The page's calls on the app's build and its daemon, with the same sender and argument checks as the rest. */
export class Connection {
  private origin: string;
  private d: ConnectionDeps;
  constructor(origin: string, d: ConnectionDeps) {
    this.origin = origin;
    this.d = d;
  }
  follow(e: Sender) {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const f = this.d.follow();
    return { ok: true as const, following: !!f, sha: f?.sha ?? '', state: f?.state ?? 'current', next: f?.next ?? null };
  }
  build(e: Sender) {
    return fromWindow(e, this.origin) ? { ok: true as const, ...this.d.build() } : bad('not from the app window');
  }
  async restartDaemon(e: Sender): Promise<Reply | Fail<'cannot_restart'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    try {
      await this.d.restartDaemon();
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'cannot_restart', message: err instanceof Error ? err.message : String(err) };
    }
  }
  async pairAgain(e: Sender) {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    return { ok: true as const, ...(await this.d.pairAgain()) };
  }
  async checkUpdate(e: Sender): Promise<{ ok: true; found?: UpdateLooked } | Fail<'bad_request'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const found = await this.d.check();
    return found ? { ok: true, found } : { ok: true };
  }
}

export interface ClusterDeps {
  list(): ShellCluster[];
  /** Joins the cluster the link names; rejects with a sentence when it cannot. */
  join(i: OfferInput): Promise<ShellCluster>;
  /** Sets this Mac to Run in that cluster; rejects with the master's reason. */
  lend(id: string): Promise<void>;
  /** Leaves that cluster; rejects with a sentence when it cannot. */
  leave(id: string): Promise<void>;
  /** Makes this Mac that cluster's master (node.promote on its engine); rejects with the engine's reason when it cannot. */
  promote(id: string): Promise<Promoted>;
}

type Promoted = { number: number; handed_over: boolean };
const isId = (v: unknown): v is string => typeof v === 'string' && /^[0-9a-f]{8}$/.test(v);

const OFFER_KEYS = ['link', 'address', 'code'];
class RunRefused extends Error {}
const MAX_OFFER = 2048;

/** The clusters this Mac joined (clusters.ts): the list with each one's master and device token, join and leave, from the window only. */
export class ClusterCalls {
  private origin: string;
  private d: ClusterDeps;
  constructor(origin: string, d: ClusterDeps) {
    this.origin = origin;
    this.d = d;
  }
  list(e: Sender): { ok: true; clusters: ShellCluster[] } | Fail<'bad_request'> {
    return fromWindow(e, this.origin) ? { ok: true, clusters: this.d.list() } : bad('not from the app window');
  }
  async join(e: Sender, arg: unknown): Promise<({ ok: true } & ShellCluster) | Fail<'bad_request' | 'cannot_join' | 'cannot_run'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const o = arg as Record<string, unknown> | null;
    const okShape =
      typeof o === 'object' &&
      o !== null &&
      !Array.isArray(o) &&
      Object.entries(o).every(([k, v]) =>
        k === 'lending' ? v === 'run' : OFFER_KEYS.includes(k) && typeof v === 'string' && v.length <= MAX_OFFER,
      );
    if (!okShape) return bad("joinCluster takes { link } or { address, code }, and lending: 'run'");
    const { lending, ...offer } = o as OfferInput & { lending?: 'run' };
    try {
      const cluster = await this.d.join(offer);
      // Joined, on Off: a Run refused leaves it so, and says why.
      if (lending === 'run')
        await this.d.lend(cluster.id).catch((err: unknown) => {
          throw new RunRefused(`Joined ${cluster.name} on Off; Run was refused: ${err instanceof Error ? err.message : String(err)}`);
        });
      return { ok: true, ...cluster };
    } catch (err) {
      if (err instanceof RunRefused) return { ok: false, code: 'cannot_run', message: err.message };
      return { ok: false, code: 'cannot_join', message: err instanceof Error ? err.message : String(err) };
    }
  }
  async leave(e: Sender, arg: unknown): Promise<Reply | Fail<'cannot_leave'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isId(arg)) return bad('leaveCluster takes a cluster id');
    try {
      await this.d.leave(arg);
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'cannot_leave', message: err instanceof Error ? err.message : String(err) };
    }
  }
  async promote(e: Sender, arg: unknown): Promise<({ ok: true } & Promoted) | Fail<'bad_request' | 'cannot_promote'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isId(arg)) return bad('promoteCluster takes a cluster id');
    try {
      return { ok: true, ...(await this.d.promote(arg)) };
    } catch (err) {
      return { ok: false, code: 'cannot_promote', message: err instanceof Error ? err.message : String(err) };
    }
  }
}

export interface CliDeps {
  state(): CliState;
  /** Links the bundled hl; throws a sentence when it cannot. */
  link(): void;
}

/** The page's way to see and put right the `hl` command on the person's PATH, from the window only. */
export class Cli {
  private origin: string;
  private d: CliDeps;
  constructor(origin: string, d: CliDeps) {
    this.origin = origin;
    this.d = d;
  }
  state(e: Sender): ({ ok: true } & CliState) | Fail<'bad_request'> {
    return fromWindow(e, this.origin) ? { ok: true, ...this.d.state() } : bad('not from the app window');
  }
  link(e: Sender): Reply | Fail<'cannot_link'> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    try {
      this.d.link();
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'cannot_link', message: err instanceof Error ? err.message : String(err) };
    }
  }
}

export interface SettingsDeps {
  /** settings.get on the shell's own (founder) daemon connection. */
  get(agent: string | undefined): Promise<Methods['settings.get']['result']>;
  /** settings.set on the same connection. */
  set(changes: Record<string, unknown>, agent: string | undefined): Promise<Methods['settings.set']['result']>;
}

export type SettingsFail = Fail<'bad_request' | 'refused' | 'unavailable'>;
const SETTING_KEYS: readonly string[] = PAGE_SETTINGS;
const MAX_CHANGES = 64;
const MAX_VALUE = 4096;
const refuse = (message: string): SettingsFail => ({ ok: false, code: 'bad_request', message });

/** settings.get and settings.set for the page, which connects as a paired device: only these two, with the founder's connection the shell holds. */
export class Settings {
  private origin: string;
  private d: SettingsDeps;
  constructor(origin: string, d: SettingsDeps) {
    this.origin = origin;
    this.d = d;
  }

  async get(e: Sender, arg: unknown): Promise<{ ok: true; result: Methods['settings.get']['result'] } | SettingsFail> {
    if (!fromWindow(e, this.origin)) return refuse('not from the app window');
    const a = arg ?? {};
    if (!isPlain(a) || Object.keys(a).some((k) => k !== 'agent') || !optionalName(a.agent)) return refuse('settingsGet takes { agent? }');
    return this.run(() => this.d.get(a.agent as string | undefined));
  }

  async set(e: Sender, arg: unknown): Promise<{ ok: true; result: Methods['settings.set']['result'] } | SettingsFail> {
    if (!fromWindow(e, this.origin)) return refuse('not from the app window');
    if (!isPlain(arg) || Object.keys(arg).some((k) => k !== 'changes' && k !== 'agent') || !optionalName(arg.agent))
      return refuse('settingsSet takes { changes, agent? }');
    const changes = arg.changes;
    const entries = isPlain(changes) ? Object.entries(changes) : null;
    const okChanges =
      entries !== null &&
      entries.length > 0 &&
      entries.length <= MAX_CHANGES &&
      entries.every(
        ([k, v]) =>
          SETTING_KEYS.includes(k) &&
          (v === null ||
            typeof v === 'boolean' ||
            (typeof v === 'number' && Number.isFinite(v)) ||
            (typeof v === 'string' && v.length <= MAX_VALUE)),
      );
    if (!okChanges) return refuse('changes are settings the page edits, with a number, true or false, text or null');
    return this.run(() => this.d.set(changes as Record<string, unknown>, arg.agent as string | undefined));
  }

  private async run<R>(f: () => Promise<R>): Promise<{ ok: true; result: R } | SettingsFail> {
    try {
      return { ok: true, result: await f() };
    } catch (err) {
      const code = (err as { code?: unknown }).code;
      return {
        ok: false,
        code: code === 'refused' || code === 'bad_request' ? code : 'unavailable',
        message: err instanceof Error ? err.message : String(err),
      };
    }
  }
}

const optionalName = (v: unknown): boolean => v === undefined || (typeof v === 'string' && v.length > 0 && v.length <= MAX_NAME);
const isPlain = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

/** A plain object with exactly these keys. */
function isObject(v: unknown, keys: string[]): v is Record<string, unknown> {
  if (typeof v !== 'object' || v === null || Array.isArray(v)) return false;
  const have = Object.keys(v);
  return have.length === keys.length && keys.every((k) => have.includes(k));
}

export interface UpdateChannelDeps {
  /** The channel updates come from; null for a build that reads none (a checkout). */
  get(): UpdateChannel | null;
  set(channel: UpdateChannel): void;
  /** Whether a found update is downloaded before Update is pressed. */
  ahead(): boolean;
  setAhead(on: boolean): void;
  /** The running app's version; null for a checkout, whose version is Electron's. */
  version(): string | null;
  /** The address updates are read from now, on the channel in use; null for a build that reads none. */
  source(): string | null;
}

/** Updates in Settings: the channel the app reads, picking another, and downloading in advance. */
export class UpdateChannelCalls {
  private origin: string;
  private d: UpdateChannelDeps;
  constructor(origin: string, d: UpdateChannelDeps) {
    this.origin = origin;
    this.d = d;
  }
  get(
    e: Sender,
  ): { ok: true; channel: UpdateChannel | null; version: string | null; source: string | null; ahead: boolean } | Fail<'bad_request'> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    return { ok: true, channel: this.d.get(), version: this.d.version(), source: this.d.source(), ahead: this.d.ahead() };
  }
  set(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isChannel(arg) || this.d.get() === null)
      return bad('setUpdateChannel takes stable, nightly or canary, on a build that reads updates');
    this.d.set(arg);
    return { ok: true };
  }
  setAhead(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'boolean' || this.d.get() === null)
      return bad('setDownloadAhead takes true or false, on a build that reads updates');
    this.d.setAhead(arg);
    return { ok: true };
  }
}

export interface UpdateDeps {
  view(): UpdateView;
  /** A button of the update notice: restart, later or try again. */
  act(what: Exclude<UpdateAct, 'details'>): void;
  /** Opens the log behind a failed update. */
  details(): void;
}

/** The update notice's side in the shell: the state it draws, and its buttons, with the usual sender and argument checks. */
export class Update {
  private origin: string;
  private d: UpdateDeps;
  constructor(origin: string, d: UpdateDeps) {
    this.origin = origin;
    this.d = d;
  }
  view(e: Sender): ({ ok: true } & UpdateView) | Fail<'bad_request'> {
    return fromWindow(e, this.origin) ? { ok: true, ...this.d.view() } : bad('not from the app window');
  }
  act(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'string' || !UPDATE_ACTS.includes(arg as UpdateAct))
      return bad('updateAct takes restart, later, retry, skip or details');
    if (arg === 'details') this.d.details();
    else this.d.act(arg as Exclude<UpdateAct, 'details'>);
    return { ok: true };
  }
}

export interface DaemonDeps {
  view(): ShellDaemon;
  /** Brings the app's own daemon up. */
  start(): void;
  stop(): Promise<void>;
  /** Trusts these doors' certificates from now on, and keeps them for the next launch. */
  keepDoors(doors: Door[]): void;
  /** One line of the page's in daemon.log. */
  note(line: string): void;
}

/** The daemon state the page shows when the daemon is down, and its Start button, with the usual sender check. */
export class DaemonView {
  private origin: string;
  private d: DaemonDeps;
  constructor(origin: string, d: DaemonDeps) {
    this.origin = origin;
    this.d = d;
  }
  view(e: Sender): ({ ok: true } & ShellDaemon) | Fail<'bad_request'> {
    return fromWindow(e, this.origin) ? { ok: true, ...this.d.view() } : bad('not from the app window');
  }
  start(e: Sender): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!this.d.view().canStart) return bad('this app does not start a daemon');
    this.d.start();
    return { ok: true };
  }
  async stop(e: Sender): Promise<Reply | Fail<'cannot_stop'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!this.d.view().canStart) return bad('this app does not stop a daemon');
    try {
      await this.d.stop();
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'cannot_stop', message: err instanceof Error ? err.message : String(err) };
    }
  }
  keepDoors(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const doors = doorsOf(arg);
    if (!doors) return bad('keepDoors takes up to 64 { addr: host:port, fp: sha256 hex or empty }');
    this.d.keepDoors(doors);
    return { ok: true };
  }
  note(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'string' || !arg || arg.length > 500 || /[\r\n]/.test(arg))
      return bad('note takes one line of up to 500 characters');
    this.d.note(arg);
    return { ok: true };
  }
}
