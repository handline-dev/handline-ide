import { execFile } from 'node:child_process';
import { askMoveAtStart } from '#src/app-place.ts';
import type { UpdateLooked } from '@handline/app-core/shared';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { app, BrowserWindow, dialog, ipcMain, session, shell } from 'electron';
import { setMinSize } from '#src/window-min.ts';
import type { DaemonClient } from '@handline/client';
import { drawsTray, inBackground } from '#src/background.ts';
import { setMenu } from '#src/menu.ts';
import { deskPorts, startDesk } from '#src/desk-app.ts';
import { liveOf, openTo } from '#src/live-window.ts';
import { ownRelay, shellClient } from '#src/shell-client.ts';
import { onAnotherAddress } from '#src/joined.ts';
import { pageBoard, pageUrl } from '#src/page-board.ts';
import { noteWindow, openExtras, tellEvery, windowsOf } from '#src/extra-windows.ts';
import { Composer, LOGIN_PROBE, loginAnswer, sweepTemp, type EditorEnv } from '#src/editor.ts';
import { chooseFolder, serveFolderPick } from '#src/folder-pick.ts';
import { handleOpen, handleOpenIn } from '#src/open-in-serve.ts';
import { Devices } from '#src/devices.ts';
import { handleMacAccess } from '#src/mac-access-app.ts';
import { handlePreview } from '#src/preview.ts';
import { followMain } from '#src/follow-app.ts';
import { keepPlace, savedFrame, savedRoute } from '#src/window-place.ts';
import { keepWindowLook, relaunchedLook, showings } from '#src/relaunch-window.ts';
import { createWindow } from '#src/app-window.ts';
import type { Follower } from '#src/follow.ts';
import { SettingsFile, type Link } from '#src/mode.ts';
import { Doors, serveOwnDaemon, trustFingerprints } from '#src/masters.ts';
import { serveClusters } from '#src/clusters-app.ts';
import { serveAppState } from '#src/app-state.ts';
import { ownDaemon, readFounderKey, type Own } from '#src/own.ts';
import { quitQuietly } from '#src/ask.ts';
import { askBeforeQuit, countWorking, loginLaunch, saveOpenAtLogin, trayFollow, trayUpdate } from '#src/app-life.ts';
import { addressesChosen, addressNow, advertised, listenAddress, onTailnet, windowDaemon } from '#src/tailnet.ts';
import { Cli, Connection, Settings, Update, CHANNELS } from '#src/bridge.ts';
import { OpenLinks } from '#src/open-link.ts';
import { benchFromEnv } from '#src/test-bench.ts';
import { serveDir } from '#src/serve.ts';
import { keepPorts } from '#src/ports.ts';
import { buildId, UNSENT_PROBE, Updater } from '#src/update.ts';
import { UpdateFlow } from '#src/update-flow.ts';
import { builtChannel, lateRelease } from '#src/pkg-update-app.ts';
import { startReleases } from '#src/release-start.ts';
import { ChannelPick } from '#src/channel-pick.ts';
import { autoUpdateOf } from '#src/window-updates.ts';
import { bundleAt } from '#src/bundle.ts';
import { readBuildSha } from '#src/build-id.ts';
import { removeOldService } from '#src/old-service.ts';
import { cliState, keepCliLinked, linkCli } from '#src/cli.ts';
import { followGestures } from '#src/history-gestures.ts';
import { handleVoice } from '#src/voice/app.ts';

const env = (k: string) => process.env[`HANDLINE_${k}`];
/** The same rule the daemon uses: the environment's, else ~/.handline. */
const home = env('HOME') ?? path.join(os.homedir(), '.handline');
/** The daemon's socket for this shell's own connection (badge, notices); the web app reaches the daemon by its WebSocket. */
const socket = env('SOCKET') ?? path.join(home, 'daemon.sock');
// The founder key goes only to a daemon socket inside the daemon's home: HANDLINE_SOCKET can name another process's socket.
const outsideHome = () => {
  const rel = path.relative(home, socket);
  return rel === '..' || rel.startsWith(`..${path.sep}`);
};
const founderKey = () => (outsideHome() ? null : readFounderKey(home));
/** An installed app runs the daemon it carries and serves the web build it carries, unless the environment names others. */
const carried = bundleAt(process.resourcesPath, { packaged: app.isPackaged });
if (carried) process.env.HANDLINE_HANDLINED ??= carried.handlined;
/** Whether the person chose the addresses devices connect on (network_addresses in the home's config.yaml): the daemon then serves them itself. */
function chosenAddresses(): boolean {
  try {
    const config = fs.readFileSync(path.join(home, 'config.yaml'), 'utf8');
    return addressesChosen(config);
  } catch {
    return false;
  }
}
/** The daemon's network listener (host:port): the web app reaches it at /rpc with a device token the app got for itself. An explicit WS address with no listener is the old plain mode. */
// Named by hand (a dev run, a test instance), the ports are not the data folder's to pick or keep.
const ports = env('LISTEN') && env('WEB_PORT') ? null : keepPorts(home);
const listenNow = (): string | undefined =>
  env('WS') && !env('LISTEN')
    ? undefined
    : listenAddress(env('LISTEN'), os.networkInterfaces(), { port: ports?.listen, chosen: chosenAddresses() });
const listen = listenNow();
/** The checkout the app runs from; a packaged app names its binaries with HANDLINE_HANDLINED. */
const root = path.resolve(import.meta.dirname, '../../..');
/** The window always carries its daemon: a built page without `?daemon=` would take its own origin, which here is the static server. */
const ws = env('WS') ?? (listen ? windowDaemon(listen) : 'ws://127.0.0.1:7777');
app.setName('Handline'); // the menu bar and the About panel; the bundle name of an unpackaged run is set by launch.ts
const APP_ICON = path.join(import.meta.dirname, '../assets/icon.png');
const dist = env('WEB_DIST') ?? carried?.web ?? path.resolve(import.meta.dirname, '../../web/dist');

let win: BrowserWindow | null = null;
const live = (): BrowserWindow | null => liveOf(win);
/** An unpackaged app shows Electron's icon in the dock until it is told otherwise. */
function readyApp(): void {
  app.dock?.setIcon(APP_ICON);
  allowListenerOrigin();
}
/** Where an update is, for the notice, the tray and both sources of updates. */
const flow = new UpdateFlow();
// HANDLINE_TEST_UPDATE=<version> (tools/app.mjs start --update): a test instance shows that update downloaded and ready, to look at its popover.
if (env('TEST_UPDATE')) {
  flow.ready({ restart: () => undefined, version: env('TEST_UPDATE') });
  flow.downloaded(env('TEST_UPDATE') ?? '');
}

/** The login shell's VISUAL, EDITOR and PATH, asked now; timedOut when it did not answer within 3 s (a Dock launch has neither). */
function askLogin(): Promise<{ env: EditorEnv; timedOut: boolean }> {
  return new Promise((resolve) => {
    execFile(process.env.SHELL ?? '/bin/sh', ['-ilc', LOGIN_PROBE], { timeout: 3000, encoding: 'utf8' }, (err, out) =>
      resolve(loginAnswer(err, out)),
    );
  });
}

/** VISUAL, EDITOR and PATH for the editor: the shell's own environment, else the login shell's, kept once it has answered. */
let login: Promise<EditorEnv> | null = null;
async function editorEnv(): Promise<EditorEnv> {
  if (process.env.VISUAL || process.env.EDITOR) return { VISUAL: process.env.VISUAL, EDITOR: process.env.EDITOR, PATH: process.env.PATH };
  login ??= askLogin().then((r) => {
    if (r.timedOut) login = null;
    return r.env;
  });
  return login;
}

/** The listener takes a browser's socket only from its own origin; this page is served here, so the shell says so for that socket. The device token still decides. */
function allowListenerOrigin(): void {
  session.defaultSession.webRequest.onBeforeSendHeaders({ urls: ['ws://*/*', 'wss://*/*'] }, (d, done) => {
    const host = new URL(d.url).host;
    const ours =
      (listen && (host === listen || host === new URL(ws).host)) || (d.webContentsId === live()?.webContents.id && doors?.has(host));
    done({ requestHeaders: ours ? { ...d.requestHeaders, Origin: `http://${host}` } : d.requestHeaders });
  });
}

const background = inBackground(process.env);
/** The build this app is, read once at launch: an update builds a newer one on disk while this one still runs. */
const runningBuild = readBuildSha(import.meta.dirname);

/** Brings the window to the front, except in a background run, whose window stays hidden (the DevTools port still draws and captures it). */
function show(): void {
  if (!win || win.isDestroyed() || background) return;
  if (win.isMinimized()) win.restore();
  win.show();
  win.focus();
}

/** HANDLINE_DEV_URL: a vite dev server stands in for the built dist, so the page hot-reloads as the sources change (a dev aid). */
async function pageServer(): Promise<{ url: string; close: () => void }> {
  const devUrl = env('DEV_URL');
  return devUrl
    ? { url: devUrl, close: () => undefined }
    : serveDir(dist, Number(env('WEB_PORT') ?? (listen ? (ports?.web ?? 17443) : 17444)));
}

/** The owner's machines the page may join (keepDoors), from the launch on. */
let doors: Doors | null = null;

/** The window connects as a paired device, which may not read or write settings; the shell's founder connection does it for the page. */
function handleSettings(origin: string, client: DaemonClient): void {
  const s = new Settings(origin, {
    get: (agent) => client.call('settings.get', { agent }),
    set: (params) => client.call('setting.set', params),
  });
  ipcMain.handle(CHANNELS.settingsGet, (e, arg) => s.get(e, arg));
  ipcMain.handle(CHANNELS.settingsSet, (e, arg) => s.set(e, arg));
}

function handleConnection(origin: string, own: Own, { f, release }: { f?: Follower; release: () => Promise<UpdateLooked | null> }): void {
  const c = new Connection(origin, {
    // Only when the build on disk is this one: a newer one (main moved) is the follow offer's to apply.
    build: () => ({ sha: runningBuild, canRestart: readBuildSha(import.meta.dirname) === runningBuild }),
    restartDaemon: () => own.restartDaemon(),
    pairAgain: (refused) => own.pairAgain(refused),
    follow: () => (f ? { sha: f.sha, state: f.state, next: f.next?.sha ?? null } : null),
    check: async () => {
      await f?.look();
      return release();
    },
  });
  ipcMain.handle(CHANNELS.build, (e) => c.build(e));
  ipcMain.handle(CHANNELS.restartDaemon, (e) => c.restartDaemon(e));
  ipcMain.handle(CHANNELS.pairAgain, (e, refused) => c.pairAgain(e, refused));
  serveOwnDaemon({
    origin,
    own,
    doors: () => doors,
    send: (v) => tellEvery(live(), CHANNELS.daemon, v),
  });
  ipcMain.handle(CHANNELS.follow, (e) => c.follow(e));
  ipcMain.handle(CHANNELS.checkUpdate, (e) => c.checkUpdate(e));
  serveFolderPick(ipcMain, origin, chooseFolder(dialog, live));
}

/** `hl` in ~/.local/bin, linked to the one inside the bundle: at each start of the bundle's daemon (a launch, an update's relaunch),
 * and by the Settings row. */
function handleCli(origin: string, own: Own): void {
  const cliDir = path.join(os.homedir(), '.local', 'bin');
  const hl = carried?.hl ?? null;
  const cli = new Cli(origin, { state: () => cliState(hl, cliDir), link: () => hl && linkCli(hl, cliDir) });
  ipcMain.handle(CHANNELS.cli, (e) => cli.state(e));
  ipcMain.handle(CHANNELS.linkCli, (e) => cli.link(e));
  own.onDaemon(() => {
    void own.keptBuild().then((daemon) => {
      const line = keepCliLinked({
        bundle: carried,
        handlined: env('HANDLINED'),
        ownHome: path.resolve(home) === path.join(os.homedir(), '.handline'),
        daemon,
        app: runningBuild,
        dir: cliDir,
      });
      if (line) own.note(line);
    });
  });
}

function handleDevices(origin: string): void {
  const devices = new Devices(origin);
  ipcMain.handle(CHANNELS.deviceShot, (e, arg) => devices.shot(e, arg));
  ipcMain.handle(CHANNELS.deviceTap, (e, arg) => devices.tap(e, arg));
  ipcMain.handle(CHANNELS.deviceList, (e) => devices.list(e));
  ipcMain.handle(CHANNELS.deviceSwipe, (e, arg) => devices.swipe(e, arg));
  ipcMain.handle(CHANNELS.deviceText, (e, arg) => devices.text(e, arg));
  handleMacAccess(origin);
  handleVoice(origin, carried?.voice ?? path.join(import.meta.dirname, 'handline-voice'), () => live()?.webContents ?? null);
}

/** This Mac's own relay door, which the shell's connection and the window may reach its master through. */
const ownDoor = ownRelay(listen);
const ownWeb = { home, listen, relay: ownDoor.relay };
const openClient = () => shellClient({ home, socket, founder: !outsideHome(), key: founderKey, relay: ownDoor.relay });

/** The login shell's PATH, asked at each daemon start, so a restart picks up a tool installed since (its installer changes it). */
const loginPath = async () => {
  if (process.env.VISUAL || process.env.EDITOR) return { path: process.env.PATH, timedOut: false };
  const r = await askLogin();
  return { path: r.env.PATH, timedOut: r.timedOut };
};

/** On every connect, a daemon restarted by an update included, the tray learns which build it now is. */
function watchVersion(client: DaemonClient, link: Link): void {
  link.setVersion(client.hello?.daemon);
  client.onState((st) => st === 'open' && link.setVersion(client.hello?.daemon));
}

/** Builds a checkout's go/handlined, the daemon this app starts. */
const buildDaemon = (): Promise<void> =>
  new Promise((resolve, reject) =>
    execFile('bash', ['tools/build-go.sh'], { cwd: root }, (err, _out, errOut) =>
      err ? reject(new Error(`build-go.sh: ${(errOut || err.message).trim().split('\n').pop()}`)) : resolve(),
    ),
  );

/** True when nothing on screen would be lost by an update's question. The shell looks into the page itself. */
const idleOf = (composer: Composer) => async (): Promise<boolean> => {
  if (background || !win || win.isDestroyed() || composer.running) return false; // an open editor counts as unsent
  return !(await win.webContents.executeJavaScript(UNSENT_PROBE).catch(() => true));
};

function makeUpdater(composer: Composer, flow: UpdateFlow): Updater {
  return new Updater(
    {
      build: () => buildId({ page: path.join(dist, 'index.html'), main: import.meta.filename }),
      idle: idleOf(composer),
      // The daemon keeps running; the relaunched app adopts it, or starts it again when it is of another build.
      restart: async () => {
        keepWindowLook();
        app.relaunch();
        quitQuietly(app);
      },
    },
    flow,
  );
}

/** The update notice's calls: its state, and restart, later, try again or the log of a failure. */
function handleUpdate(origin: string, flow: UpdateFlow, redraw: () => void): void {
  const log = path.join(app.getPath('userData'), 'update.log');
  const u = new Update(origin, {
    view: () => flow.view,
    act: (what) => flow.act(what),
    details: () => {
      if (!fs.existsSync(log)) fs.writeFileSync(log, flow.log || flow.view.reason, { mode: 0o600 });
      void shell.openPath(log);
    },
  });
  ipcMain.handle(CHANNELS.update, (e) => u.view(e));
  ipcMain.handle(CHANNELS.updateAct, (e, arg) => u.act(e, arg));
  let logged = '';
  flow.onChange(() => {
    // Each failure's raw text is kept as it happens, so a later Try again cannot hide the first reason.
    if (flow.view.phase !== 'failed') logged = '';
    else if (flow.log !== logged) {
      logged = flow.log;
      fs.appendFile(log, `${new Date().toISOString()} ${flow.log}\n`, { mode: 0o600 }, () => undefined);
    }
    redraw();
    tellEvery(live(), CHANNELS.update, flow.view);
  });
}

/** The calls the shell makes on its own connection for the page (the founder's, or a runner Mac's device at the master): settings, openIn, and opening an agent's worktree. */
function handleFounderCalls(origin: string, client: DaemonClient, tmp: string): void {
  handleSettings(origin, client);
  handleOpenIn(origin, client, tmp);
  handleOpen(origin, client, tmp);
}

// A port for DevTools protocol checks of a run (HANDLINE_DEBUG_PORT=9333).
if (env('DEBUG_PORT')) app.commandLine.appendSwitch('remote-debugging-port', env('DEBUG_PORT'));

// HANDLINE_DATA: a data folder of one's own - a dev instance then keeps its settings, its device
// token and its single-instance lock apart from the everyday app and runs next to it (a dev aid).
const data = env('DATA');
if (data) app.setPath('userData', data);

if (!app.requestSingleInstanceLock({ background })) {
  // The first instance gets 'second-instance' and focuses its window, unless this run is a background one. This run says why it quits:
  // the running instance may be an older build, which keeps serving until it is quit.
  console.error(
    'Handline is already running, so this run quits and the running app keeps serving. To run this build, quit Handline first.',
  );
  app.quit();
} else {
  app.on('second-instance', (...[, , , data]) => (data as { background?: boolean } | undefined)?.background || show());
  // A handline:// link the app is opened with (open-link.ts); only the built app claims handline://.
  const links = new OpenLinks((url) => void shell.openExternal(url).catch(() => undefined));
  app.on('open-url', (e, url) => {
    e.preventDefault();
    links.add(url);
  });
  if (app.isPackaged) app.setAsDefaultProtocolClient('handline');
  benchFromEnv(process.env, (link) => links.add(link)); // tools/app.mjs start --name: a bench instance's own browser and link path
  if (background) app.setActivationPolicy('accessory'); // no dock icon, and the app never becomes the active one
  const relaunched = relaunchedLook({ background, window: live });
  const showing = showings(relaunched, show, live);
  void app.whenReady().then(async () => {
    readyApp();
    const settings = new SettingsFile(path.join(app.getPath('userData'), 'settings.json'));
    const current = settings.read();
    if (!background) void askMoveAtStart(settings); // an app opened from Downloads or a disk image asks to move to Applications
    const channel = new ChannelPick(settings, current, builtChannel());
    const auto = autoUpdateOf(settings, current, () => windowsOf(live()));
    flow.skipping(current.skippedVersion ?? '', (v) => settings.write({ ...settings.read(), skippedVersion: v }));
    const login = loginLaunch(current.openAtLogin, background, relaunched);
    // The device token, the layouts and the settings are kept per page origin, so the page keeps one port from launch to launch.
    const web = await pageServer();
    const origin = new URL(web.url).origin;
    const board = pageBoard({ home, own: ws, url: pageUrl(web.url, background, savedRoute) });
    onAnotherAddress(() => board.follow(windowsOf(live())));
    // The clusters this Mac joined: an engine for each beside this Mac's daemon, and their masters the page may open.
    let joinedChanged = () => {}; // the badge counts every joined cluster's too, once the desk is up
    const release = lateRelease();
    // The shell's own calls (an agent's worktree, the badge); before the clusters, which ask it at once on a Mac whose own home joined a master.
    const client = serveAppState(openClient(), { version: app.getVersion(), flow, channel, held: () => auto.held(), ...release });
    const { clusters, follow, resumeAccount } = serveClusters({
      origin,
      home,
      listenHost: listen ? listen.slice(0, listen.lastIndexOf(':')) : '127.0.0.1',
      settings,
      hl: env('HL') ?? carried?.hl ?? path.join(root, 'go', 'hl'),
      env,
      root,
      loginPath,
      send: (v) => {
        tellEvery(live(), CHANNELS.clusters, v);
        joinedChanged();
      },
      app: { version: app.getVersion(), flow, channel, auto, install: release.install, installing: release.installing },
      own: { client: () => client, daemon: () => own, follow: () => board.follow(windowsOf(live())), relay: ownDoor.relay, socket },
      noteWindow: () => noteWindow(live()),
    });
    doors = trustFingerprints(app, new Doors(settings, current, () => clusters.doors()), () => live()?.webContents);
    void clusters.start().then(resumeAccount);
    client.onState(() => clusters.ownConnected());
    // The shell reached the board again, after a lost network too: a page still waiting out a failed try tries at once.
    client.onState((st) => st === 'open' && tellEvery(live(), CHANNELS.wake));
    // Follow-main mode (pnpm app): the app runs from its own checkout of main and offers to restart when main moves.
    const following = env('FOLLOW') ? followMain({ dir: root, window: live, changed: () => own.redraw(), flow }) : null;
    const f = following?.follower;
    const own: Own = ownDaemon({
      env,
      loginPath,
      settle: () => clusters.settleOwn(),
      home,
      root,
      tray: drawsTray(process.env, { packaged: app.isPackaged }),
      socket,
      listen,
      advertise: listen && onTailnet(listen) ? await advertised(listen) : null,
      addressNow: () => addressNow(listenNow),
      web: dist,
      origin,
      current,
      setOpenAtLogin: saveOpenAtLogin(settings),
      build: runningBuild,
      buildDaemon: env('HANDLINED') ? undefined : buildDaemon, // a packaged app names its bundle's handlined
      openWindow: () => void openWindow(),
      openPage: (screen) => void openTo(openWindow, live, { screen, id: '', event: 'tray' }),
      update: () => trayUpdate(flow),
      follow: f && (() => trayFollow(f)),
    });
    ownDoor.follow(own, () => clusters.daemonChanged());
    // The release channel's updater starts later; a look before then finds nothing.
    let lookRelease = async (): Promise<UpdateLooked | null> => null;
    handleConnection(origin, own, { f, release: () => lookRelease() });
    handleCli(origin, own);
    ipcMain.handle(CHANNELS.minSize, (e, arg) =>
      setMinSize({ e, origin, arg, apply: (w, h) => BrowserWindow.fromWebContents(e.sender)?.setMinimumSize(w, h) }),
    );
    const webAct = handlePreview(origin, client, { ...ownWeb, token: own.token, engine: (id) => clusters.engine(id) });
    handleDevices(origin);
    handleFounderCalls(origin, client, app.getPath('temp'));
    const composer = new Composer(origin, { env: editorEnv, tmp: app.getPath('temp') });
    ipcMain.handle(CHANNELS.compose, (e, arg) => composer.compose(e, arg));
    ipcMain.handle(CHANNELS.cancelCompose, (e, arg) => composer.cancel(e, arg));
    app.on('quit', () => composer.dispose());
    void sweepTemp(app.getPath('temp'));
    const extras = openExtras({ origin, main: live, webAct, load: board.load, icon: APP_ICON, background });
    const openWindow = async (): Promise<void> => {
      login.shown();
      if (win && !win.isDestroyed()) return show();
      win = createWindow({ origin, onReady: showing(), frame: background ? null : savedFrame(), icon: APP_ICON, background });
      if (!background) keepPlace(win);
      followGestures(win, webAct);
      await board.load(win);
      if (!background) extras.restore(); // the windows the last run left open come back with their tabs
    };
    links.serve((route) => void (route ? openTo(openWindow, live, route) : openWindow()));
    setMenu({ origin, openWindow, page: () => live()?.webContents, web: webAct });
    // The app lives in the tray: closing the last window leaves it running.
    app.on('activate', () => void openWindow());
    app.on('window-all-closed', () => undefined);
    app.on('quit', () => web.close());

    handleUpdate(origin, flow, () => own.redraw());
    // The launchd job an older Handline installed would start a daemon under this app's own: it goes before the app starts its daemon.
    if (!env('HOME')) await removeOldService().catch((e: Error) => console.warn(`the old daemon service was not removed: ${e.message}`));
    const updater = makeUpdater(composer, flow);
    askBeforeQuit(own, settings);
    // The window opens at once and shows the daemon starting; the page reconnects once it answers. At login there is no window, nor
    // after a relaunch from a run whose window was closed, hidden or minimized.
    const opening = login.hidden() || background || relaunched?.look === 'hidden' ? Promise.resolve() : openWindow();
    const tellToken = () => {
      const fresh = own.freshToken();
      if (fresh !== null) tellEvery(live(), CHANNELS.deviceToken, fresh, own.pairFailure());
    };
    own.onLatePair(tellToken);
    void own
      .ready()
      // Also after a failed start: a page that loaded while the token was pending is always told.
      .finally(tellToken)
      .then(() => opening)
      .then(() => (background ? openWindow() : undefined))
      .then(() => following?.start());
    const checking = setInterval(() => void updater.check().catch(() => undefined), 30_000);
    app.on('quit', () => clearInterval(checking));
    lookRelease = startReleases({ origin, flow, idle: idleOf(composer), channel, follow, release, settings, current, auto });

    startDesk({
      client,
      ports: deskPorts({ own, background, open: (nav) => void openTo(openWindow, live, nav) }),
      masters: () => clusters.masters(),
      notices: { origin, settings, tell: (v) => tellEvery(live(), CHANNELS.notices, v) },
      up: () => watchVersion(client, own.link),
      joins: (sync) => (joinedChanged = sync),
    });
    countWorking(client, own);
  });
}
