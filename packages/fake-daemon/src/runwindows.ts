// A run's window as a bytes attach sees it: the run it was opened for (TerminalRun) in the attach reply, a `run` notice when that run
// starts or ends, and a `closed` notice when the window is gone.
import type { CommandRun, Proposal, TerminalRun } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import type { Host } from '#src/scriptcore.ts';
import { newSession, tid, type Session } from '#src/session.ts';

/** The evidence of the founder's turn a run proposal puts on its task: the proposal's id as the daemon names its file, 8 hex digits. */
export const runEvidence = (id: number): string => id.toString(16).padStart(8, '0');

/** A chat block's run as its window carries it: the end time from its seconds, and no proposal. */
export function windowRun(r: CommandRun): TerminalRun {
  const { block, state, exit, started_at, seconds, removed_device } = r;
  const ended = state !== 'running' && new Date(Date.parse(started_at) + (seconds ?? 0) * 1000).toISOString();
  return {
    block,
    state,
    ...(exit !== undefined && { exit }),
    ...(removed_device !== undefined && { removed_device }),
    started_at,
    ...(ended && { ended_at: ended }),
    proposal: null,
  };
}

/** The window's run changed: kept, and told to each bytes attach. */
export function setRun(host: Pick<Host, 'broadcastBytes'>, s: Session, run: TerminalRun): void {
  s.run = run;
  host.broadcastBytes(s, 'run', () => ({ terminal: tid(s), run, format: 'bytes' }));
}

/** The window is gone: each bytes attach is told, and the handle no longer attaches. False when there was no such window. */
export function closeWindow(host: Pick<Host, 'broadcastBytes'>, shells: Map<string, Session>, handle: string): boolean {
  const s = shells.get(handle);
  if (!s) return false;
  host.broadcastBytes(s, 'closed', () => ({ terminal: handle, format: 'bytes' }));
  return shells.delete(handle);
}

const RUN_STATES = new Set<string>(['running', 'done', 'failed', 'stopped']);

/** A run proposal's command as its window carries it. */
export function proposalRun(p: Proposal, at: string): TerminalRun | null {
  const r = p.run;
  if (!r?.state || !RUN_STATES.has(r.state)) return null;
  return {
    block: `p${p.id}:0`,
    state: r.state as TerminalRun['state'],
    ...(r.exit !== undefined && { exit: r.exit }),
    ...(r.removed_device !== undefined && { removed_device: r.removed_device }),
    started_at: r.started ?? at,
    ...(r.state !== 'running' && { ended_at: r.ended ?? at }),
    proposal: p.id,
  };
}

const PNPM_404 =
  ' ERR_PNPM_FETCH_404  GET https://registry.npmjs.org/@acme%2Fkit: Not Found - 404\nThis error happened while installing a direct dependency of /work';
/** What agent asked earlier on its task and has ended: one that ran clean, one that failed and one stopped while it served. */
const ENDED = [
  { id: 911, command: 'pnpm install', state: 'done', exit: 0, output: 'Lockfile is up to date, resolution step is skipped\nDone in 2.1s' },
  { id: 912, command: 'pnpm install', state: 'failed', exit: 1, output: PNPM_404 },
  { id: 926, command: 'pnpm dev', state: 'stopped', exit: undefined, output: '> vite\n  ready in 412 ms', removed_device: 'Mac mini' },
] as const;

/** The ended runs agent asked on its task, then one window per started run proposal, kept after its command ended so a tab shows how
 *  it ended: its command, then its output. */
export function seedEndedRuns(d: FakeDaemon, agent: string): void {
  const book = d.script.proposals;
  for (const [i, { id, command, state, exit, output, ...gone }] of ENDED.entries())
    book.raise({
      id,
      kind: 'run',
      agent,
      title: `run in /work, with its output told to <@${agent}>`,
      diff: `run: ${command}\ncwd: /work`,
      run: { command, cwd: '/work', risks: [], secrets: [], state, exit, output, ...gone },
      requested_by: agent,
      task: 1684,
      state: 'approved',
      created: new Date(Date.now() - (3 - i) * 3600e3).toISOString(),
      settled: new Date().toISOString(),
    });
  const fx = d.script.sessions.get(agent)?.fx;
  for (const p of book.proposals) {
    const run = p.run && proposalRun(p, p.settled ?? d.iso());
    if (!p.run || !run || !fx) continue;
    const terminal = p.run.terminal ?? `%prun${p.id}`;
    p.run.terminal = terminal;
    const kept = d.script.shells.get(terminal);
    if (kept) kept.run = run;
    else
      d.script.shells.set(terminal, {
        ...newSession(fx, d.iso()),
        ...{ handle: terminal, lines: [`$ ${p.run.command}`, ...(p.run.output?.split('\n') ?? [])], hasTerminal: true, open: false },
        run,
      });
  }
}
