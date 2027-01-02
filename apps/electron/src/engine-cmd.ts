// How a cluster engine's daemon is started: its environment and its command line.
import path from 'node:path';
import type { Cmd } from '#src/owner.ts';

/** The environment of a cluster engine's processes (its daemon, and the hl that joins it): this app's, on the engine's home, with
 * none of the HANDLINE_ variables that name this Mac's own daemon (its socket, listener, tmux server, binaries); a test's stand-in
 * machine identity, a test's stand-in user home and its network state stay. */
export function engineEnv(home: string, pathVar?: string): NodeJS.ProcessEnv {
  const env = Object.fromEntries(
    Object.entries(process.env).filter(
      ([k]) => !k.startsWith('HANDLINE_') || k === 'HANDLINE_TEST_ROOT' || k === 'HANDLINE_BENCH_NET' || k === 'HANDLINE_MACHINE_ID',
    ),
  );
  return { ...env, ...(pathVar ? { PATH: pathVar } : {}), HANDLINE_HOME: home };
}

export interface EngineOpts {
  env: (k: string) => string | undefined;
  root: string;
  home: string;
  listen: string | undefined;
  /** This Mac's own home supplies the network addresses and offers its account folders to engines for the same Handline account. */
  ownHome: string;
}

/** The engine's command: its home, this Mac's own logins, its door once made the master, and the addresses this Mac's own daemon was
 * told to serve. */
export function engineCmd(o: EngineOpts, pathVar: string, timedOut = false): Cmd {
  return {
    pathTimedOut: timedOut,
    file: o.env('HANDLINED') ?? `${o.root}/go/handlined`,
    args: ['-home', o.home, ...(o.listen ? ['-listen', o.listen, '-addresses-home', o.ownHome] : [])],
    env: { ...engineEnv(o.home, pathVar), HANDLINE_ACCOUNTS_HOME: path.resolve(o.ownHome) },
  };
}
