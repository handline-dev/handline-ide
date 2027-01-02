// The surface between the web app and the desktop shell (docs/electron-bridge.md): its types and the settings keys the page may set.
// Pure, no DOM: the shell's preload and the web app both import it.

import { SETTINGS, type Methods, type RegistryKey, type SettingsChanges, type WebTabNotice } from '@handline/client';
import type { PickedElement } from '#src/element-pick.ts';
import type { ShellVoice } from '#src/voice-shell.ts';
import type { WebPaintAct, WebPaintInput, WebPaintNotice, WebPaintOpened } from '#src/web-paint.ts';

/** A daemon notice to the app that serves web tabs, or the shell's own word. webtab_person is anyone's use of a tab an agent drives, from
 * a watch too; window_focus is the system's word on whether the app window has the focus. */
export type ShellWebTabNotice =
  | Exclude<WebTabNotice, { kind: 'webtab_open' | 'webtab_go' | 'webtab_dial' }>
  | WebTabOpen
  | WebTabGo
  | WebTabMove
  | { kind: 'webtab_held'; tab: string }
  /** The person typed into a password field of a tab they hold: its agent waits on them until the hold ends (webtab_resumed). */
  | { kind: 'webtab_password'; tab: string }
  | { kind: 'webtab_resumed'; tab: string }
  | { kind: 'webtab_person'; tab: string }
  | { kind: 'window_focus'; focused: boolean }
  | { kind: 'webtab_resume_failed'; tab: string; message: string }
  | { kind: 'webtab_here_failed'; tab: string; message: string }
  | { kind: 'webtab_size'; tab: string; size: WebSize | null }
  | { kind: 'webtab_download'; name: string; ok: boolean }
  | { kind: 'webtab_open_link'; tab: string; url: string }
  | { kind: 'webtab_key'; tab: string; act: 'find' | 'address' };
/** An agent's ask for a tab, with the node of the master that asked: the agent's localhost is on that machine. */
export type WebTabOpen = Extract<WebTabNotice, { kind: 'webtab_open' }> & { node: string };
/** An agent goes to an address: its tab's page is made anew, blank, in the session that loads in; with `stays` the page is in it, and
 * only its machine is news. */
export type WebTabGo = Extract<WebTabNotice, { kind: 'webtab_go' }> & { node: string; stays?: boolean };
/** A tab's page went by itself to a localhost address of its machine `on`: it is made anew there, on that address. */
export type WebTabMove = { kind: 'webtab_move'; tab: string; url: string; on: { cluster: string; node: string } };
/** The size a web tab's page is laid out at, in CSS pixels. */
export type WebSize = { width: number; height: number };

/** The settings the Settings page and the status bar's resource area edit, the only keys the shell sets on its behalf (the other daemon settings are not the page's to change). */
export const PAGE_SETTINGS = [
  'push_sound',
  // the status bar's resource area
  'keep_awake',
] as const satisfies readonly (keyof SettingsChanges & RegistryKey)[];
export type PageSettings = Pick<SettingsChanges, (typeof PAGE_SETTINGS)[number]>;

/** The release channels of the Mac app. */
export const UPDATE_CHANNELS = SETTINGS.update_channel.choices;
export type UpdateChannel = (typeof UPDATE_CHANNELS)[number];

/** The installed app and where its updates come from. */
export type InstalledApp = {
  /** The release channel it reads updates from; null for a build that reads none. */
  channel: UpdateChannel | null;
  /** The running version; null for a checkout. */
  version: string | null;
  /** The address updates are read from on that channel; null for a build that reads none. */
  source: string | null;
  /** Whether a found update is downloaded before Update is pressed. */
  ahead: boolean;
  /** It runs its master's version instead: there is no channel of its own to pick. */
  following: boolean;
  /** Whether it installs an update by itself while no window is open; absent in an older app. */
  automatic?: boolean;
  /** The GitHub repository its releases are in (owner/name); null for a checkout, absent in an older app. */
  repo?: string | null;
};

/** What finds a channel's releases on GitHub: nightly and canary releases carry the channel's name in their title. The search reads the notes
 * too, so a stable release that names the nightly it was built from is kept out, and a pre-release that names the other channel is not. */
const CHANNEL_QUERY: Record<UpdateChannel, string> = {
  stable: 'prerelease:false',
  nightly: 'prerelease:true Nightly',
  canary: 'prerelease:true Canary',
};

/** The page of a channel's releases with their notes open; every release for null, a Mac that does not know its channel. */
export function releasesPage(repo: string, channel: UpdateChannel | null): string {
  const query = channel ? `q=${encodeURIComponent(CHANNEL_QUERY[channel])}&` : '';
  return `https://github.com/${repo}/releases?${query}expanded=true`;
}

/** What every call returns when it does not succeed: calls never throw across the window's edge. */
export type Fail<C extends string> = { ok: false; code: C; message: string };

/** A clicked notice: the notifications event's type and the `target` the daemon put on it. */
export interface NavigateTo {
  screen: string;
  id: string;
  event: string;
}

/** What a look for an update asked by a person came to: a newer build installing, none, or a look that failed. */
export type UpdateLooked = 'installing' | 'none' | 'failed';

/** Where an update is: preparing (with its step and how far along), ready, put off until later, or failed (with the reason). `version` is
 * the offered update's, kept while it installs; empty when the source does not say. */
export interface ShellUpdate {
  phase: 'idle' | 'preparing' | 'ready' | 'later' | 'failed';
  step: string;
  fraction: number;
  reason: string;
  /** Failed only: 'move' when the app must move to Applications first; its retry moves it. */
  fix?: 'move';
  version: string;
  /** Where GitHub shows what the offered update changes: its release, else the commits it brings; absent or '' when the source has neither. */
  page?: string;
  /** The offered update is downloaded: its restart installs it at once. */
  downloaded: boolean;
  /** The version this app was updated to at its last restart, shown once; absent or '' for none. */
  updated?: string;
}

/** One cluster this Mac joined: its name (the master's, else its address), its master's WebSocket, the one this Mac's daemon carries
 * there over the relay (tried once the master's does not answer; absent while that daemon does not run), this Mac's device token there,
 * whether the master answers now, and whether this Mac is that master (promoteCluster). */
export interface ShellCluster {
  id: string;
  name: string;
  daemon: string;
  relay?: string;
  token: string;
  reachable: boolean;
  master: boolean;
  /** Why this Mac's engine for the cluster did not start; absent while it runs or has not failed. */
  engineFailed?: string;
}

interface ShellAccount {
  email: string;
  provider?: string;
  /** Memberships in newest-first order, followed by the account's own team when it has one. */
  clusters: { id: string; owner: boolean; person: string | null }[];
}

type AccountFailure = {
  ok: false;
  code:
    | 'bad_request'
    | 'cancelled'
    | 'signin_failed'
    | 'signed_out'
    | 'suspended'
    /** The last sign-out is still owed: the account server has yet to take this Mac off. */
    | 'signing_out'
    | 'unavailable'
    | 'no_team'
    | 'approval_required'
    | 'approval_refused'
    | 'approval_expired'
    | 'approval_ended'
    | 'join_failed'
    /** The link's one-time code ran out or was used: sign in in the browser instead. */
    | 'expired'
    /** The app holds no sign-in code for that team (the page's link was not opened here). */
    | 'no_link';
};

/** `joined` is the team an invite carried through the browser sign-in accepted. */
type AccountSession = { ok: true; account: ShellAccount | null; joined?: string } | AccountFailure;
/** Who a link's sign-in code would sign in and for which team, as the account server says it; nothing is spent. */
type AccountHandoffLook = { ok: true; email: string; provider?: string; team: string; role: string } | AccountFailure;
interface ShellAccountApproval {
  code: string;
  expiresAt: string;
  approvers: { name: string; kind: string }[];
}
type AccountTeam =
  | { ok: true; status: 'ready' | 'offline' | 'already_joined'; id: string }
  | ({ ok: true; status: 'approval'; id: string } & ShellAccountApproval)
  | AccountFailure;

/** This Mac's daemon, as the tray shows it: starting (also while it restarts), running, stopped, or failed with the reason. `canStart` is
 * whether the page may offer Start. */
export interface ShellDaemon {
  state: 'starting' | 'running' | 'stopped' | 'failed';
  reason: string;
  canStart: boolean;
  /** True when the login shell did not answer in time at the daemon's last start, so it runs on the app's own PATH: its missing_tools
   * may name tools that are installed. A restart asks the shell again. Absent from an app that does not say. */
  pathTimedOut?: boolean;
}

/** What this Mac does with the daemon's notices (the keys the Notifications screen binds to): the kinds its level lets through, how often
 * a batch of them is shown (0 = right away, else every that many minutes on the clock), and the days and hours with none; all in this Mac's
 * time zone. `custom` lets through `notice_kinds`. */
export interface ShellNoticeSettings {
  notice_level: 'everything' | 'needs_me' | 'nothing' | 'custom';
  notice_kinds: ('allow' | 'decide' | 'review' | 'by_hand' | 'done')[];
  notice_every: 0 | 30 | 45 | 60 | 120 | 180;
  /** Weekdays with no notices, Sunday 0. */
  notice_quiet_days: number[];
  notice_quiet_hours: { on: boolean; from: string; to: string };
}

/** The settings and where the held notices stand: when the next batch shows (an ISO time; null when the level lets nothing through) and
 * how many are waiting for it. */
export interface ShellNotices extends ShellNoticeSettings {
  notice_next: { next_at: string | null; waiting: number };
}

/** What a window's page is told of the tabs: its id, whether it is the main window, the tabs an extra window holds, and the tabs held
 * by extra windows (the main window's page leaves them out). */
export interface ShellWindowView {
  id: string;
  main: boolean;
  tabs: string[];
  away: string[];
}

type WindowFail = Fail<'bad_request'>;

/** The shell is the one owner of which window holds which tab; the page asks and is told its view after each change. A page saves its
 * layout under its window's `id`, so two windows never write the same keys. Town stays in the main window. */
export interface ShellWindows {
  view(): Promise<({ ok: true } & ShellWindowView) | WindowFail>;
  onView(cb: (v: ShellWindowView) => void): () => void;
  /** A new window for these tabs, at a screen point (a drop) or else offset from the main window. */
  open(a: { tabs: string[]; at?: { x: number; y: number } }): Promise<{ ok: true; window: string } | WindowFail>;
  /** The tabs go to the main window (`to: 'main'`) or to another extra window. An extra window left with no tab closes. */
  move(a: { tabs: string[]; to: string }): Promise<{ ok: true } | WindowFail>;
  /** A tab dragged out was let go at a screen point (screenX, screenY): outside every window it opens a new one there, over another
   * window it moves there, over its own nothing changes. */
  drop(a: {
    tabs: string[];
    at: { x: number; y: number };
  }): Promise<{ ok: true; where: 'stay' | 'opened' | 'moved'; window: string } | WindowFail>;
  /** Tabs that no longer exist: no window holds them. */
  forget(tabs: string[]): Promise<{ ok: true } | WindowFail>;
}

/** What the shell tells the page once: a line for a toast, or a cluster that removed this Mac, which the person closes. */
export type ShellNote = string | RemovedNote;
export interface RemovedNote {
  /** The cluster's name; '' when it is not known. */
  removed: string;
  /** Who removed this Mac, and when (Unix seconds), where the cluster said both. */
  by?: string;
  at?: number;
  /** How many worktrees with work not pushed stay on this Mac. */
  kept: number;
  /** It was this Mac's own home that had joined: this Mac is back on its own board. */
  own: boolean;
}

export interface ShellApi {
  /** Present when the shell is there; a change that breaks a call makes it 2. */
  api: 1;
  /** Speech on the device: push-to-talk dictation and reading aloud. Its calls answer unavailable off a Mac or without the helper. */
  voice?: ShellVoice;
  /** The least size the window may be resized to, so the layout's panes keep their minimum. Absent from a shell without windows. */
  minSize?(s: { width: number; height: number }): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The mode the app is in, for the View menu to check; null before the first screen's pick. Absent from a shell without a menu. */
  appMode?(mode: 'ide' | 'town' | null): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The web tab with the keys, null for none, for the menu's Find, Open Location and Reload. Absent from a shell without a menu. */
  webTabFocus?(tab: string | null): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Open a path a message holds in the default app, or reveal it when it is something that runs. Absent in a shell that lacks it. */
  openPath?(a: {
    path: string;
    agent?: string;
    /** Branch names the message holds: a repo path opens the version on one of them (read-only), else the worktree's file, else main, else GitHub. */
    branches?: string[];
  }): Promise<{ ok: true; how: 'opened' | 'revealed' | 'branch' | 'main' | 'github' } | Fail<'bad_request' | 'not_found' | 'unavailable'>>;
  /** Whether `openFile` opens a file of this name: not one the OS would run. Answered at once, by the shell's own list. */
  opensFile?(name: string): boolean;
  /** Open an attached file, handed over as its bytes, in the app this machine uses for it. Absent in a shell that lacks it. */
  openFile?(a: { name: string; bytes: Uint8Array }): Promise<{ ok: true } | Fail<'bad_request' | 'unavailable'>>;
  /** The agent's folder in VS Code or Terminal, or its Claude Code session in Terminal. The shell resolves the folder and the command itself; macOS only. Absent in a shell that lacks it. */
  openIn?(a: {
    app: 'vscode' | 'terminal' | 'claude';
    agent: string;
  }): Promise<{ ok: true } | Fail<'bad_request' | 'not_found' | 'unavailable'>>;
  /** Which of those this machine has; empty off macOS. */
  openInApps?(): Promise<{ ok: true; apps: ('vscode' | 'terminal' | 'claude')[] } | Fail<'bad_request'>>;
  /** Edit text in the person's editor and read it back. Absent in a shell that lacks it. */
  compose?(a: {
    text?: string;
    ext?: 'md' | 'txt';
  }): Promise<
    | { ok: true; text: string; changed: boolean }
    | Fail<
        | 'bad_request'
        | 'no_editor'
        | 'terminal_editor'
        | 'bad_editor'
        | 'not_waiting'
        | 'editor_failed'
        | 'cancelled'
        | 'busy'
        | 'too_large'
        | 'unavailable'
      >
  >;
  cancelCompose?(): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The system's chooser for one folder: its path, or null when the person cancels. Absent in a shell that lacks it (a plain browser). */
  pickFolder?(): Promise<{ ok: true; path: string | null } | Fail<'bad_request'>>;
  /** Opens the macOS share menu for a link over this window, at `at` in the page's CSS pixels (the button's corner). Absent off a Mac,
   * where the page draws no Share. */
  shareLink?(url: string, at: { x: number; y: number }): Promise<void>;
  /** A web tab's page as it is now, a PNG (base64), by the id webPaint's open gave. */
  capturePreview?(id: number): Promise<{ ok: true; png: string } | Fail<'bad_request' | 'unavailable'>>;
  /** One element of that page, picked by the person's next click in it: the page as drawn then (a PNG, base64) and the element, cut
   * to size by the shell. `cancelled` when the person stops it, `timeout` when no click comes, `other_site` for a click inside a frame
   * from another site (not picked yet), `busy` while that page is already being picked from. */
  pickElement?(
    id: number,
  ): Promise<
    ({ ok: true; png: string } & PickedElement) | Fail<'bad_request' | 'busy' | 'cancelled' | 'timeout' | 'other_site' | 'unavailable'>
  >;
  /** Stops the pick on that page: its pickElement answers `cancelled`. The app window's Esc does not reach the page. */
  cancelPick?(id: number): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Which page shows a web tab, by the id webPaint's open gave, or null once the tab's page is gone: the shell serves the page to
   * the agents' browser client and tells the daemon. `on`: the machine its localhost is on (null: this Mac), absent until it is known. */
  webTab?(a: {
    tab: string;
    id: number | null;
    open?: string;
    here?: string;
    closed?: boolean;
    on?: { cluster: string; node: string } | null;
  }): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The window opens, closes and marks web tabs for agents: the shell tells the daemon, which may then ask for one (onWebTabNotice).
   * A tab opened for webtab_open is shown with webTab and that notice's open. */
  webTabsReady?(): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The daemon's notices to the app that serves web tabs: open one for an agent, close one, the agent driving one, where it looks. */
  onWebTabNotice?(cb: (n: ShellWebTabNotice) => void): () => void;
  /** A web tab's size (null for the pane's own) and the pane it is drawn in; one value with an agent's hl browser viewport. */
  webTabSize?(a: { tab: string; size: WebSize | null; pane?: WebSize }): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Opens the developer tools of a web tab's page, by its id; agents are refused that page while they are open. */
  webTabDevTools?(id: number): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** A web tab's offscreen page, where it shows any site: open, show in this window, hide, size, go, load, find, edit or close it. A
   * shown page's frames are drawn on each of this window's <canvas data-web-paint="<tab>">; show again redraws its last frame. Open
   * and show answer the page's id. Absent in a plain browser, where a web tab is an iframe. */
  webPaint?(a: WebPaintAct): Promise<{ ok: true } | WebPaintOpened | Fail<'bad_request'>>;
  /** One input event for the web tab's page this window shows. */
  webPaintInput?(tab: string, e: WebPaintInput): void;
  /** What the web tab pages this window shows say (WebPaintNotice). */
  onWebPaint?(cb: (n: WebPaintNotice) => void): () => void;
  /** Which tabs this window holds, and moving tabs between windows. Absent from a shell with one window. */
  windows?: ShellWindows;
  /** Shows a web tab download in Finder, by the name its webtab_download notice gave; only a file directly in Downloads. */
  webDownloadShow?(name: string): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Opens the Downloads folder, where web tab downloads go, in Finder. */
  webDownloadsOpen?(): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The session a web tab's page on machine `node` of `cluster` ('' for this Mac's own) loads in, readied: persist:preview for a
   * machine that is this Mac, else that machine's, whose loopback addresses reach it through the cluster's master. `sameNetworkOnly`: that
   * machine's last page was refused, as the way there is the relay. */
  webRoute?(a: {
    cluster: string;
    node: string;
    running?: { id: string; address: string; port: number };
  }): Promise<{ ok: true; partition: string; sameNetworkOnly: boolean } | Fail<'bad_request' | 'unavailable'>>;
  /** The booted iOS simulators and the Android devices adb sees, and whether idb is installed (a simulator is driven through it). */
  deviceList?(): Promise<
    { ok: true; devices: { kind: 'android' | 'ios'; id: string; name: string }[]; idb: boolean } | Fail<'bad_request' | 'unavailable'>
  >;
  /** The picture of one running Android emulator or device (adb) or iOS simulator (simctl) as a PNG (base64); `unavailable` says plainly why there is none. */
  deviceShot?(a: { kind: 'android' | 'ios'; id: string }): Promise<{ ok: true; png: string } | Fail<'bad_request' | 'unavailable'>>;
  /** A tap on that device at a place in its last picture, as fractions (0 to 1) of its width and height. */
  deviceTap?(a: { kind: 'android' | 'ios'; id: string; x: number; y: number }): Promise<{ ok: true } | Fail<'bad_request' | 'unavailable'>>;
  /** A drag on that device between two places of its last picture, as fractions, over `ms` milliseconds. */
  deviceSwipe?(a: {
    kind: 'android' | 'ios';
    id: string;
    x1: number;
    y1: number;
    x2: number;
    y2: number;
    ms?: number;
  }): Promise<{ ok: true } | Fail<'bad_request' | 'unavailable'>>;
  /** One line typed on that device. */
  deviceText?(a: { kind: 'android' | 'ios'; id: string; text: string }): Promise<{ ok: true } | Fail<'bad_request' | 'unavailable'>>;
  /** The grants Handline Computer Use holds, Screen Recording and Accessibility, as macOS says; with no helper in the build only this app's Screen Recording; empty off a Mac or while it is locked. */
  macAccess?(): Promise<{ ok: true; access: { screen?: boolean; accessibility?: boolean } } | Fail<'bad_request'>>;
  /** Opens Handline Computer Use's grant window on that grant (its panel follows System Settings); notifications opens its System Settings pane. */
  fixMacAccess?(a: { access: 'screen' | 'accessibility' | 'notifications' }): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The follow-main build's commit and whether a newer main is waiting; `following` is false in any other build. */
  follow?(): Promise<
    | { ok: true; following: boolean; sha: string; state: 'current' | 'available' | 'updating' | 'ready' | 'failed'; next: string | null }
    | Fail<'bad_request'>
  >;
  /** The build the app is (its git sha, null when it has none) and whether the app can move the daemon onto it; the page compares the sha with the daemon's. */
  build?(): Promise<{ ok: true; sha: string | null; canRestart: boolean } | Fail<'bad_request'>>;
  /** Builds and restarts the daemon onto the app's build, as Update does; `cannot_restart` says why not. */
  restartDaemon?(): Promise<{ ok: true } | Fail<'bad_request' | 'cannot_restart'>>;
  /** The `hl` command an installed app carries: whether it has one, and whether it is linked into ~/.local/bin. */
  cli?(): Promise<{ ok: true; bundled: boolean; linked: boolean; link: string } | Fail<'bad_request'>>;
  /** Links the carried `hl` into ~/.local/bin; `cannot_link` says why not (another file is there). */
  linkCli?(): Promise<{ ok: true } | Fail<'bad_request' | 'cannot_link'>>;
  /** Looks for a newer build now: main in a follow-main run (the answer is `follow()` again), the release in an installed app, which
   * installs a newer build at once and says what it came to (UpdateLooked). */
  checkUpdate?(): Promise<{ ok: true; found?: UpdateLooked } | Fail<'bad_request'>>;
  /** The update notice: where the update is, and its buttons. `onUpdate` is called now with the last state and on every change. */
  update?(): Promise<({ ok: true } & ShellUpdate) | Fail<'bad_request'>>;
  updateAct?(what: 'restart' | 'later' | 'retry' | 'skip' | 'details'): Promise<{ ok: true } | Fail<'bad_request'>>;
  onUpdate?(cb: (v: ShellUpdate) => void): () => void;
  /** The installed app as Settings' Updates shows it. Picking another channel looks there at once. */
  updateChannel?(): Promise<({ ok: true } & InstalledApp) | Fail<'bad_request'>>;
  /** Downloads a found update before Update is pressed, or not; on, it looks at once. */
  setDownloadAhead?(on: boolean): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Installs an update by itself while no window is open, or not: this Mac's alone. */
  setAutomaticUpdate?(on: boolean): Promise<{ ok: true } | Fail<'bad_request'>>;
  setUpdateChannel?(channel: UpdateChannel): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** This Mac's notice settings and the next batch; each key of `set` is changed, the rest kept (a value not allowed is refused). `onNotices` is called now and on every change. */
  notices?(): Promise<({ ok: true } & ShellNotices) | Fail<'bad_request'>>;
  setNotices?(set: Partial<ShellNoticeSettings>): Promise<({ ok: true } & ShellNotices) | Fail<'bad_request'>>;
  onNotices?(cb: (v: ShellNotices) => void): () => void;
  /** The app's own daemon: its state now, its last state and every change, and a Start that brings it up again (a no-op while it starts or runs). */
  daemon?(): Promise<({ ok: true } & ShellDaemon) | Fail<'bad_request'>>;
  onDaemon?(cb: (v: ShellDaemon) => void): () => void;
  startDaemon?(): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Stops the app's own daemon, which stays stopped until started; `cannot_stop` says why not. */
  stopDaemon?(): Promise<{ ok: true } | Fail<'bad_request' | 'cannot_stop'>>;
  /** The owner's machines' doors from node.status (fp '' for a plain door), so the window may join whichever is master next. */
  keepDoors?(doors: { addr: string; fp: string }[]): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** One line of the page's in daemon.log, after "app: ". Absent in a shell that lacks it. */
  note?(line: string): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** The clusters this Mac joined (docs/several-machines.md): each one's master, as the page opens it, and this Mac's device token
   * there. `onClusters` is called now with the list and on every change (a join, a leave, a master that answers or stops). */
  clusters?(): Promise<{ ok: true; clusters: ShellCluster[] } | Fail<'bad_request'>>;
  onClusters?(cb: (clusters: ShellCluster[]) => void): () => void;
  accountSession?(): Promise<AccountSession>;
  /** Signs in with the system browser. With an invite's ticket the browser also accepts that invite and the answer names `joined`, which
   * the app then opens. */
  accountSignIn?(invite?: string): Promise<AccountSession>;
  /** Looks at the sign-in code the page's Open Handline link brought for this team (the app keeps it; the page never sees it): the email
   * and team the server names, or `expired` / `no_link`. Spends nothing. */
  accountHandoffLook?(id: string): Promise<AccountHandoffLook>;
  /** Spends that code to sign in, then opens the team. `expired` when it ran out or was used. */
  accountHandoffJoin?(id: string): Promise<AccountTeam>;
  /** Stops the account browser wait. The pending sign-in returns `cancelled`. */
  accountSignInCancel?(): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Opens the named team, or the account's newest membership, then its own team by default. */
  accountOpenTeam?(id?: string): Promise<AccountTeam>;
  accountWaitForApproval?(): Promise<AccountTeam>;
  accountCancelApproval?(): Promise<{ ok: true } | AccountFailure>;
  accountSignOut?(): Promise<{ ok: true } | AccountFailure>;
  /** Joins the cluster whose Settings › Devices › Connect a device gave the link (or its address and the code), as `hl device join`
   * joins a machine. `cannot_join` says why not. */
  joinCluster?(a: {
    link?: string;
    address?: string;
    code?: string;
    /** The person's name, for an invite link. */
    name?: string;
  }): Promise<({ ok: true } & ShellCluster) | Fail<'bad_request' | 'cannot_join'>>;
  /** A sign-in in the system browser at the account server the own master signs in at: the one-time code and its PKCE verifier for
   * signin.start. */
  browserSignIn?(
    provider: 'google' | 'github',
  ): Promise<{ ok: true; code: string; verifier: string } | Fail<'bad_request' | 'cannot_sign_in' | 'cancelled'>>;
  /** Ends the shell sign-in still waiting for its browser. */
  browserSignInCancel?(): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** signin.start redeemed a browserSignIn code: its browser, still waiting, is shown the Signed in page when `ok`, else the error page. */
  browserSignInDone?(a: { code: string; ok: boolean }): Promise<{ ok: true } | Fail<'bad_request'>>;
  /** Leaves a joined cluster: This Mac's device revoked, its engine stopped and removed.
   * Refused while this Mac is that cluster's master. */
  leaveCluster?(id: string): Promise<{ ok: true } | Fail<'bad_request' | 'cannot_leave'>>;
  /** The shell's notes not shown yet, each once (a Leave, a join, a removal), kept across the page loading again for a new board. */
  takeNotes?(): Promise<{ ok: true; notes: ShellNote[] } | Fail<'bad_request'>>;
  /** The shell has notes for the page shown now. Returns the way to stop listening. */
  onNotes?(cb: () => void): () => void;
  /** Makes this Mac a joined cluster's master: its engine takes the board, handed over by the master or, when it is gone, from its copy
   * (node.promote); this Mac's own board is untouched. `cannot_promote` carries the engine's reason. */
  promoteCluster?(id: string): Promise<({ ok: true } & { number: number; handed_over: boolean }) | Fail<'bad_request' | 'cannot_promote'>>;
  /** The page's zoom factor (1 = 100%), read from the window itself: `outerWidth` lags a full-screen change, so the page cannot tell it from its own size. */
  zoom?(): number;
  /** The window entered or left full screen (the traffic lights are gone in it); called once with the current state on registering. Returns the way to stop listening. */
  onFullScreen?(cb: (full: boolean) => void): () => void;
  /** The Mac woke from sleep. Returns the way to stop listening. */
  onWake?(cb: () => void): () => void;
  /** This page's device token, null while the shell has none: kept in memory, never in the page's storage. */
  token?(): string | null;
  /** The shell has a new device token for this page (after a first pairing, or a daemon started again), or '' with why it has none to
   *  give. Returns the way to stop listening. */
  onToken?(cb: (token: string, why: string | null) => void): () => void;
  /** Another token for the page (its `refused` one was refused, or Try again after a failure): the new token, or why not; `removed` when
   *  the cluster this Mac joined no longer knows it. Removal time is in Unix seconds when the master provided it. */
  pairAgain?(
    refused: string | null,
  ): Promise<
    | { ok: true; token: string | null; failure: string | null; removed?: true; removal?: { cluster: string; by?: string; at?: number } }
    | Fail<'bad_request'>
  >;
  /** settings.get through the shell's own daemon connection, for a window that is a paired device and may not read settings. Absent in a shell that lacks it. */
  settingsGet?(a?: {
    agent?: string;
  }): Promise<{ ok: true; result: Methods['settings.get']['result'] } | Fail<'bad_request' | 'refused' | 'unavailable'>>;
  /** setting.set the same way, for one of the page's settings: a value sets it, reset puts back its default. */
  settingsSet?<K extends keyof PageSettings>(a: {
    key: K;
    value?: NonNullable<PageSettings[K]>;
    reset?: true;
    agent?: string;
  }): Promise<{ ok: true; result: Methods['setting.set']['result'] } | Fail<'bad_request' | 'refused' | 'unavailable'>>;
  /** A notice was clicked. Returns the way to stop listening. */
  onNavigate(cb: (to: NavigateTo) => void): () => void;
}
