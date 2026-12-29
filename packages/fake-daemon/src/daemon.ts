// A fake daemon that answers the generated contract (contract/protocol.ts) from fixtures, with one
// scripted fake session per agent. The UI cannot tell it from the real socket; the real daemon is a swap.
// It serves the methods the UI's session screen needs; every other method is refused as `unsupported`.
import { FakePeople } from '#src/people.ts';
import { OWNER } from '#src/names.ts';
import { METHODS, type Actor, type MethodName, type Role, type Timestamp, type Topic } from '@handline/contract';
import type { Transport } from '@handline/client';
import { AGENTS, seedChat } from '#src/fixtures.ts';
import { seedNotices } from '#src/notices.ts';
import { FakeAccounts } from '#src/accounts.ts';
import { FakeAdmin } from '#src/admin.ts';
import { FakePairing, TS_IP } from '#src/pairing.ts';
import { FakeInbox } from '#src/inbox.ts';
import { FakeWork } from '#src/workroom.ts';
import { FakeWorkspaces } from '#src/workspaces.ts';
import { agentOf } from '#src/tempview.ts';
import { detailCarried, publishEvent, replayEvents, type EventFields } from '#src/carried.ts';
import { FakeRules } from '#src/workspacerules.ts';
import { FakeAgentContext } from '#src/agentcontext.ts';
import { FakeSchedules } from '#src/schedules.ts';
import { FakeRequests } from '#src/requests.ts';
import { FakeTasks } from '#src/tasks.ts';
import { FakeAttachments } from '#src/attachments.ts';
import { FakeChat } from '#src/chat.ts';
import { chatMethod } from '#src/chatcall.ts';
import { answerQuestion } from '#src/chatanswer.ts';
import { search } from '#src/search.ts';
import { HANDLERS } from '#src/handlers.ts';
import { takeOver } from '#src/takeover.ts';
import { Script } from '#src/script.ts';
import { scriptHost } from '#src/scripthost.ts';
import { checkParams } from '#src/params.ts';
import { Failure, badRequest, refused } from '#src/errors.ts';
import { refuseMember, wireFor } from '#src/owners.ts';
import { Knobs } from '#src/knobs.ts';
import { OfflineDoor } from '#src/offline-door.ts';
import { Later, UNKEPT, failBody, readCall, type AcceptOptions, type Body, type Conn, type FakeDaemonOptions } from '#src/conn.ts';

export type { FakeDaemonOptions };
export type { FakeProposals } from '#src/proposals.ts';
import { Replies } from '#src/replies.ts';
import { stamped } from '#src/resume.ts';
import { seatsFollow, seatsForget } from '#src/seatwait.ts';
import { putOffTasks } from '#src/requestsview.ts';
import { byTerminal, newSession, view, type Session } from '#src/session.ts';
import { isCommand, sendCommand } from '#src/runs.ts';
import { EventLog } from '#src/eventlog.ts';
import { coreCall, daemonStatus, endInstall, hello, mayCall } from '#src/core.ts';
import { moduleCall } from '#src/modules.ts';
import { FakeScreens } from '#src/screens.ts';
import { FakeCaptures } from '#src/screen.ts';
import { FakeSandboxAlways } from '#src/sandbox-always.ts';
import { FakeWebTabs } from '#src/webtabs.ts';
import { FakeDocs } from '#src/docs.ts';
import { admitPairing, FakeDeviceAsks, isDeviceAsk, mayCallBeforeHello } from '#src/deviceasks.ts';
import { FakeOffices } from '#src/office.ts';
import { FakeGroups } from '#src/groups.ts';
import { FakeSetup } from '#src/setup.ts';
import { tellPhones } from '#src/phonedoors.ts';

export class FakeDaemon {
  readonly sessions = new Map<string, Session>();
  /** Test controls: `knobs.latency(ms)` and `knobs.refuse(method, gate, reason, hint)`. */
  readonly knobs = new Knobs();
  readonly chat: FakeChat;
  /** The role a paired device gets: the founder's, as the real daemon gives it; a test that wants a restricted device sets 'member'. */
  deviceRole: Role = 'owner';
  /** Puts a proposal in as an agent raised it (the proposals topic announces it); a demo or test uses this instead of reaching into the script. */
  raiseProposal(p: Parameters<Script['proposals']['raise']>[0]) {
    return this.script.proposals.raise(p);
  }
  get proposals() {
    return this.script.proposals;
  }
  /** Worktrees that hold work, by agent: agent.retire is refused with gate dirty until the call answers for them. */
  get held() {
    return this.script.held;
  }
  readonly unservedTopics = new Set<Topic>(); // topics `subscribe` refuses, as a daemon that lacks the list does
  readonly inbox: FakeInbox;
  readonly tasks: FakeTasks = new FakeTasks(this, () => this.iso());
  /** The founder's requests and task.request; `requests.add` puts one in. */
  readonly requests = new FakeRequests(this);
  readonly accounts: FakeAccounts;
  readonly admin: FakeAdmin;
  /** The repos, worktrees and the agent.create operation; `work.stepMs` slows its steps. */
  // typed out: work and spaces read each other through this, which inference cannot settle
  readonly work: FakeWork = new FakeWork(this, () => this.iso());
  /** workspaces.list and the owner's workspace.create, workspace.set and workspace.delete. */
  readonly spaces: FakeWorkspaces = new FakeWorkspaces(this);
  /** The kept rules: workspace.rules and the owner's workspace.rule.set. */
  readonly rules = new FakeRules(this);
  readonly offices: FakeOffices = new FakeOffices(this);
  /** The groups a workspace's agents are put in. */
  readonly groups: FakeGroups = new FakeGroups(this);
  /** The Bring your setup card's scan and bring, and the team templates. */
  readonly setup = new FakeSetup(this);
  /** An agent's role, standing context and memory notes: agent.context and agent.memory, and the owner's writes to them. */
  readonly context = new FakeAgentContext(this);
  /** The recurring messages schedules.list gives; a seed or a test puts its rows in. */
  readonly schedules = new FakeSchedules(this);
  readonly screens = new FakeScreens(
    (c, m, p) => this.notify(c, m, p),
    () => this.iso(),
  );
  /** The apps a person always allows agents to capture. */
  readonly captures = new FakeCaptures(this);
  /** What a person always allows agents beyond their sandbox, by workspace. */
  readonly sandboxAlways = new FakeSandboxAlways(this);
  /** The app's web tabs: a seed's demo agent asks for one and drives it. */
  readonly webTabs = new FakeWebTabs((c, m, p) => this.notify(c, m, p));
  /** The shared documents doc.open loads from the worktrees' files. */
  readonly docs = new FakeDocs({
    files: () => this.admin.worktrees,
    notify: (c, m, p) => this.notify(c, m, p),
    live: (c) => this.conns.has(c),
  });
  readonly serveChat: boolean;
  readonly serveBytes: boolean;
  private relayPagesAvailable: boolean;
  /** hello's capabilities.master; a test sets it to stand for one of several machines. */
  master: { node: string; number: number } | null = null;
  readonly log: EventLog;
  readonly conns = new Set<Conn>();
  private replies = new Replies();
  readonly uploads = new FakeAttachments(() => this.now());
  private timer: ReturnType<typeof setInterval> | null = null;
  readonly now: () => Date;
  readonly pairing = new FakePairing(() => this.now());
  readonly deviceAsks = new FakeDeviceAsks(this);
  readonly people = new FakePeople(
    () => this.pairing.signin.signedIn,
    () => this.now(),
    () => this.emit('people', 'people.changed', {}),
  );
  readonly script: Script = new Script(scriptHost(this));

  constructor(opts: FakeDaemonOptions = {}) {
    this.log = new EventLog(opts.retention ?? 1000);
    this.now = opts.now ?? (() => new Date());
    this.pairing.signin.onChange = () => this.emit('people', 'people.changed', {});
    this.serveChat = opts.chat ?? true;
    this.serveBytes = opts.bytes ?? true;
    this.relayPagesAvailable = opts.relayPages ?? false;
    this.inbox = new FakeInbox(this, () => this.iso(), opts.inbox ?? true);
    this.accounts = new FakeAccounts(this, () => this.iso(), opts.accounts ?? true);
    this.accounts.moved = (a) => seatsFollow(this, a);
    this.accounts.removed = (name) => seatsForget(this, name);
    this.admin = new FakeAdmin({
      now: () => this.iso(),
      on: opts.admin ?? true,
      host: this,
      pairing: this.pairing,
      agentsOn: (node) => [...this.sessions.keys()].filter((a) => this.spaces.machineOf(a) === node),
      workspacesOn: (node) => this.spaces.list().filter((w) => w.machine === node).length,
      agentOf: (a) => agentOf(this.sessions, a),
    });
    this.admin.worktrees.workspaceFolders = () => this.spaces.gitFolders();
    this.chat = new FakeChat(
      (type, agent, data) => this.emit('chat', type, { agent, data: data as unknown as Record<string, unknown> }),
      () => this.iso(),
      { sessions: this.sessions, uploads: this.uploads },
    );
    for (const fx of AGENTS) this.sessions.set(fx.name, newSession(fx, this.iso()));
    this.structure('handline.auditor'); // one agent played as a structured session, for the views and tests of one
    seedChat(this.chat, this.iso());
    seedNotices((topic, type, f) => this.emit(topic, type, f), this.iso(), this.script.proposals);
    this.seeded = true;
  }

  /** The seeding is over: its events carry nothing beside their data, since a client reads what is there when it starts. */
  private seeded = false;

  readonly iso = (): Timestamp => this.now().toISOString();

  // ---- hosting ----

  /** Test controls: `offlineDoor.mainAway()` and `offlineDoor.mainBack()`. */
  readonly offlineDoor = new OfflineDoor({ chat: () => this.chat, now: () => this.now(), drop: () => this.dropConnections() });

  /** Serves one connection; `dropConnections` cuts them. */
  accept(
    transport: Transport,
    { role = 'owner', name = 'unknown', person = OWNER, network = false, door = '', approvalKey, registration }: AcceptOptions = {},
  ): void {
    if (this.offlineDoor.accept(transport)) return;
    const kind = role === 'agent' ? 'agent' : role === 'member' ? 'device' : 'person';
    const conn: Conn = {
      transport,
      role,
      caller: { kind, key: kind === 'agent' ? name : person, name },
      helloed: false,
      client: '',
      topics: null,
      attached: new Map(),
      network,
      door,
      approvalKey,
      registration: registration ? { id: registration, person } : undefined,
      paired: !network,
    };
    this.conns.add(conn);
    transport.onmessage = (m) => this.onMessage(conn, m);
    transport.onclose = () => {
      this.conns.delete(conn);
      this.deviceAsks.closed(conn);
      this.admin.nodeUpdate.appClosed(conn);
      if (this.people.closed(conn)) this.emit('people', 'people.changed', {});
      this.script.gone(conn.attached);
    };
  }

  /** A connection through the network listener's door on that IP (the pick's, Tailscale, by default): anonymous until hello carries a
   * device token. */
  acceptNetwork(transport: Transport, door = TS_IP): void {
    this.accept(transport, { role: 'anonymous', network: true, door });
  }

  /** What `device.pair` gives the founder: a one-time code to redeem. */
  issueCode(): string {
    return this.pairing.issueCode();
  }

  dropConnections(): void {
    for (const c of [...this.conns]) c.transport.close();
    this.offlineDoor.cut();
  }

  /** Runs the scripted sessions by themselves, one step per interval. */
  autoplay(ms: number): void {
    this.timer = setInterval(() => this.tick(), ms);
  }
  stop(): void {
    clearInterval(this.timer ?? undefined);
    this.timer = null;
    this.dropConnections();
  }

  // ---- the scripted session ----

  /** Runs one scripted step of every session that has one; false when nothing was left to run. */
  tick(): boolean {
    let any = this.chat.tick();
    for (const s of this.sessions.values()) {
      const step = s.queue.shift();
      if (step) {
        step();
        any = true;
      }
    }
    return any;
  }
  /** Runs the script until every session waits for a person or is idle. */
  settle(): void {
    while (this.tick());
  }

  /** Ends a tool's running install (tools.install), installed when ok, else failed. */
  endInstall(tool: string, { ok = true }: { ok?: boolean } = {}): void {
    endInstall(this, tool, { ok });
  }

  /** The daemon's own typing: refused while a person holds the terminal, marked in the stream otherwise. */
  daemonTypes(agent: string, text: string): void {
    this.script.daemonTypes(this.session(agent), text);
  }

  /** Makes the bytes watchers of an agent fall behind: they are told to repaint, as the daemon does past 1 MiB unsent. */
  slowClient(agent: string): void {
    this.script.snapshotBytes(this.session(agent), 'slow_client');
  }

  session(agent: unknown): Session {
    const s = typeof agent === 'string' ? this.sessions.get(agent) : undefined;
    if (!s) throw new Failure('not_found', `no agent named ${String(agent)}`, { what: 'agent', name: agent });
    return s;
  }
  // ---- events ----

  putOffTasks() {
    return putOffTasks(this);
  }
  changeLater(update: () => void) {
    const before = this.tasks.peopleWaitIds();
    update();
    const after = this.tasks.peopleWaitIds();
    if (before.length !== after.length || before.some((id, index) => id !== after[index])) this.emit('people', 'people.changed');
    for (const s of this.sessions.values())
      this.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, this.tasks) as unknown as Record<string, unknown> });
  }
  /** Public so a test can make changes while no client is connected. */
  emit(topic: Topic, type: string, f: EventFields = {}) {
    publishEvent(this, { conns: this.conns, seeded: this.seeded }, { topic, type, ...f });
    if (type === 'agent.removed' && f.agent) {
      this.admin.prefs.forget(f.agent);
      this.groups.left();
      this.emit('for_you', 'for_you.changed'); // its open prompt's row went with it
    }
    const extra = this.seeded && type === 'agent.changed' && f.agent ? detailCarried(this, f.agent) : null;
    if (extra) this.emit('agents', 'agent.detail', { agent: f.agent, data: extra });
  }

  // ---- wire ----

  notify(c: Conn, method: string, params: unknown) {
    c.transport.send(wireFor(c.role, { jsonrpc: '2.0', method, params }));
  }
  private reply(c: Conn, id: unknown, body: Body) {
    c.transport.send(wireFor(c.role, { jsonrpc: '2.0', id, ...body }));
  }

  private onMessage(c: Conn, line: string) {
    const request = readCall(line);
    if ('body' in request) return this.reply(c, request.id, request.body);
    const { id, method, params } = request;
    this.knobs.defer(method, () => this.handle({ c, id, method, params }));
  }

  private handle({ c, id, method, params }: { c: Conn; id: number | string; method: string; params: Record<string, unknown> }) {
    let body: Body;
    try {
      if (!admitPairing(c, method, this.pairing.knows(params.token))) {
        throw this.pairing.unpaired(method === 'hello' ? params.token : undefined);
      }
      const no = c.helloed ? this.knobs.check(method) : undefined;
      if (no) throw no;
      const result = stamped(method, this.log.head, () => this.withReplay(c, method, params));
      this.knobs.refuseIfSettledElsewhere(method, params);
      if (result instanceof Later) {
        result.done.then(
          (r) => this.reply(c, id, { result: r }),
          (e: unknown) => {
            this.reply(c, id, failBody(e instanceof Failure ? e : new Failure('internal', String(e))));
          },
        );
        return;
      }
      body = { result };
    } catch (e) {
      if (!(e instanceof Failure)) throw e;
      body = failBody(e);
    }
    this.reply(c, id, body);
    if (method === 'subscribe' && !body.error && params.resume !== 'latest') replayEvents(this, c, params.since as number | undefined);
    tellPhones(this); // a hello, a pairing and a changed setting are all calls
  }

  /** A write's successful reply is kept by request_id; the same id with the same params returns it, repeating nothing. */
  private withReplay(c: Conn, method: string, p: Record<string, unknown>): unknown {
    const spec = METHODS[method as MethodName];
    if (!spec?.write || typeof p.request_id !== 'string' || UNKEPT.has(method)) return this.dispatch(c, method, p);
    const apply = () => this.dispatch(c, method, p) as Record<string, unknown>;
    const inviting = method === 'person.invite';
    const fresh = (reply: Record<string, unknown>) =>
      inviting ? this.people.refreshInvite(String(reply.person), c.caller.key) : this.chat.refreshed(reply);
    const preferenceDecision =
      method.startsWith('proposal.') &&
      this.script.proposals.proposals.some((proposal) => proposal.kind === 'preferences' && proposal.id === p.proposal);
    if (!inviting && !method.startsWith('attachment.') && !preferenceDecision) return this.replies.once(p, apply, { fresh });
    if (!c.helloed || !mayCall(c.role, spec.role)) return apply();
    const writer = JSON.stringify([c.caller.key, c.caller.kind === 'device' ? c.caller.device : null]);
    return this.replies.once(p, apply, { fresh, writer, method });
  }

  actor(c: Conn): Actor {
    return { kind: c.caller.kind === 'device' ? 'device' : c.caller.kind === 'agent' ? 'agent' : 'user', name: c.caller.name };
  }

  private dispatch(c: Conn, method: string, p: Record<string, unknown>): unknown {
    const spec = METHODS[method as MethodName];
    if (method === 'hello') return hello(this, c, p);
    if (!c.helloed && !mayCallBeforeHello(c, method)) throw badRequest('say hello first');
    if (!spec) throw new Failure('not_found', `unknown method ${method}`);
    // As the daemon: an agent's call of a write with x-asks is not refused by role, it is kept for the owner.
    if (!mayCall(c.role, spec.role, method)) throw refused({ gate: 'role', reason: `the ${c.role} role may not call ${method}` });
    refuseMember(c.role, method);
    if (spec.write && typeof p.request_id !== 'string') throw badRequest(`${method} needs a request_id`, 'request_id');
    if (!this.served.every((m) => m.lists(method)))
      throw refused({ gate: 'unsupported', reason: `the fake daemon does not serve ${method}` });
    checkParams(method, p);
    if (isDeviceAsk(method)) return this.deviceAsks.call(c, method, p);
    const actor = this.actor(c);
    const agent = () => this.session(p.agent);
    const ok = (said: string, extra = {}) => ({ ...this.script.accepted(said), ...extra });
    // The founder's ! message runs its command beside the agent and wakes nobody; one with a task is its brief.
    if (method === 'chat.send' && c.role === 'owner' && (p.task === undefined || p.task === null) && isCommand(p.body)) {
      const s = agent();
      const run = sendCommand({
        chat: this.chat,
        script: this.script,
        shell: newSession(s.fx, this.iso()),
        agent: s.fx.name,
        p,
        person: c.caller.key,
        now: () => this.iso(),
      });
      return ok(`runs in window ${run.terminal}`, run);
    }
    if (method === 'chat.send') {
      const s = agent();
      const { chat, inbox, script } = this;
      const request = answerQuestion({ s, p, person: c.caller.key, actor, chat, inbox, script });
      if (request !== null) return ok(`answered the question <@${s.fx.name}> asked`, { request });
      // A message to an agent with no open session starts one: nobody wakes an agent by hand.
      if (!s.open) this.script.startSession(s, actor, { wake: false });
    }
    if (method === 'search') return search([...this.tasks.all()], this.chat.drawn(), p);
    if (method.startsWith('chat.'))
      return chatMethod({
        chat: this.chat,
        method,
        p,
        person: c.caller.key,
        owner: c.role === 'owner',
        checkAgent: agent,
        ok,
        attachments: this.uploads,
        tasks: (ids) => this.tasks.list({ ids }).items,
      });
    if (method === 'chats.continue') return ok(takeOver({ s: agent(), p, script: this.script, actor }));
    const owned = moduleCall({ d: this, c, method, p, ok });
    if (owned) return owned.value;
    const handler = HANDLERS[method];
    if (handler) {
      const value = handler({
        c,
        p,
        actor,
        script: this.script,
        chat: this.chat,
        inbox: this.inbox,
        agent,
        byTerminal: (id, lookup) => byTerminal(new Map([...this.sessions, ...this.script.shells]), id, lookup),
        iso: () => this.iso(),
      });
      return value;
    }
    return coreCall({ d: this, c, method, p, ok, agent });
  }

  get relayPages(): boolean {
    return this.relayPagesAvailable;
  }

  setRelayPages(available: boolean): void {
    if (this.relayPagesAvailable === available) return;
    this.relayPagesAvailable = available;
    this.publishStatus();
  }

  publishStatus(): void {
    this.emit('status', 'status.changed', { data: daemonStatus(this) });
  }

  /** Plays `agent` as a structured session: no terminal and no input holder, so the typing methods are refused for it. */
  structure(agent: string): void {
    const s = this.sessions.get(agent)!;
    s.structured = true;
    s.hasTerminal = false;
  }

  /** Everything that may leave a method out of what this daemon lists and serves. */
  get served(): { lists(name: string): boolean }[] {
    return [
      this.tasks,
      this.requests,
      this.inbox,
      this.accounts,
      this.admin,
      this.knobs,
      this.work,
      { lists: (n) => this.serveChat || !n.startsWith('chat.') },
    ];
  }
}
