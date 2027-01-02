import { markPathTimedOut, pathTimedOut } from '#src/owner.ts';
import fs from 'node:fs';
import path from 'node:path';

type Home = { running: boolean; generation: number; refused: string | null };
const socketIdentity = (home: string): string => {
  try {
    const socket = fs.statSync(path.join(home, 'daemon.sock'));
    return `${socket.dev}:${socket.ino}:${socket.ctimeMs}`;
  } catch {
    return '';
  }
};
type Dependencies = {
  ask: () => Promise<string | undefined>;
  send: (home: string, path: string) => Promise<'accepted' | 'refused' | 'disconnected'>;
  delay: number;
};

/** Retries one shell probe for all homes started without its PATH. */
export class LoginPathRetry {
  private homes = new Map<string, Home>();
  private timer: ReturnType<typeof setTimeout> | undefined;
  private busy = false;
  private closed = false;
  private deps: Dependencies;
  constructor(deps: Dependencies) {
    this.deps = deps;
  }

  update(home: string, running: boolean): void {
    const old = this.homes.get(home);
    if (!old) this.homes.set(home, { running, generation: 0, refused: null });
    else if (old.running !== running) {
      old.running = running;
      old.generation++;
      if (running) old.refused = null;
    }
    if (running) this.schedule(0);
  }

  remove(home: string): void {
    this.homes.delete(home);
  }
  close(): void {
    this.closed = true;
    clearTimeout(this.timer);
  }

  private schedule(delay: number): void {
    if (this.closed || this.busy || this.timer) return;
    this.timer = setTimeout(() => {
      this.timer = undefined;
      void this.run();
    }, delay);
  }

  private async run(): Promise<void> {
    const marked = [...this.homes]
      .filter(([home, state]) => state.running && pathTimedOut(home))
      .map(([home, state]) => ({ home, state, generation: state.generation, socket: socketIdentity(home) }));
    if (!marked.length) return;
    const due = marked.filter(({ state, socket }) => state.refused === null || state.refused !== socket);
    if (!due.length) {
      this.schedule(this.deps.delay);
      return;
    }
    this.busy = true;
    try {
      const path = await this.deps.ask().catch(() => undefined);
      if (!path || this.closed) return;
      await Promise.all(
        due.map(async ({ home, state, generation, socket }) => {
          if (this.closed || this.homes.get(home) !== state || state.generation !== generation) return;
          const result = await this.deps.send(home, path).catch(() => 'disconnected' as const);
          if (this.closed || this.homes.get(home) !== state || state.generation !== generation || socketIdentity(home) !== socket) return;
          if (result === 'accepted') markPathTimedOut(home, { timedOut: false });
          if (result === 'refused') state.refused = socket;
        }),
      );
    } finally {
      this.busy = false;
      this.schedule(this.deps.delay);
    }
  }
}
