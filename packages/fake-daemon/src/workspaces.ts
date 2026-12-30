// The fake daemon's workspaces: workspaces.list, and the owner's workspace.create, workspace.set and workspace.delete. A workspace is the
// first segment of its agents' keys (names.ts); a rename or a folder is kept here by segment, so keys never change.
import type { Actor, Repo, Topic, Workspace } from '@handline/contract';
import { textRefusal } from '#src/agentcontext.ts';
import { Failure, invalidParams, orSettledGone, refused } from '#src/errors.ts';
import { identOf, PEOPLE, PLAIN_NAMES, segment, workspaceKey, workspacesOf } from '#src/names.ts';
import { carryOf } from '#src/wscarry.ts';
import type { Session } from '#src/session.ts';
import type { FakeWork } from '#src/workroom.ts';
import type { FakeAdmin } from '#src/admin.ts';
import type { FakeAccounts } from '#src/accounts.ts';
import type { FakeTasks } from '#src/tasks.ts';
import type { FakeProposals } from '#src/proposals.ts';
import { SELF_NODE } from '#src/usage.ts';
import { hiredFrom } from '#src/tempview.ts';
import type { FakeGroups } from '#src/groups.ts';
import { HeldMoves, moveSides } from '#src/wsmove.ts';
import { createFolders, folderTop, gitFoldersOf, holdsHome, HOME, nested } from '#src/wsfolders.ts';
import { newWorkspaceLead, optionalLeadAccount } from '#src/workspace-lead.ts';

export { PLAIN_NAMES } from '#src/names.ts';

interface Host {
  sessions: Map<string, Session>;
  work: FakeWork;
  accounts: Pick<FakeAccounts, 'list'>;
  tasks: Pick<FakeTasks, 'all'>;
  held: Map<string, unknown[]>;
  proposals: Pick<FakeProposals, 'hold'>;
  groups: Pick<FakeGroups, 'of'>;
  admin: Pick<FakeAdmin, 'worktrees' | 'projectsFolder' | 'reach' | 'moveSide' | 'settings'>;
  context: { keep(agent: string, texts: Record<string, string>, by: string): unknown; texts: Map<string, unknown> };
  emit(topic: Topic, type: string, f?: { agent?: string; actor?: Actor; data?: Record<string, unknown> }): void;
}
type Ok = (said: string, extra?: object) => object;

const METHODS = /^(workspaces\.list|workspace\.(create|set|delete|move|move\.now)|action\.dismiss)$/;
const NAME = /^[a-z][a-z0-9-]{0,31}$/;
/** Folders that are there but in no git checkout: taken as plain folders (git false). Any other unknown folder is not_found. */
const PLAIN_FOLDERS = [`${HOME}/Documents/recipe-site`, `${HOME}/Documents/notes`];
/** The seeded handline workspace holds a second repo and a plain folder beside its own. */
const SEEDED_ADDED: [string, string[]][] = [['handline', ['/work/docs-site', PLAIN_FOLDERS[0]]]];

/** A folder's name as a workspace name: lowercase, other runs as -, starting with a letter, at most 32. */
const nameFrom = (w: string) =>
  w
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^[-0-9]+|-+$/g, '')
    .slice(0, 32)
    .replace(/-+$/, '');

const notFound = (message: string, what: string) => new Failure('not_found', message, { what });

const ICON = /^[a-z0-9-]{1,32}$/;
const IMAGE = /^data:image\/(png|jpeg|webp);base64,[A-Za-z0-9+/]+={0,2}$/;
const IMAGE_MAX = 32 << 10;

function iconWords(icon: string | undefined): string {
  if (!icon) return 'its letter';
  return IMAGE.test(icon) ? 'an uploaded image' : icon;
}
const TINTS = 6;
type Look = { icon?: string; tint?: number };

/** setting.set's icon or tint, checked as the daemon does: null (a reset) draws it from its letter and key again. */
function lookOf(key: 'icon' | 'tint', v: unknown): Look {
  if (key === 'icon') {
    if (v === null) return { icon: '' };
    if (typeof v !== 'string' || (v !== '' && !ICON.test(v) && !(v.length <= IMAGE_MAX && IMAGE.test(v))))
      throw invalidParams('icon is a name of lowercase letters, digits and -, up to 32, a png, jpeg or webp data URL, or ""', 'value');
    return { icon: v };
  }
  if (v === null) return { tint: -1 };
  if (!Number.isInteger(v) || (v as number) < 0 || (v as number) >= TINTS)
    throw invalidParams(`tint is a whole number from 0 to ${TINTS - 1}`, 'value');
  return { tint: v as number };
}

export class FakeWorkspaces {
  private names = new Map<string, string>();
  private folders = new Map<string, string>();
  private added = new Map<string, string[]>(SEEDED_ADDED);
  private modes = new Map<string, Workspace['session_mode']>();
  private icons = new Map<string, string>();
  private tints = new Map<string, number>();
  /** The machine a workspace is on, by segment, when it is not the master's own. */
  private machines = new Map<string, string>();
  readonly moves = new HeldMoves(() => this.changed());

  /** The folder each agent works in, when it is not its workspace's default. */
  private works = new Map<string, string>();
  /** Segments whose lead is being made: their name and folder are taken before the lead is registered. */
  private starting = new Set<string>();
  /** The segments made with a carry, and the operation that starts each lead. */
  private bringing = new Map<string, string>();
  /** Plain folders: the seeded ones until workspace.create makes one a git checkout. */
  private plain = new Set(PLAIN_FOLDERS);
  /** Folders workspace.create made git checkouts: a plain one given, or a new one under projects_folder. */
  private made = new Set<string>();
  private host: Host;

  constructor(host: Host) {
    this.host = host;
  }

  owns = (method: string): boolean => METHODS.test(method);

  list(): Workspace[] {
    const hirers = new Map(
      [...this.host.sessions].flatMap(([k, s]) => (s.fx.view?.hired_from ? [[k, s.fx.view.hired_from] as const] : [])),
    );
    // A workspace being made is listed at once, as the daemon's row is written before its lead starts.
    const keys = [...this.host.sessions.keys(), ...this.unborn()];
    const loading = new Set([...this.bringing].filter(([, op]) => this.host.work.running(op)).map(([seg]) => workspaceKey(seg)));
    return workspacesOf({
      agents: keys,
      hirers,
      names: this.names,
      folders: this.folderOf(),
      added: this.added,
      plain: (f) => this.plain.has(f),
      modes: this.modes,
      icons: this.icons,
      tints: this.tints,
      machines: this.machines,
      groups: this.host.groups.of,
    }).map((w) => this.moves.mark(loading.has(w.key) ? { ...w, bringing_in: true } : w));
  }

  /** The segments still starting: one whose lead is registered is no longer, so its lead can go as any lead does. */
  private unborn(): string[] {
    for (const seg of this.starting) if (this.host.sessions.has(seg)) this.starting.delete(seg);
    return [...this.starting];
  }

  /** A seed's workspace on a lent machine, by its node id. */
  putOn = (seg: string, node: string) => void this.machines.set(seg, node);
  /** The node agent key's sessions run on: its workspace's machine. */
  machineOf = (key: string): string => this.machines.get(this.segOf(key)) ?? SELF_NODE;

  /** The machine agent key's workspace is set to; none on the master. */
  pinnedMachine = (key: string): string | undefined => this.machines.get(this.segOf(key));

  /** The folder agent key works in: its own, else its workspace's default. */
  folderFor(key: string): string | null {
    const ws = this.list().find((w) => w.key === identOf(key, hiredFrom(this.host.sessions, key)).workspace);
    return this.works.get(key) ?? ws?.folder ?? null;
  }

  /** The session_mode of the workspace agent key belongs to. */
  modeOf(key: string): Workspace['session_mode'] {
    return this.modes.get(this.segOf(key)) ?? 'chat';
  }

  /** The name agent.create gives an agent of workspace (key or name) when none is typed: the first plain name free there, else ada-2, ada-3 and so on. */
  defaultName(workspace: unknown): string {
    const { seg } = this.find(workspace);
    const free = (n: string) => !this.host.sessions.has(`${seg}.${n}`);
    const named = PLAIN_NAMES.find(free);
    if (named) return named;
    for (let i = 2; ; i++) if (free(`${PLAIN_NAMES[0]}-${i}`)) return `${PLAIN_NAMES[0]}-${i}`; // as names.Free: the first free with a number
  }

  /** agent.create's workspace and folder: the dotted name it registers, and the folder of it (its default if none) as a repo. */
  place(name: string, workspace: unknown, folder: unknown): { name: string; repo: Repo; git: boolean } {
    if (name.includes('.')) throw invalidParams('name is a plain name in its workspace, with no dot', 'name');
    const { seg, ws } = this.find(workspace);
    if (!ws.folder) throw refused({ gate: 'state', reason: `workspace ${ws.name} has no folder to work in yet` });
    const f = folder === undefined ? ws.folders[0] : ws.folders.find((x) => x.path === folder);
    if (!f) throw invalidParams(`folder is one of workspace ${ws.name}'s folders`, 'folder');
    return { name: `${seg}.${name}`, repo: this.repoAt(f.path), git: f.git };
  }

  /** Agent works in folder from now on: kept only when it is not its workspace's default. */
  settle(agent: string, folder: string): void {
    if (folder === this.list().find((w) => w.key === identOf(agent, hiredFrom(this.host.sessions, agent)).workspace)?.folder)
      this.works.delete(agent);
    else this.works.set(agent, folder);
  }

  /** The git folders of this machine's workspaces that the fake has, as gitFoldersOf says. */
  gitFolders = () => gitFoldersOf(this.list(), this.host.admin.worktrees, [...this.made, ...[...this.added.values()].flat()]);

  /** The top a folder given to workspace.create is kept as, as folderTop says. */
  private topOf(given: string): string {
    const { repos, recent } = this.host.admin.worktrees;
    return folderTop(given, [...repos, ...recent].map((r) => r.path).concat(...this.made), (f) => this.plain.has(f));
  }

  /** The repo a folder is: a known one, or a plain folder as one on main. */
  private repoAt(path: string): Repo {
    const known = this.host.admin.worktrees.known().find((r) => r.path === path);
    return { default_branch: 'main', setup: { script: '', copy: [], last: null }, ...known, name: path.split('/').pop()!, path };
  }

  /** Each segment's folder: a seeded workspace's is the repo of its name. */
  private folderOf(): Map<string, string> {
    return new Map([...this.host.admin.worktrees.repos.map((r): [string, string] => [r.name, r.path]), ...this.folders]);
  }

  private segments = () => new Set([...this.host.sessions.keys()].map(segment).concat(...this.unborn()));

  call({ method, p, ok, actor, person }: { method: string; p: Record<string, unknown>; ok: Ok; actor: Actor; person: string }): unknown {
    switch (method) {
      case 'workspaces.list':
        return { workspaces: this.list() };
      case 'workspace.create':
        return this.create(p, ok, { actor, person });
      case 'workspace.set':
        return this.set(p, ok);
      case 'workspace.move':
        return this.move(p, ok);
      case 'action.dismiss':
        return this.moves.dismiss(p.action, ok);
      case 'workspace.move.now':
        return ((f) => this.moves.call(workspaceKey(f.seg), f.ws.name))(this.find(p.workspace));
      default:
        return this.remove(p, ok, actor);
    }
  }

  /** The workspace a key (w3) or a name names, as its segment. */
  private find(ref: unknown): { seg: string; ws: Workspace } {
    const ws = this.list().find((w) => w.key === ref || w.name === ref);
    const seg = ws && [...this.segments()].find((s) => (this.names.get(s) ?? s) === ws.name);
    if (ws && seg) return { seg, ws };
    throw notFound(`no workspace ${String(ref)}`, 'workspace');
  }

  private checkName(name: unknown, self?: string): string {
    if (typeof name !== 'string' || !NAME.test(name))
      throw invalidParams('name is lowercase letters, digits and -, 1 to 32 long, starting with a letter', 'name');
    const taken = this.list().some((w) => w.name === name) || this.segments().has(name) || PEOPLE.some((x) => x.handle === name);
    if (name !== self && taken) throw refused({ gate: 'state', reason: `${name} is already a workspace's or a person's name` });
    return name;
  }

  /** base, else base-2, base-3 and so on, the suffix kept whole within 32 as names.Free does: the first no workspace, agent segment or
   * handle has. */
  private freeName(base: string): string {
    const free = (n: string) => !this.list().some((w) => w.name === n) && !this.segments().has(n) && !PEOPLE.some((x) => x.handle === n);
    if (free(base)) return base;
    for (let i = 2; ; i++) {
      const end = `-${i}`;
      const w = (base.length > 32 - end.length ? base.slice(0, 32 - end.length).replace(/-$/, '') : base) + end;
      if (free(w)) return w;
    }
  }

  /** workspace.create's typed name, as the daemon's taken: a workspace's name given with another folder takes name-2, name-3 and so
   * on; with none, or that workspace's own folder (or one in or holding it), it is refused, so a call made again makes no second one. */
  private createName(name: unknown, at: string | undefined): string {
    const ws = this.list().find((w) => w.name === name);
    if (!ws) return this.checkName(name);
    if (!at || ws.folders.some((f) => nested(f.path, at))) throw refused({ gate: 'state', reason: `workspace ${ws.name} exists already` });
    return this.freeName(ws.name);
  }

  /** The segment of the workspace agent key is in: a temp's is its hirer's. */
  private segOf = (key: string) => segment(hiredFrom(this.host.sessions, key) || key);
  private agentsOf = (seg: string) => [...this.host.sessions.keys()].filter((k) => this.segOf(k) === seg);

  private retryLead(name: unknown, folder: string | undefined) {
    const ws = this.list().find((workspace) => workspace.name === name);
    if (!ws?.folder || (folder && ws.folder !== folder)) return undefined;
    const { seg } = this.find(ws.key);
    const lead = this.host.sessions.get(seg);
    if (!lead || !this.host.work.workspaceStartFailed(seg) || this.agentsOf(seg).length !== 1) return undefined;
    const owners = new Set([seg, ws.key]);
    if (this.host.tasks.all().some((task) => owners.has(task.to) || owners.has(task.from))) return undefined;
    return { lead, folder: ws.folder, workspace: ws.key };
  }

  /** workspace.create: the checkout the folder is in, then agent.create's operation for its lead. Another workspace's folder fails it.
   * No name: the folder's, else "workspace", the first free; no folder: a new one <projects_folder>/<name>. A role and base given are the
   * lead's first versions, by the caller. */
  private create(p: Record<string, unknown>, ok: Ok, { actor, person }: { actor: Actor; person: string }) {
    const blank = (v: unknown) => v === undefined || (typeof v === 'string' && !v.trim());
    if (!blank(p.folder) && typeof p.folder !== 'string') throw invalidParams('folder is an absolute path', 'folder');
    const machine = this.host.admin.reach(p.machine);
    const texts: Record<string, string> = {};
    for (const k of ['role', 'base'] as const) {
      const v = p[k];
      if (v === undefined || v === null) continue;
      const why = typeof v === 'string' ? textRefusal(k, v) : `${k} is text`;
      if (why) throw invalidParams(why, k);
      texts[k] = v as string;
    }
    const given = blank(p.folder) ? undefined : (p.folder as string);
    let at = given && this.topOf(given);
    const { extra, setups } = createFolders(p, { topOf: (f) => this.topOf(f), folder: given, top: at });
    const retry = this.retryLead(p.name, at);
    const name =
      retry?.lead.fx.name ??
      (blank(p.name) ? this.freeName(nameFrom(at?.split('/').pop() ?? '') || 'workspace') : this.createName(p.name, at));
    const pin = optionalLeadAccount(p.account);
    const carry = carryOf(p.carry, machine);
    at ??= retry?.folder;
    if (at && holdsHome(at))
      throw refused({
        gate: 'state',
        reason: `${at} could not be made a git checkout: it holds the home folder: choose a project folder inside it`,
      });
    const fresh = !at || this.plain.has(at); // a plain folder, or a new one: made a git checkout, as its lead starts only in one
    at ??= `${this.host.admin.projectsFolder()}/${name}`;
    const repo = this.repoAt(at);
    const fx =
      retry?.lead.fx ??
      newWorkspaceLead({
        name,
        owner: person,
        repo,
        node: machine ?? SELF_NODE,
        pin,
        accounts: this.host.accounts.list().accounts,
        settings: this.host.admin.settings().values,
      });
    // As the daemon's roster: a folder that is, is in or holds any folder of another workspace fails the operation.
    const theirs = (path: string) =>
      this.list().find((w) => w.key !== retry?.workspace && w.folders.some((f) => nested(f.path, path)))?.name;
    const clash = [repo.path, ...extra].find(theirs);
    const other = clash && theirs(clash);
    if (!other) {
      if (!retry) {
        this.names.delete(name);
        if (fresh) {
          this.plain.delete(at);
          this.made.add(at);
        }
        this.starting.add(name);
        this.folders.set(name, repo.path);
        if (machine) this.machines.set(name, machine);
      }
      this.added.set(name, [...new Set([...(retry ? (this.added.get(name) ?? []) : []), ...extra])]);
      for (const [path, s] of setups) this.host.admin.worktrees.keepSetup(path, s);
      this.host.context.keep(name, texts, actor.name);
    }
    const fails = other && `${clash} is the folder of workspace ${other}`;
    const id = this.host.work.launch({ kind: 'workspace.create', fx, base: repo.default_branch, repo, fails, retry: retry?.lead });
    if (!other && carry) this.bringing.set(name, id);
    // The daemon's workspaces table has the new row at once, and its watcher says so.
    if (!other) this.changed();
    return ok(`Creating workspace ${name}.`, { operation: id });
  }

  /** setting.set of a workspace's icon, tint or session_mode (null: a reset), by its name; null for another key. */
  setting(p: Record<string, unknown>, ok: Ok): { value: unknown } | null {
    const key = p.key;
    if (p.workspace == null || (key !== 'icon' && key !== 'tint' && key !== 'session_mode')) return null;
    if (!this.list().some((w) => w.name === p.workspace)) throw notFound(`no such workspace: ${String(p.workspace)}`, 'workspace');
    const { seg, ws } = this.find(p.workspace);
    const v = p.reset === true ? null : p.value;
    const said: string[] = [];
    let changed: boolean;
    if (key === 'session_mode') {
      const mode = (v ?? 'chat') as Workspace['session_mode'];
      if (mode !== 'terminal' && mode !== 'chat') throw invalidParams('session_mode is one of terminal, chat', 'value');
      changed = mode !== this.modeOf(seg);
      if (changed) this.modes.set(seg, mode);
      said.push(`Its sessions run in ${mode} mode unless an agent says.`);
    } else changed = this.draw(seg, lookOf(key, v), said);
    if (changed) this.changed();
    return { value: ok(changed ? said.join(' ') : `${ws.name}'s ${key} is so already.`) };
  }

  /** workspace.set: a new name (its agents' sessions run on), or a folder added or one taken away. Every part is checked before any
   * is made. */
  private set(p: Record<string, unknown>, ok: Ok) {
    const { seg, ws } = this.find(p.workspace);
    for (const k of ['add_folder', 'remove_folder'] as const)
      if (p[k] !== undefined && (typeof p[k] !== 'string' || !p[k])) throw invalidParams(`${k} is a non-empty string`, k);
    const add = p.add_folder as string | undefined;
    const gone = p.remove_folder as string | undefined;
    if ([p.name, add || undefined, gone || undefined].every((v) => v === undefined))
      throw invalidParams('name, add_folder or remove_folder says what changes', 'name');
    const name = p.name === undefined ? ws.name : this.checkName(p.name, ws.name);
    const paths = ws.folders.map((f) => f.path);
    const adding = add !== undefined && !paths.includes(add);
    if (adding) {
      const { repos, recent } = this.host.admin.worktrees;
      if (!PLAIN_FOLDERS.includes(add) && !this.made.has(add) && ![...repos, ...recent].some((r) => r.path === add))
        throw refused({ gate: 'state', reason: `${add} is not a folder` });
      if (this.list().some((w) => w.key !== ws.key && w.folders.some((f) => f.path === add)))
        throw refused({ gate: 'state', reason: `${add} is another workspace's folder` });
    }
    if (gone !== undefined) {
      if (!paths.includes(gone)) throw refused({ gate: 'state', reason: `${gone} is not a folder of this workspace` });
      const busy = this.agentsOf(seg).filter((a) => this.folderFor(a) === gone);
      if (busy.length)
        throw refused({ gate: 'state', reason: `${busy.length} of its agents work in ${gone}: give them another folder first` });
    }
    const said: string[] = [];
    if (p.name !== undefined) said.push(name === ws.name ? `${name} is its name already.` : `${ws.name} is ${name} now.`);
    if (name !== ws.name) this.names.set(seg, name);
    let next = paths;
    if (adding) {
      next = [...next, add];
      said.push(`Added ${add}.`);
    }
    if (gone !== undefined) {
      next = next.filter((f) => f !== gone);
      said.push(`Took ${gone} away.`);
    }
    if (next !== paths) {
      this.folders.set(seg, next[0] ?? '');
      this.added.set(seg, next.slice(1));
    }
    if (name !== ws.name || next !== paths) this.changed();
    return ok(said.join(' ') || `${add} is a folder of ${ws.name} already.`);
  }

  /** A workspace's icon and tint for segment seg, each said when it changes: "" and -1 draw it from its letter and key again. */
  private draw(seg: string, { icon, tint }: Look, said: string[]): boolean {
    const newIcon = icon !== undefined && icon !== (this.icons.get(seg) ?? '');
    if (newIcon) {
      if (icon) this.icons.set(seg, icon);
      else this.icons.delete(seg);
      said.push(`It is drawn with ${iconWords(icon)}.`);
    }
    const newTint = tint !== undefined && tint !== (this.tints.get(seg) ?? -1);
    if (newTint) {
      if (tint >= 0) this.tints.set(seg, tint);
      else this.tints.delete(seg);
      said.push(tint >= 0 ? `Its tint is ${tint}.` : 'Its tint is picked from its key.');
    }
    return newIcon || newTint;
  }

  /** A write to the workspaces table: the daemon's watcher tells both topics that read it, workspaces.list's and node.status's. */
  private changed() {
    this.host.emit('workspaces', 'workspaces.changed', { data: {} });
    this.host.emit('nodes', 'nodes.changed', { data: {} });
  }

  /** workspace.move: the workspace's machine is the one given at once; the copy and the wait for turns are the daemon's. An unknown
   * machine is not_found; what else it refuses, and what it says, is movedSaid's. */
  private move(p: Record<string, unknown>, ok: Ok) {
    const { seg, ws } = this.find(p.workspace);
    if (typeof p.machine !== 'string' || !p.machine) throw invalidParams("machine is a machine's node id", 'machine');
    const { from, to } = moveSides((node) => this.host.admin.moveSide(node), ws, [this.machineOf(seg), p.machine]);
    const at = { ws, from, to, machines: this.machines, seg, repos: this.host.admin.worktrees.repos };
    const { action, said } = this.moves.begin(workspaceKey(seg), { machine: p.machine, wait: p.wait === true }, at);
    return ok(said, { action });
  }

  /** workspace.delete: every agent retired, its open session closed, the lead last, or nothing at all. One with a turn running is held until
   * proposal.apply_now or proposal.withdraw ends it. */
  private remove(p: Record<string, unknown>, ok: Ok, actor: Actor) {
    const { seg, ws } = orSettledGone('workspace', p.workspace, () => this.find(p.workspace));
    if (p.worktree !== undefined && p.worktree !== 'save' && p.worktree !== 'force')
      throw invalidParams('worktree is save or force', 'worktree');
    const agents = this.agentsOf(seg);
    const held = agents.flatMap((a) => this.host.held.get(a) ?? []);
    if (held.length && !p.worktree)
      throw refused({ gate: 'dirty', reason: `${ws.name} has work in its worktrees.`, hint: undefined, data: { worktrees: held } });
    const running = agents.filter((a) => this.host.sessions.get(a)?.state === 'running');
    if (running.length)
      return this.host.proposals.hold({
        title: `workspace ${ws.name}`,
        agent: `${agents.length} changes`,
        waiting: running,
        apply: () => this.drop({ seg, agents, ok, actor, name: ws.name }),
      });
    return this.drop({ seg, agents, ok, actor, name: ws.name });
  }

  private drop({ seg, agents, ok, actor, name }: { seg: string; agents: string[]; ok: Ok; actor: Actor; name: string }) {
    for (const a of agents.sort((x, y) => Number(x === seg) - Number(y === seg))) {
      this.host.sessions.delete(a);
      this.host.held.delete(a);
      this.host.context.texts.delete(a);
      this.host.emit('agents', 'agent.removed', { agent: a, actor, data: { key: a } });
    }
    this.names.delete(seg);
    this.folders.delete(seg);
    this.added.delete(seg);
    this.modes.delete(seg);
    this.icons.delete(seg);
    this.tints.delete(seg);
    this.machines.delete(seg);
    for (const a of agents) this.works.delete(a);
    this.starting.delete(seg);
    this.changed();
    return ok(`${name} is deleted.`);
  }
}
