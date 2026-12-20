// window.handline as the page sees it, made from the preload's ipcRenderer (docs/electron-bridge.md). Calls return a result and never throw.
import type { NavigateTo, ShellApi, ShellWebTabNotice, ShellCluster, ShellDaemon, ShellUpdate } from '@handline/app-core/shared';
import type { ShellVoice, ShellVoiceEvent } from '@handline/app-core/voice';
import { CHANNELS } from '#src/bridge.ts';

export interface Ipc {
  invoke(channel: string, arg: unknown): Promise<unknown>;
  on(channel: string, f: (event: unknown, arg: unknown, more?: unknown) => void): unknown;
}

/** `token` is the page's device token at load, null while there is none. */
export function makeApi(ipc: Ipc, { zoom = () => 1, token = null }: { zoom?: () => number; token?: string | null } = {}): ShellApi {
  // What comes before the page registered (a click, a link the app was opened with) is kept and delivered to the first listener.
  const waiting: NavigateTo[] = [];
  let listener: ((to: NavigateTo) => void) | null = null;
  ipc.on(CHANNELS.navigate, (_e, to) => {
    if (listener) listener(to as NavigateTo);
    else waiting.push(to as NavigateTo);
  });
  // The shell sends the state on every load and change; the last one is kept for the first listener.
  let full = false;
  const fullListeners = new Set<(full: boolean) => void>();
  ipc.on(CHANNELS.fullScreen, (_e, on) => {
    full = on === true;
    fullListeners.forEach((f) => f(full));
  });
  // The last word on the token is kept for a listener that registers later (the page may still be loading when it comes).
  let lastToken: string | null = null;
  let lastWhy: string | null = null;
  const tokenListeners = new Set<(token: string, why: string | null) => void>();
  ipc.on(CHANNELS.deviceToken, (_e, t, why) => {
    if (typeof t !== 'string') return;
    lastToken = t;
    lastWhy = typeof why === 'string' ? why : null;
    tokenListeners.forEach((f) => f(t, lastWhy));
  });
  const call = invoker(ipc);
  // The shell sends the update state, the daemon's and the clusters' on every change; the last one is kept for a later listener.
  const update = kept<ShellUpdate>(ipc, CHANNELS.update);
  const daemon = kept<ShellDaemon>(ipc, CHANNELS.daemon, async () => {
    const v = await call<{ ok: boolean } & ShellDaemon>(CHANNELS.daemon);
    return v.ok ? v : null;
  });
  const clusters = kept<ShellCluster[]>(ipc, CHANNELS.clusters, async () => {
    const v = await call<{ ok: boolean; clusters: ShellCluster[] }>(CHANNELS.clusters);
    return v.ok ? v.clusters : null;
  });

  return {
    api: 1,
    zoom,
    minSize: (s) => call(CHANNELS.minSize, s),
    appMode: (m) => call(CHANNELS.appMode, m),
    openPath: (a) => call(CHANNELS.openPath, a),
    openIn: (a) => call(CHANNELS.openIn, a),
    openInApps: () => call(CHANNELS.openInApps),
    compose: (a) => call(CHANNELS.compose, a ?? {}),
    cancelCompose: () => call(CHANNELS.cancelCompose),
    pickFolder: () => call(CHANNELS.pickFolder),
    webview: true,
    capturePreview: (id) => call(CHANNELS.capturePreview, id),
    pickElement: (id) => call(CHANNELS.pickElement, id),
    cancelPick: (id) => call(CHANNELS.cancelPick, id),
    webTab: (a) => call(CHANNELS.webTab, a),
    webTabsReady: () => call(CHANNELS.webTabsReady),
    webTabSize: (a) => call(CHANNELS.webTabSize, a),
    webTabDevTools: (id) => call(CHANNELS.webTabDevTools, id),
    webDownloadShow: (name) => call(CHANNELS.webDownloadShow, name),
    webDownloadsOpen: () => call(CHANNELS.webDownloadsOpen),
    webRoute: (a) => call(CHANNELS.webRoute, a),
    onWebTabNotice: pushed<ShellWebTabNotice>(ipc, CHANNELS.webTabNotice),
    deviceShot: (a) => call(CHANNELS.deviceShot, a),
    deviceTap: (a) => call(CHANNELS.deviceTap, a),
    deviceList: () => call(CHANNELS.deviceList),
    deviceSwipe: (a) => call(CHANNELS.deviceSwipe, a),
    deviceText: (a) => call(CHANNELS.deviceText, a),
    macAccess: () => call(CHANNELS.macAccess),
    fixMacAccess: (a) => call(CHANNELS.fixMacAccess, a),
    follow: () => call(CHANNELS.follow),
    checkUpdate: () => call(CHANNELS.checkUpdate),
    build: () => call(CHANNELS.build),
    restartDaemon: () => call(CHANNELS.restartDaemon),
    update: () => call(CHANNELS.update),
    updateChannel: () => call(CHANNELS.updateChannel),
    setUpdateChannel: (c) => call(CHANNELS.setUpdateChannel, c),
    setDownloadAhead: (on) => call(CHANNELS.setDownloadAhead, on),
    updateAct: (what) => call(CHANNELS.updateAct, what),
    onUpdate: update.on,
    daemon: () => call(CHANNELS.daemon),
    startDaemon: () => call(CHANNELS.startDaemon),
    pairAgain: (refused) => call(CHANNELS.pairAgain, refused),
    stopDaemon: () => call(CHANNELS.stopDaemon),
    keepDoors: (doors) => call(CHANNELS.keepDoors, doors),
    note: (line) => call(CHANNELS.note, line),
    onDaemon: daemon.on,
    cli: () => call(CHANNELS.cli),
    linkCli: () => call(CHANNELS.linkCli),
    clusters: () => call(CHANNELS.clusters),
    joinCluster: (a) => call(CHANNELS.joinCluster, a),
    inviteSignIn: (a) => call(CHANNELS.inviteSignIn, a),
    inviteDecline: (link) => call(CHANNELS.inviteDecline, link),
    browserSignIn: (provider) => call(CHANNELS.browserSignIn, provider),
    browserSignInDone: (a) => call(CHANNELS.browserSignInDone, a),
    leaveCluster: (id) => call(CHANNELS.leaveCluster, id),
    takeNotes: () => call(CHANNELS.takeNotes),
    onNotes: pushed(ipc, CHANNELS.notes),
    promoteCluster: (id) => call(CHANNELS.promoteCluster, id),
    onClusters: clusters.on,
    token: () => (lastToken ?? token) || null,
    onToken(cb) {
      tokenListeners.add(cb);
      if (lastToken !== null) cb(lastToken, lastWhy);
      return () => void tokenListeners.delete(cb);
    },
    onWake: pushed(ipc, CHANNELS.wake),
    onFullScreen(cb) {
      fullListeners.add(cb);
      cb(full);
      return () => void fullListeners.delete(cb);
    },
    voice: voiceApi(ipc, call),
    settingsGet: (a) => call(CHANNELS.settingsGet, a ?? {}),
    settingsSet: (a) => call(CHANNELS.settingsSet, a),
    onNavigate(cb) {
      listener = cb;
      for (const to of waiting.splice(0)) cb(to);
      return () => {
        if (listener === cb) listener = null;
      };
    },
  };
}

/** window.handline.voice: each call its own channel, the helper's events on one. */
function voiceApi(ipc: Ipc, call: ReturnType<typeof invoker>): ShellVoice {
  const listeners = new Set<(e: ShellVoiceEvent) => void>();
  ipc.on(CHANNELS.voiceEvent, (_e, v) => listeners.forEach((f) => f(v as ShellVoiceEvent)));
  return {
    language: () => call(CHANNELS.voiceLanguage),
    listen: (lang) => call(CHANNELS.voiceListen, lang),
    end: (how) => call(CHANNELS.voiceEnd, how),
    voices: () => call(CHANNELS.voiceVoices),
    say: (a) => call(CHANNELS.voiceSay, a),
    speech: (what) => call(CHANNELS.voiceSpeech, what),
    openSettings: (what) => call(CHANNELS.voiceSettings, what),
    natural: () => call(CHANNELS.voiceNatural),
    setNatural: (p) => call(CHANNELS.voiceSetNatural, p),
    naturalModel: (what) => call(CHANNELS.voiceNaturalModel, what),
    hearing: () => call(CHANNELS.voiceHearing),
    setHearing: (engine) => call(CHANNELS.voiceSetHearing, engine),
    hearingModel: (what) => call(CHANNELS.voiceHearingModel, what),
    onEvent(f) {
      listeners.add(f);
      return () => void listeners.delete(f);
    },
  };
}

/** The last value the shell sent on `channel`, for a listener that registers later; with none yet, `ask` fetches one for it. */
function kept<T>(ipc: Ipc, channel: string, ask?: () => Promise<T | null>) {
  let last: T | null = null;
  const listeners = new Set<(v: T) => void>();
  ipc.on(channel, (_e, v) => {
    last = v as T;
    listeners.forEach((f) => f(last!));
  });
  return {
    on(cb: (v: T) => void): () => void {
      listeners.add(cb);
      if (last) cb(last);
      else
        void ask?.().then((v) => {
          if (v && !last && listeners.has(cb)) cb(v);
        });
      return () => void listeners.delete(cb);
    },
  };
}

/** A call on `ipc` that never throws: a failed invoke answers bad_request. */
function invoker(ipc: Ipc) {
  return async <R>(channel: string, arg?: unknown): Promise<R> => {
    try {
      return (await ipc.invoke(channel, arg)) as R;
    } catch (e) {
      return { ok: false, code: 'bad_request', message: e instanceof Error ? e.message : String(e) } as R;
    }
  };
}

/** A channel the shell pushes on: each listener hears each push, with its value if it has one, until it stops listening. */
function pushed<T = void>(ipc: Ipc, channel: string): (cb: (v: T) => void) => () => void {
  const listeners = new Set<(v: T) => void>();
  ipc.on(channel, (_e, v) => listeners.forEach((f) => f(v as T)));
  return (cb) => {
    listeners.add(cb);
    return () => void listeners.delete(cb);
  };
}
