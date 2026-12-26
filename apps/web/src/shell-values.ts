// The values the desktop shell pushes (its daemon, update and clusters) or answers when asked (its build, its update channel): one
// store each, so a screen reads them through a hook and the shell is listened to or asked once, however many screens read it.
import type { InstalledApp, ShellApi, ShellCluster, ShellDaemon, ShellUpdate } from '@handline/app-core/shared';
import { useSyncExternalStore } from 'react';
import type { ShellNotices } from '#src/settings/noticeTypes.ts';
import { shell } from '#src/shell.ts';

type Shell = Partial<ShellApi>;

/** A value the shell pushes, listened to while anything reads it; the shell says its last value again as soon as one listens. */
export function pushed<T>(listen: (s: Shell) => ((cb: (v: T) => void) => () => void) | undefined) {
  let value: T | null = null;
  let stop: (() => void) | null = null;
  const heard = new Set<() => void>();
  return {
    subscribe(f: () => void) {
      heard.add(f);
      const s = shell();
      const on = s && listen(s);
      if (!stop && on)
        stop = on.call(s, (v: T) => {
          value = v;
          for (const h of heard) h();
        });
      return () => {
        heard.delete(f);
        if (heard.size || !stop) return;
        stop();
        stop = null; // the last value stays, so a screen that reads it next draws it at once
      };
    },
    get: () => value,
  };
}

/** A value the shell answers when asked: asked once, kept, and asked again by `again` after a change made here. undefined until it
 *  answers; null when there is no shell or it says no. */
export function answered<T>(ask: (s: Shell) => Promise<T | null> | undefined) {
  let value: T | null | undefined = undefined;
  let asked = false;
  const heard = new Set<() => void>();
  const tell = () => {
    for (const h of heard) h();
  };
  const again = () => {
    asked = true;
    const s = shell();
    const p = s ? ask(s) : undefined;
    if (!p) {
      value = null;
      return tell();
    }
    void p.then(
      (v) => {
        value = v;
        tell();
      },
      () => {
        value = null;
        tell();
      },
    );
  };
  return {
    subscribe(f: () => void) {
      heard.add(f);
      if (!asked) again();
      return () => void heard.delete(f);
    },
    get: () => value,
    again,
    /** Shows `v` at once, until the next answer. */
    guess(v: T | null) {
      value = v;
      tell();
    },
  };
}

const daemon = pushed<ShellDaemon>((s) => s.onDaemon);
const update = pushed<ShellUpdate>((s) => s.onUpdate);
const clusters = pushed<ShellCluster[]>((s) => s.onClusters);

export type ShellBuild = { sha: string | null; canRestart: boolean };
const build = answered<ShellBuild>((s) => s.build?.().then((r) => (r.ok ? { sha: r.sha, canRestart: r.canRestart } : null)));

export const installed = answered<InstalledApp>((s) =>
  s.updateChannel?.().then((r) => (r.ok ? { ...r, following: r.following === true } : null)),
);

/** This Mac's daemon as the shell says it; null outside the shell or until it says. */
export const useShellDaemonValue = () => useSyncExternalStore(daemon.subscribe, daemon.get);
/** The shell's update as it last said it; null outside the shell or until it says. */
export const useShellUpdateValue = () => useSyncExternalStore(update.subscribe, update.get);
/** The clusters this Mac's shell knows, its own board ('') among them; null outside the shell or until it says. */
export const useShellClusters = () => useSyncExternalStore(clusters.subscribe, clusters.get);
/** The app's own build; undefined while asked, null outside the shell. */
export const useShellBuild = () => useSyncExternalStore(build.subscribe, build.get);
/** The installed app's version, channel and update address; undefined while asked, null outside the shell. */
export const useShellInstalled = () => useSyncExternalStore(installed.subscribe, installed.get);

const notices = pushed<ShellNotices>((s) => s.onNotices);
/** This Mac's notice settings and the next batch, as the shell says them; null outside the shell or until it says. */
export const useShellNotices = () => useSyncExternalStore(notices.subscribe, notices.get);
