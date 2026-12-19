// Follow-main mode in Electron terms: the checkout the app runs from and a watch on GitHub's main through the repo it was cloned from. When main moves the
// app prepares the update by itself and reports to the one update notice (update-flow.ts). The decision and the update are in follow.ts.
import { execFile, spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { app, type BrowserWindow } from 'electron';
import { relaunchCommand } from '#src/relaunch.ts';
import { quitQuietly } from '#src/ask.ts';
import { keepWindowLook } from '#src/relaunch-window.ts';
import { BINS_NEXT, comparePage, Follower, peekMain, watchMain, WEB_NEXT } from '#src/follow.ts';
import type { UpdateFlow } from '#src/update-flow.ts';

const sh = (file: string, args: string[], cwd: string): Promise<string> =>
  new Promise((resolve, reject) =>
    execFile(file, args, { cwd, maxBuffer: 16 << 20 }, (err, out, errOut) =>
      err ? reject(new Error(`${file} ${args[0] ?? ''}: ${(errOut || err.message).trim().split('\n').pop()}`)) : resolve(String(out)),
    ),
  );

export function followMain(o: { dir: string; window: () => BrowserWindow | null; changed: () => void; flow: UpdateFlow }): {
  follower: Follower;
  start(): Promise<void>;
} {
  let source = '';
  let github = '';
  const web = path.join(o.dir, 'apps', 'web');
  const follower = new Follower({
    run: (file, args) => sh(file, args, o.dir),
    peek: () => peekMain((...a) => sh('git', ['-C', source, ...a], o.dir).then((s) => s.trim())),
    clearNext: () => {
      fs.rmSync(path.join(web, WEB_NEXT), { recursive: true, force: true });
      for (const [next] of BINS_NEXT) fs.rmSync(path.join(o.dir, 'go', next), { force: true });
    },
    // The page first, then the binaries: the daemon restarts itself on the rename, and by then the page it serves is the new one.
    swapNext: () => {
      if (fs.existsSync(path.join(web, WEB_NEXT))) {
        fs.rmSync(path.join(web, 'dist'), { recursive: true, force: true });
        fs.renameSync(path.join(web, WEB_NEXT), path.join(web, 'dist'));
      }
      for (const [next, live] of BINS_NEXT)
        if (fs.existsSync(path.join(o.dir, 'go', next))) fs.renameSync(path.join(o.dir, 'go', next), path.join(o.dir, 'go', live));
    },
    // Through launch.ts, not app.relaunch: that would run this same Electron bundle again, and an update that moved Electron's version needs the new one.
    relaunch: () => {
      const c = relaunchCommand(process.pid, path.join(o.dir, 'apps', 'electron'));
      spawn(c.file, c.args, { detached: true, stdio: 'ignore' }).unref();
      keepWindowLook();
      quitQuietly(app);
    },
  });
  follower.onChange((fresh) => {
    o.changed();
    const flow = o.flow;
    switch (follower.state) {
      case 'available':
        if (fresh) void follower.prepare(); // the person is asked once it is built, not before
        break;
      case 'updating':
        flow.preparing(follower.step, follower.fraction);
        break;
      case 'ready':
        flow.ready({
          restart: () => void follower.restartNow(),
          page: comparePage({ remote: github, from: follower.sha, to: follower.built ?? '' }),
        });
        break;
      case 'failed':
        flow.failed({ reason: follower.reason, retry: () => void follower.retry(), log: follower.log });
        break;
      case 'current':
        flow.idle();
    }
  });
  return {
    follower,
    async start() {
      source = (await sh('git', ['remote', 'get-url', 'origin'], o.dir)).trim();
      github = await sh('git', ['-C', source, 'remote', 'get-url', 'origin'], o.dir).then(
        (s) => s.trim(),
        () => '',
      );
      const common = (await sh('git', ['-C', source, 'rev-parse', '--git-common-dir'], o.dir)).trim();
      watchMain({ gitDir: path.resolve(source, common), onMove: () => void follower.look(), onError: (e) => follower.watchFailed(e) });
      // A fetch anywhere in the source repo moves the watched ref; a window coming to the front looks by itself too, at most once a minute.
      // A put-off update is raised again once a day.
      let looked = 0;
      app.on('browser-window-focus', () => {
        o.flow.remind();
        if (Date.now() - looked < 60_000) return;
        looked = Date.now();
        void follower.look();
      });
      await follower.init();
    },
  };
}
