// The shell's side of window.handline (docs/electron-bridge.md): what the page last said, and the check each call passes.
// Electron's own objects are injected, so this runs under node.
import { PAGE_SETTINGS, type Fail, type ShellCluster, type ShellDaemon, type UpdateLooked } from '@handline/app-core/shared';
import type { Methods } from '@handline/client';
import type { BrowserCode, BrowserSignIn } from '#src/browser-signin.ts';
import type { CliState } from '#src/cli.ts';
import type { TokenAgain } from '#src/grant.ts';
import { UPDATE_ACTS, type UpdateAct, type UpdateView } from '#src/update-flow.ts';
import { doorsOf, type Door, type OfferInput } from '#src/mode.ts';

export const CHANNELS = {
  minSize: 'handline:minSize',
  appMode: 'handline:appMode',
  webTabFocus: 'handline:webTabFocus',
  navigate: 'handline:navigate',
  fullScreen: 'handline:full-screen',
  wake: 'handline:wake',
  deviceToken: 'handline:device-token',
  pairAgain: 'handline:pairAgain',
  openPath: 'handline:openPath',
  openFile: 'handline:openFile',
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
  account: 'handline:account',
  joinCluster: 'handline:joinCluster',
  inviteSignIn: 'handline:inviteSignIn',
  inviteDecline: 'handline:inviteDecline',
  browserSignIn: 'handline:browserSignIn',
  browserSignInDone: 'handline:browserSignInDone',
  leaveCluster: 'handline:leaveCluster',
  takeNotes: 'handline:takeNotes',
  notes: 'handline:notes',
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
  webDownloadShow: 'handline:webDownloadShow',
  webDownloadsOpen: 'handline:webDownloadsOpen',
  webRoute: 'handline:webRoute',
  deviceShot: 'handline:deviceShot',
  deviceTap: 'handline:deviceTap',
  deviceList: 'handline:deviceList',
  deviceSwipe: 'handline:deviceSwipe',
  deviceText: 'handline:deviceText',
  keepDoors: 'handline:keepDoors',
  note: 'handline:note',
  macAccess: 'handline:macAccess',
  fixMacAccess: 'handline:fixMacAccess',
  voiceLanguage: 'handline:voiceLanguage',
  voiceListen: 'handline:voiceListen',
  voiceEnd: 'handline:voiceEnd',
  voiceVoices: 'handline:voiceVoices',
  voiceSay: 'handline:voiceSay',
  voiceSpeech: 'handline:voiceSpeech',
  voiceSettings: 'handline:voiceSettings',
  voiceEvent: 'handline:voiceEvent',
  voiceNatural: 'handline:voiceNatural',
  voiceSetNatural: 'handline:voiceSetNatural',
  voiceNaturalModel: 'handline:voiceNaturalModel',
  voiceHearing: 'handline:voiceHearing',
  voiceSetHearing: 'handline:voiceSetHearing',
  voiceSetHearingLanguage: 'handline:voiceSetHearingLanguage',
  voiceHearingModel: 'handline:voiceHearingModel',
  port: 'handline:port',
  webPaint: 'handline:webPaint',
  webPaintInput: 'handline:webPaintInput',
  webPaintNotice: 'handline:webPaintNotice',
} as const;

/** The part of an IPC event this checks: the frame that sent it. */
export interface Sender {
  senderFrame: { url: string; parent: unknown } | null;
}

export type Reply = { ok: true } | Fail<'bad_request'>;
export const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });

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

export interface ConnectionDeps {
  /** The follow-main state, or null in a build that does not follow main. */
  follow(): { sha: string; state: 'current' | 'available' | 'updating' | 'ready' | 'failed'; next: string | null } | null;
  /** The build the app is, and whether the daemon here is one it can move onto that build. */
  build(): { sha: string | null; canRestart: boolean };
  /** Moves the daemon onto the app's build; rejects with the reason. */
  restartDaemon(): Promise<void>;
  /** Looks for a newer build now; settles when the look is done, with what an installed app's release look found. */
  check(): Promise<UpdateLooked | null>;
  /** Another token for the page, whose `refused` one the listener refused: the new one, or why not. */
  pairAgain(refused: string | null): Promise<TokenAgain>;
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
  async pairAgain(e: Sender, refused: unknown) {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    return { ok: true as const, ...(await this.d.pairAgain(typeof refused === 'string' ? refused : null)) };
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
  /** An invite link's sign-in: the email kept for it, else with a provider a new browser sign-in; '' with neither. */
  signIn(link: string, provider?: 'google' | 'github'): Promise<string>;
  /** A browser sign-in at the own master's account server with `provider`: the one-time code it comes back with. */
  browserCode(provider: 'google' | 'github'): Promise<BrowserSignIn>;
  /** Drops an invite this Mac signed in for but did not join: the sign-in kept for it goes. */
  decline(link: string): Promise<void>;
  /** Leaves that cluster; rejects with a sentence when it cannot. */
  leave(id: string): Promise<void>;
  /** Makes this Mac that cluster's master (node.promote on its engine); rejects with the engine's reason when it cannot. */
  promote(id: string): Promise<Promoted>;
}

type Promoted = { number: number; handed_over: boolean };
/** How long a browser sign-in's code waits for browserDone; its browser itself stops waiting sooner (browser-signin.ts). */
const REDEEM_MS = 5 * 60_000;
const isId = (v: unknown): v is string => typeof v === 'string' && /^[0-9a-f]{8}$/.test(v);

const OFFER_KEYS = ['link', 'address', 'code', 'name'];
const MAX_OFFER = 2048;

/** The clusters this Mac joined (clusters.ts): the list with each one's master and device token, join and leave, from the window only. */
export class ClusterCalls {
  private origin: string;
  private d: ClusterDeps;
  /** The browser sign-ins whose code the page redeems now, by code: each one's browser waits for browserDone. */
  private redeeming = new Map<string, (ok: boolean) => void>();
  constructor(origin: string, d: ClusterDeps) {
    this.origin = origin;
    this.d = d;
  }
  list(e: Sender): { ok: true; clusters: ShellCluster[] } | Fail<'bad_request'> {
    return fromWindow(e, this.origin) ? { ok: true, clusters: this.d.list() } : bad('not from the app window');
  }
  async join(e: Sender, arg: unknown): Promise<({ ok: true } & ShellCluster) | Fail<'bad_request' | 'cannot_join'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const o = arg as Record<string, unknown> | null;
    const okShape =
      typeof o === 'object' &&
      o !== null &&
      !Array.isArray(o) &&
      Object.entries(o).every(([k, v]) => OFFER_KEYS.includes(k) && typeof v === 'string' && v.length <= MAX_OFFER);
    if (!okShape) return bad('joinCluster takes { link, name? } or { address, code }');
    try {
      return { ok: true, ...(await this.d.join(o)) };
    } catch (err) {
      return { ok: false, code: 'cannot_join', message: err instanceof Error ? err.message : String(err) };
    }
  }
  async signIn(e: Sender, arg: unknown): Promise<{ ok: true; email: string } | Fail<'bad_request' | 'cannot_sign_in'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const o = (typeof arg === 'object' && arg !== null ? arg : {}) as Record<string, unknown>;
    const { link, provider } = o;
    if (typeof link !== 'string' || link.length > MAX_OFFER || (provider !== undefined && provider !== 'google' && provider !== 'github'))
      return bad("inviteSignIn takes { link, provider?: 'google' | 'github' }");
    try {
      return { ok: true, email: await this.d.signIn(link, provider) };
    } catch (err) {
      return { ok: false, code: 'cannot_sign_in', message: err instanceof Error ? err.message : String(err) };
    }
  }
  async browserCode(e: Sender, arg: unknown): Promise<({ ok: true } & BrowserCode) | Fail<'bad_request' | 'cannot_sign_in'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (arg !== 'google' && arg !== 'github') return bad("browserSignIn takes 'google' or 'github'");
    try {
      const { code, verifier, finish } = await this.d.browserCode(arg);
      this.redeeming.set(code, finish);
      setTimeout(() => this.redeeming.delete(code), REDEEM_MS).unref();
      return { ok: true, code, verifier };
    } catch (err) {
      return { ok: false, code: 'cannot_sign_in', message: err instanceof Error ? err.message : String(err) };
    }
  }
  /** The page redeemed a browser sign-in's code: its browser is shown the Signed in page when that signed in, else the error page. */
  browserDone(e: Sender, arg: unknown): Reply | Fail<'bad_request'> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const o = (typeof arg === 'object' && arg !== null ? arg : {}) as Record<string, unknown>;
    const finish = typeof o.code === 'string' ? this.redeeming.get(o.code) : undefined;
    if (!finish || typeof o.ok !== 'boolean') return bad('browserSignInDone takes { code, ok } of a browser sign-in');
    this.redeeming.delete(o.code as string);
    finish(o.ok);
    return { ok: true };
  }
  async decline(e: Sender, arg: unknown): Promise<Reply | Fail<'cannot_decline'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'string' || arg.length > MAX_OFFER) return bad('inviteDecline takes an invite link');
    try {
      await this.d.decline(arg);
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'cannot_decline', message: err instanceof Error ? err.message : String(err) };
    }
  }
  async leave(e: Sender, arg: unknown): Promise<Reply | Fail<'cannot_leave'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isId(arg) && arg !== '') return bad("leaveCluster takes a cluster id, or '' for this Mac's own");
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
  /** setting.set on the same connection. */
  set(params: SettingParams): Promise<Methods['setting.set']['result']>;
}

/** One of the page's settings: a value sets it, reset puts back its default. */
export type SettingParams = { key: PageKey; value?: unknown; reset?: true; agent?: string };
type PageKey = (typeof PAGE_SETTINGS)[number];

export type SettingsFail = Fail<'bad_request' | 'refused' | 'unavailable'>;
const isPageKey = (key: unknown): key is PageKey => (PAGE_SETTINGS as readonly unknown[]).includes(key);
const MAX_VALUE = 4096;
const refuse = (message: string): SettingsFail => ({ ok: false, code: 'bad_request', message });

/** settings.get and setting.set for the page, which connects as a paired device: only these two, with the founder's connection the shell holds. */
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

  async set(e: Sender, arg: unknown): Promise<{ ok: true; result: Methods['setting.set']['result'] } | SettingsFail> {
    if (!fromWindow(e, this.origin)) return refuse('not from the app window');
    if (!isPlain(arg) || Object.keys(arg).some((k) => !['key', 'value', 'reset', 'agent'].includes(k)) || !optionalName(arg.agent))
      return refuse('settingsSet takes { key, value or reset, agent? }');
    const { key, value, reset, agent } = arg;
    const okValue =
      typeof value === 'boolean' ||
      (typeof value === 'number' && Number.isFinite(value)) ||
      (typeof value === 'string' && value.length <= MAX_VALUE);
    if (!isPageKey(key) || (reset === true ? value !== undefined : reset !== undefined || !okValue))
      return refuse('a setting the page edits, with a number, true or false or text, or reset');
    const params: SettingParams = reset === true ? { key, reset } : { key, value };
    if (agent !== undefined) params.agent = agent as string;
    return this.run(() => this.d.set(params));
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
