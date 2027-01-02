// The methods that act on a session, its input and its terminal, one function each.
import type { Actor, Caller, Methods, Notifications, Role, Timestamp } from '@handline/contract';
import { badRequest, Failure, invalidParams, orSettledGone, refused, settled } from '#src/errors.ts';
import { cancelSwitch, switchNow } from '#src/settingswitch.ts';
import type { Script } from '#src/script.ts';
import { coded, snapshotOf } from '#src/bytes.ts';
import { withStructured } from '#src/structured-controls.ts';
import type { FakeChat } from '#src/chat.ts';
import type { FakeInbox } from '#src/inbox.ts';
import { answerLabel } from '#src/scriptcore.ts';
import { replyOf, runParams, startRun, stopRun } from '#src/runs.ts';
import { windowRun } from '#src/runwindows.ts';
import { PROPOSAL_HANDLERS, teamOf } from '#src/proposals.ts';
import { agentMove } from '#src/move-ask.ts';
import { SECRET_ASK_HANDLERS } from '#src/secret-asks.ts';
import { STRIP_HANDLERS } from '#src/strip.ts';
import {
  DAEMON_HOLDER,
  newSession,
  promptsOf,
  row,
  scrolledOff,
  styledRow,
  tid,
  visible,
  type Attach,
  type Session,
} from '#src/session.ts';
import type { AgentFixture } from '#src/fixtures.ts';
import { refuseAlways, refuseTyping } from '#src/owners.ts';

/** The fixture a shell opened beside no agent stands on: it has no session, only its window. */
const HOME_SHELL: AgentFixture = {
  name: '~',
  role: '',
  model: '',
  effort: '',
  state: 'idle',
  account: null,
  task: null,
  worktree: '/fake/home',
  branch: '',
  session: null,
};

export interface Who {
  caller: Caller;
  role: Role;
  attached: Map<string, Attach>;
}
export interface Call {
  c: Who;
  p: Record<string, unknown>;
  actor: Actor;
  script: Script;
  chat: FakeChat;
  inbox: FakeInbox;
  agent(): Session;
  byTerminal(id: unknown, method?: 'terminal.attach'): Session;
  iso(): Timestamp;
}

/** The format an attach or history call asks for: text unless it says bytes; anything else is a bad request. */
function formatOf(p: Record<string, unknown>): 'text' | 'bytes' | 'styled' {
  if (p.format === undefined || p.format === 'text') return 'text';
  if (p.format === 'bytes' || p.format === 'styled') return p.format;
  throw badRequest(`format is text, bytes or styled, not ${String(p.format)}`, 'format');
}

/** Whether a handle is an agent's own terminal, which is no shell to close. */
function paneOfAnAgent(byTerminal: Call['byTerminal'], handle: string): boolean {
  try {
    byTerminal(handle);
    return true;
  } catch {
    return false;
  }
}

const BASE: Record<string, (h: Call) => unknown> = {
  ...PROPOSAL_HANDLERS,
  ...SECRET_ASK_HANDLERS,
  ...STRIP_HANDLERS,
  'team.get': ({ script }) => teamOf([...script.sessions.values()]),
  'session.start': (h) => {
    const { actor, script, agent } = h;
    return script.startSession(agent(), actor, { wake: false });
  },
  'session.restart': (h) => {
    const { p, actor, script, agent } = h;
    return script.restartSession(agent(), actor, { fresh: p.fresh === true });
  },
  // The handoff note is the agent's own turn, which the fake does not play: a compact is a fresh restart here.
  'session.compact': (h) => {
    const { actor, script, agent } = h;
    return script.restartSession(agent(), actor, { fresh: true });
  },
  'agent.move': agentMove,
  'agent.move_cancel': (h) => {
    const { actor, script, agent } = h;
    const s = agent();
    if (!s.fx.view?.pending_move && cancelSwitch(s)) {
      script.setState(s, s.state, actor);
      return script.accepted('Cancelled.');
    }
    if (s.fx.view?.pending_move?.phase !== 'scheduled') throw refused({ gate: 'state', reason: `<@${s.fx.name}> has no move to cancel` });
    s.fx.view = { ...s.fx.view, pending_move: null };
    script.setState(s, s.state, actor);
    return script.accepted('Cancelled.');
  },
  /** The turn stops and the move waits for the note; the fake stays there (a seed or a test moves it on). */
  'agent.move_now': (h) => {
    const { p, actor, script, agent } = h;
    const s = agent();
    const kept = s.fx.view?.pending_move;
    const named = typeof p.account === 'string' && p.account ? p.account : undefined;
    if (!named && !kept && switchNow(s)) {
      script.setState(s, s.state, actor);
      return script.accepted('Stopping the turn.');
    }
    const to = named ?? kept?.to;
    if (!to) throw refused({ gate: 'state', reason: 'the agent keeps no move: name an account' });
    const given = typeof p.model === 'string' ? p.model.trim() : undefined;
    const model = named ? given : kept?.model;
    s.fx.view = { ...s.fx.view, pending_move: { to, ...(model ? { model } : {}), since: new Date().toISOString(), phase: 'stopping' } };
    script.setState(s, s.state, actor);
    return script.accepted('Stopping the turn.');
  },
  'agent.switch_now': (h) => {
    const { p, actor, script, agent } = h;
    const s = agent();
    const wait = s.fx.view?.limit_wait;
    const no = (reason: string) => refused({ gate: 'state', reason });
    if (!wait) throw no(`<@${s.fx.name}> is not waiting for an account`);
    // None named takes the best of limit_wait.accounts, as the daemon does. The fake takes only those; the daemon also takes a named
    // account left out for being just left, which the fake does not model.
    const to = typeof p.account === 'string' && p.account ? p.account : wait.accounts[0];
    if (!to) throw no(`no account can take <@${s.fx.name}> now`);
    if (to === wait.account) throw no(`<@${s.fx.name}> is already on ${to}`);
    if (!wait.accounts.includes(to)) throw no(`${to} cannot take <@${s.fx.name}> now`);
    s.fx.account = to;
    // The wall was the old account's: it holds the agent no longer.
    const { status: _wall, limit_wait: _limit, ...view } = s.fx.view ?? {};
    const since = new Date().toISOString();
    s.fx.view = { ...view, account_switch: { cause: 'usage', from: wait.account, phase: 'switching', to, since } };
    script.setState(s, s.state, actor);
    return script.accepted('Switched.');
  },
  'agent.unstall': (h) => {
    const { actor, script, agent } = h;
    const s = agent();
    if (s.state !== 'stalled') throw refused({ gate: 'state', reason: `<@${s.fx.name}> is ${s.state}, not stalled` });
    // As the daemon after T9318: it answers once the agent has started, its stall gone.
    s.fx.view = { ...s.fx.view, status: undefined, needs_you: null };
    script.endStop(s, () => {
      if (s.open) script.setState(s, 'running', actor);
      else script.startSession(s, actor, { wake: false }); // one that never started too
    });
    return script.accepted(`<@${s.fx.name}>: started`);
  },
  'agent.force_start': (h) => {
    const { actor, script, agent } = h;
    const s = agent();
    const followed = script.proposals.started(s.fx.name);
    const held = ['load', 'devices_busy'].includes(s.fx.view?.status?.reason ?? '');
    if (!followed && !held) throw refused({ gate: 'state', reason: `<@${s.fx.name}> is not held for machine load` });
    s.fx.view = { ...s.fx.view, status: undefined };
    script.setState(s, 'running', actor);
    return script.accepted(`<@${s.fx.name}>: started`);
  },
  'agent.retire': ({ p, actor, script, agent }) =>
    script.retire(orSettledGone('agent', p.agent, agent), actor, p.worktree as string | undefined),
  'session.stop': (h) => {
    const { p, actor, script, agent } = h;
    return script.stopSession(agent(), p.mode, actor);
  },
  'agent.jobs': ({ agent }) => {
    const s = agent();
    const jobs = listedJobs(s);
    return { jobs, stop_all: jobs.length > 0 && s.fx.view?.status?.state !== 'running' };
  },
  'agent.job.stop': ({ p, script, agent }) => {
    const s = agent();
    const job = listedJobs(s).find((j) => j.id === p.job);
    if (!job) throw new Failure('not_found', `<@${s.fx.name}> runs no background job ${String(p.job)}`);
    if (!job.stoppable) throw new Failure('refused', `${job.name} cannot be stopped alone: agent.jobs.stop stops all`, { gate: 'state' });
    s.jobs = listedJobs(s).filter((j) => j.id !== job.id);
    return script.accepted(`<@${s.fx.name}>: ${job.name} stopped`);
  },
  'agent.server.stop': ({ p, script, agent }) => {
    const s = agent();
    const servers = s.fx.view?.servers ?? [];
    if (!servers.some((server) => server.port === p.port)) {
      throw new Failure('not_found', `<@${s.fx.name}> lists no server on port ${String(p.port)} (it may have ended)`);
    }
    s.fx.view = { ...s.fx.view, servers: servers.filter((server) => server.port !== p.port) };
    return script.accepted(`<@${s.fx.name}>: server on port ${String(p.port)} stopped`);
  },
  'agent.jobs.stop': (h) => {
    const { c, actor, script, agent } = h;
    const s = agent();
    const jobs = listedJobs(s);
    if (!jobs.length) throw new Failure('refused', `<@${s.fx.name}> runs nothing in the background`, { gate: 'state' });
    script.gate(s, c);
    for (let i = 0; i < 2; i++) script.record({ s, kind: 'key', value: 'ctrl-x ctrl-k', actor: actor.name });
    s.jobs = jobs.filter((j) => j.type !== 'shell'); // as the daemon lists them: the shells end, the rest until the next Stop
    return script.accepted(`<@${s.fx.name}>: agent.jobs.stop sent`);
  },
  'session.interrupt': (h) => {
    const { c, actor, script, agent } = h;
    const s = agent();
    script.gate(s, c);
    script.record({ s, kind: 'key', value: 'esc', actor: actor.name });
    script.interruptTurn(s, actor);
    return script.accepted('Interrupted.');
  },
  'prompt.answer': (h) => {
    const { c, p, actor, script, inbox, agent } = h;
    const s = agent();
    const open = promptsOf(s, inbox).find((x) => x.id === p.prompt);
    const ended = s.ended?.[String(p.prompt)]; // one a seed ended on another device is still open here
    if (!ended && (!open || open === s.prompt)) script.gate(s, c); // one a seed put in the inbox needs no session
    if (!open || ended) {
      if (!ended) throw new Failure('not_found', `no prompt ${String(p.prompt)}`, { what: 'prompt' });
      const label = String(ended.answer_label ?? '').toLowerCase();
      const by = typeof ended.answer_by === 'string' ? ended.answer_by : undefined;
      inbox.closePrompt(String(p.prompt)); // the daemon had already closed its ask when it ended
      const same = p.choice === 'allow' ? label.startsWith('allowed') : p.choice === 'deny' ? label === 'denied' : false;
      throw settled({ outcome: label || 'ended', same, by }, { prompt: { id: p.prompt, ...ended } });
    }
    const keys = open.options.map((o) => o.key);
    const text = (p.choice as { text?: unknown } | null)?.text;
    let given: string[];
    if (typeof p.choice === 'string') {
      if (!keys.includes(p.choice)) throw badRequest(`${p.choice} is not offered by this prompt`, 'choice');
      given = [p.choice];
    } else if (Array.isArray(p.choice)) {
      if (!open.multi) throw badRequest('this prompt takes one option key, not a list', 'choice');
      if (!p.choice.length || !p.choice.every((k) => typeof k === 'string' && keys.includes(k)))
        throw badRequest('the list holds keys this prompt offers', 'choice');
      given = p.choice as string[];
    } else if (typeof text === 'string' && text.trim()) {
      if (open.kind !== 'question') throw badRequest('typed text answers only a question', 'choice');
      given = [text]; // typed text answers a question or dialog that asks for it
    } else throw badRequest('this prompt takes one of its option keys', 'choice');
    refuseAlways(c.role, p.choice);
    for (const k of given) script.record({ s, kind: 'key', value: k, actor: actor.name });
    const key = typeof text === 'string' ? null : given[0];
    if (open === s.prompt) script.answer(s, key, actor);
    else {
      s.ended = { ...s.ended, [open.id]: { answer_label: answerLabel(open, key), answer_by: actor.name } };
      inbox.closePrompt(open.id);
    }
    return script.accepted('Answered.');
  },
  'input.take': (h) => {
    const { c, p, script, agent, iso } = h;
    const s = agent();
    if (p.force !== undefined && typeof p.force !== 'boolean') throw badRequest('force is true or false', 'force');
    const other = s.holder.kind !== 'daemon' && s.holder.name !== c.caller.name;
    if (other && !p.force) throw refused({ gate: 'input_holder', reason: `${s.holder.name} holds the input` });
    if (s.holder.kind === 'daemon' || other)
      s.holder = { kind: c.caller.kind === 'device' ? 'device' : 'person', name: c.caller.name, since: iso() };
    script.holderChanged(s);
    return script.accepted('You hold the input.', { holder: s.holder });
  },
  'input.release': (h) => {
    const { c, script, agent } = h;
    const s = agent();
    if (s.holder.name !== c.caller.name || s.holder.kind === 'daemon')
      throw refused({ gate: 'input_holder', reason: 'you do not hold the input' });
    s.holder = DAEMON_HOLDER;
    script.holderChanged(s);
    script.lastLeft(s);
    return script.accepted('The daemon holds the input again.');
  },
  'terminal.attach': (h) => {
    const { c, p, agent, byTerminal } = h;
    if (p.terminal !== undefined && p.agent !== undefined) throw badRequest('give agent or terminal, not both', 'terminal');
    if (p.terminal !== undefined && (typeof p.terminal !== 'string' || !p.terminal)) throw badRequest('terminal is a handle', 'terminal');
    const s = p.terminal !== undefined ? byTerminal(p.terminal, 'terminal.attach') : agent();
    if (!s.hasTerminal) throw refused({ gate: 'state', reason: 'the agent has no terminal' });
    const format = formatOf(p);
    const want = typeof p.history === 'number' ? p.history : 100;
    const off = scrolledOff(s),
      first = Math.max(0, off - want);
    if (format === 'bytes') {
      const at = { format, seq: s.seq } satisfies Attach;
      c.attached.set(tid(s), at);
      return { ...snapshotOf(s, want, [s.holder]), seq: at.seq };
    }
    c.attached.set(tid(s), { format, seq: s.seq });
    const rowOf = format === 'styled' ? (l: string) => styledRow(l, s.cols) : row;
    return {
      terminal: tid(s),
      format,
      seq: s.seq,
      cols: s.cols,
      rows: s.rows,
      lines: visible(s).map(rowOf),
      cursor: null,
      history: { first, lines: s.lines.slice(first, off).map(rowOf), more: first > 0 },
      holder: s.holder,
    };
  },
  'terminal.open': ({ p, agent }) => {
    if (typeof p.agent !== 'string') throw invalidParams('agent is required', 'agent');
    const s = agent();
    if (!s.hasTerminal) throw new Failure('not_found', `<@${s.fx.name}> has no terminal`, { field: 'terminal' });
    return { agent: s.fx.name, terminal: tid(s), host: 'fake', attach: { argv: ['fake-attach', tid(s)] }, focused: false, local: true };
  },
  'shell.open': ({ p, script, chat, agent, iso }) => {
    if (p.agent === undefined || p.agent === null) {
      if (runParams(p)) throw refused({ gate: 'state', reason: 'a command runs beside an agent: name the agent' });
      const terminal = `%sh${++script.shellCount}`;
      const fx = HOME_SHELL;
      script.shells.set(terminal, { ...newSession(fx, iso()), handle: terminal, lines: ['$ '], hasTerminal: true, open: false });
      return { agent: null, terminal, cwd: fx.worktree, host: 'fake' };
    }
    if (typeof p.agent !== 'string' || p.agent === '') throw invalidParams('agent is a name', 'agent');
    const run = runParams(p);
    const s = agent();
    if (run) replyOf(chat, s.fx.name, run); // an item that is not this agent's reply is not_found before a window opens
    const terminal = `%sh${++script.shellCount}`;
    script.shells.set(terminal, { ...newSession(s.fx, iso()), handle: terminal, lines: ['$ '], hasTerminal: true, open: false });
    if (run) script.shells.get(terminal)!.run = windowRun(startRun({ chat, agent: s.fx.name, terminal, r: run, now: iso }));
    return { agent: s.fx.name, terminal, cwd: `/fake/worktrees/${s.fx.name}`, host: 'fake' };
  },
  'shell.close': ({ p, script, chat, byTerminal }) => {
    if (typeof p.terminal !== 'string' || p.terminal === '') throw invalidParams('terminal is a handle', 'terminal');
    const run = script.shells.get(p.terminal)?.run;
    if (run?.proposal != null && run.state === 'running') {
      if (p.stop !== true) return script.accepted(`Shell ${p.terminal} kept running: its run ends only by stop.`); // a tab close hides it
      const prop = script.proposals.find(run.proposal);
      script.proposals.stop(prop, prop.run!);
      return script.accepted('Shell closed.');
    }
    if (!script.closeShell(p.terminal)) {
      if (paneOfAnAgent(byTerminal, p.terminal)) throw new Failure('not_found', `no shell ${p.terminal}`, { field: 'terminal' });
      return script.accepted(`Shell ${p.terminal} was already closed.`); // its window is gone
    }
    stopRun(chat, p.terminal);
    return script.accepted('Shell closed.');
  },
  'terminal.detach': (h) => {
    const { c, p, script, byTerminal } = h;
    const s = byTerminal(p.terminal);
    c.attached.delete(tid(s));
    script.lastLeft(s);
    return {};
  },
  'terminal.history': (h) => {
    const { p, byTerminal } = h;
    const format = formatOf(p);
    const s = byTerminal(p.terminal);
    const end = Math.min(Number(p.before), scrolledOff(s)),
      first = Math.max(0, end - Number(p.limit));
    const lines = s.lines.slice(first, end);
    const rowOf = format === 'styled' ? (l: string) => styledRow(l, s.cols) : row;
    return { first, lines: format === 'bytes' ? lines.map((l) => coded(l, s.cols)) : lines.map(rowOf), more: first > 0 };
  },
  'terminal.resize': (h) => {
    const { c, p, script, byTerminal } = h;
    const s = byTerminal(p.terminal);
    refuseTyping(c.role, s);
    // With nobody holding the input, any connection watching the terminal resizes it; otherwise the holder alone. Never under 80 by 24.
    const free = s.holder.kind === 'daemon';
    if (free ? !c.attached.has(tid(s)) : s.holder.name !== c.caller.name)
      throw refused({ gate: 'input_holder', reason: free ? 'attach the terminal to resize it' : 'only the input holder may resize' });
    if (!s.handle && (Number(p.cols) < 80 || Number(p.rows) < 24))
      throw refused({ gate: 'input_holder', reason: 'never resized under 80 by 24' });
    if (free) s.unheld ??= [s.cols, s.rows];
    s.cols = Number(p.cols);
    s.rows = Number(p.rows);
    script.pushTerminal(s, 'resize', (seq): Notifications['resize'] => ({ terminal: tid(s), seq, cols: s.cols, rows: s.rows }));
    script.snapshotBytes(s, 'resize');
    return script.accepted('Resized.');
  },
  'terminal.input': (h) => {
    const { c, p, actor, script, byTerminal } = h;
    return script.rawInput({ s: byTerminal(p.terminal), p, c, actor });
  },
};

export const HANDLERS = withStructured(BASE);

/** agent.jobs as the daemon reads it: the view's background list, what the chip counts, unless a test or a stop set them. */
function listedJobs(s: Session): Methods['agent.jobs']['result']['jobs'] {
  if (s.jobs) return s.jobs.map((j) => ({ command: null, stoppable: j.type === 'shell', server: null, ...j }));
  return (s.fx.view?.background ?? []).map((j) => ({
    id: j.id ?? '',
    type: j.kind,
    name: j.label,
    started: Math.floor(Date.parse(j.since) / 1000),
    output: j.kind === 'shell' ? [] : null,
    command: null,
    stoppable: j.kind !== 'subagent' && j.id !== undefined,
    server: j.server ?? null,
  }));
}
