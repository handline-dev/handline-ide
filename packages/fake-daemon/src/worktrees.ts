// The fake daemon's repos and worktrees: read-only, as the Python and Go daemons serve them today.
import { createHash } from 'node:crypto';
import type { PullUnavailable, RecentFolder, Repo, Worktree } from '@handline/contract';
import { CHATS, OWN_CHATS, RECENT } from '#src/recentfolders.ts';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { AGENTS } from '#src/fixtures.ts';
import { FakeDesks } from '#src/desks.ts';
import { MAIN_TSX } from '#src/sample-files.ts';
import { fileGet, MEDIA, placeOf } from '#src/fileget.ts';
import { badCopy, badScript, type SetupIn } from '#src/wsfolders.ts';

/** The methods this answers. */
const WORKTREES =
  /^(repos\.list|repos\.recent|repos\.chats|chats\.list|repo\.set|folder\.clone|worktrees\.list|worktree\.diff|worktree\.remove|files\.list|file\.read|file\.write|file\.get|desks\.list|desk\.pin)$/;

const REPOS: Repo[] = [
  {
    name: 'handline',
    path: '/work/handline',
    default_branch: 'main',
    setup: {
      script: 'pnpm install',
      copy: ['.env'],
      last: {
        at: '2026-11-17T09:00:00Z',
        worktree: '/work/handline.worktrees.noindex/handline.ui',
        ok: true,
        copied: ['.env'],
        missing: [],
        error: '',
        output: 'Done in 4.2s',
      },
    },
  },
  { name: 'docs-site', path: '/work/docs-site', default_branch: 'master', setup: { script: '', copy: [], last: null } },
];

/** Lines a made-up diff shows, code for code files and prose for the rest, so it reads like a real one. */
const CODE = [
  "import { useChats } from '@handline/app-data';",
  'export function UnreadBadge({ count }: { count: number }) {',
  '  if (!count) return null;',
  '  return <span className="rounded-full bg-danger px-1.5 text-xs text-bg">{count}</span>;',
  '}',
  'const unread = chats.filter((c) => c.unread > 0).length;',
];
const PROSE = ['## Unread chats', 'A chat counts as unread until its newest message is seen.', 'The badge shows the count, up to 99.'];

/** A unified diff for one changed file, made up from its counts (at most six lines a side): the fake has no repository to run git in.
 *  Its hunk header counts the lines it shows, as git's does, and only a changed file has a line that stayed. */
const unified = (c: Worktree['changed'][number]): string => {
  const pool = /\.(tsx?|go|js)$/.test(c.path) ? CODE : PROSE;
  const add = Array.from({ length: Math.min(c.added, 6) }, (_, i) => `+${pool[i % pool.length]}`);
  const del = Array.from({ length: Math.min(c.deleted, 6) }, (_, i) => `-${pool[(i + 3) % pool.length]}`);
  const kept = c.status === 'M' ? [` ${c.path.endsWith('.md') ? '# Notes' : "import { useMemo } from 'react';"}`] : [];
  const head = [
    `diff --git a/${c.path} b/${c.path}`,
    ...(c.status === 'A' ? ['new file mode 100644'] : c.status === 'D' ? ['deleted file mode 100644'] : []),
  ];
  const side = (n: number) => (n ? `1,${n}` : '0,0');
  return [
    ...head,
    `--- ${c.status === 'A' ? '/dev/null' : `a/${c.path}`}`,
    `+++ ${c.status === 'D' ? '/dev/null' : `b/${c.path}`}`,
    `@@ -${side(kept.length + del.length)} +${side(kept.length + add.length)} @@`,
    ...kept,
    ...del,
    ...add,
    '',
  ].join('\n');
};

const file = ({ path, status, added, deleted }: { path: string; status: string; added: number; deleted: number }) => ({
  path,
  status,
  added,
  deleted,
});

/** What every worktree carries besides its changed files: base, files and commits, the size housekeeping measured, its pull request. */
const facts = (
  files: number,
  more: Partial<Pick<Worktree, 'base' | 'commits_ahead' | 'size_bytes' | 'pr'>> = {},
): Pick<Worktree, 'base' | 'files_changed' | 'commits_ahead' | 'size_bytes' | 'pr'> => ({
  base: 'main',
  files_changed: files,
  commits_ahead: 0,
  size_bytes: null,
  pr: null,
  ...more,
});

/** A worktree no agent records, with nothing in it yet. */
const plain = (path: string, branch: string): Omit<Worktree, 'base' | 'files_changed' | 'commits_ahead' | 'size_bytes' | 'pr'> => ({
  path,
  repo: 'handline',
  branch,
  owner: null,
  parent: null,
  children: [],
  status: 'todo',
  changed: [],
});

/** One worktree per agent fixture, plus a spare with no owner and a docs one with a status outside the four a board knows. */
const seed = (): Worktree[] => {
  const status: Record<string, string> = {
    'handline.term-build': 'in progress',
    'handline.architect': 'in review',
    'handline.auditor': 'todo',
  };
  const changed: Record<string, Worktree['changed']> = {
    'handline.term-build': [
      file({ path: 'apps/web/src/Worktrees.tsx', status: 'A', added: 120, deleted: 0 }),
      file({ path: 'apps/web/src/route.ts', status: 'M', added: 6, deleted: 1 }),
      file({ path: 'docs/old.md', status: 'D', added: 0, deleted: 30 }),
    ],
    'handline.architect': [file({ path: 'docs/notes.md', status: 'M', added: 40, deleted: 12 })],
    'handline.auditor': [],
  };
  const rows: Worktree[] = AGENTS.map((a) => ({
    path: a.worktree,
    repo: 'handline',
    branch: a.branch,
    owner: a.name,
    parent: null,
    children: [],
    status: status[a.name] ?? 'todo',
    changed: changed[a.name] ?? [],
    ...facts(changed[a.name]?.length ?? 0),
  }));
  rows.push(
    {
      path: '/work/spare',
      repo: 'handline',
      branch: 'spare/old-idea',
      owner: null,
      parent: null,
      children: [],
      status: 'done',
      changed: [],
      ...facts(0),
    },
    {
      path: '/work/docs-site.writer',
      repo: 'docs-site',
      branch: 'writer/guide',
      owner: null,
      parent: null,
      children: [],
      status: 'blocked',
      changed: [
        file({ path: 'guide/start.md', status: 'M', added: 3, deleted: 3 }),
        file({ path: 'guide/new.md', status: '?', added: 0, deleted: 0 }),
      ],
      ...facts(2, { base: 'master' }),
    },
  );
  return rows;
};

/** Branches the worktrees.list facts fixtures read: clean, dirty, checks failing, a ready pull request. */
export const factsWorktrees = (): Worktree[] => [
  {
    ...plain('/work/facts-clean', 'facts/clean'),
    ...facts(0),
  },
  {
    ...plain('/work/facts-dirty', 'facts/dirty'),
    changed: [file({ path: 'src/a.ts', status: 'M', added: 4, deleted: 1 }), file({ path: 'src/b.ts', status: '?', added: 0, deleted: 0 })],
    ...facts(2, { commits_ahead: 2, size_bytes: 52_428_800 }),
  },
  {
    ...plain('/work/facts-failing', 'facts/failing'),
    ...facts(0, {
      commits_ahead: 3,
      pr: { number: 901, url: 'https://github.com/handline-dev/handline/pull/901', verdict: 'checks_failing', failing: 2 },
    }),
  },
  {
    ...plain('/work/facts-ready', 'facts/ready'),
    ...facts(0, { commits_ahead: 1, pr: { number: 902, url: 'https://github.com/handline-dev/handline/pull/902', verdict: 'ready' } }),
  },
];

/** The folders and file names file.write never touches, and the only endings it writes, as the contract's `denied` gate says. */
const DENIED_DIRS = ['.git', '.claude', '.github', '.husky', '.codex', '.cursor', '.vscode', '.devcontainer', 'hooks'];
const DENIED_NAMES = [
  'settings.json',
  'settings.local.json',
  '.mcp.json',
  'mcp.json',
  'hooks.json',
  'package.json',
  '.claude.json',
  'tsconfig.json',
  'turbo.json',
  'deno.json',
  'composer.json',
  'lefthook.json',
];
const etagOf = (text: string) => createHash('sha256').update(text).digest('hex');
const FILE_CAP = 1 << 20;

export class FakeWorktrees {
  /** The files file.read serves, by full path; file.write changes them. */
  files = new Map<string, { text: string; mtime: string }>([
    ['/work/handline/docs/big.md', { text: 'a'.repeat((1 << 20) + 10), mtime: '2026-10-17T09:00:00Z' }],
    ['/work/handline/docs/notes.md', { text: '# Notes\n\n- the File tab\n', mtime: '2026-10-17T09:00:00Z' }],
    ['/work/handline/src/app/Main.tsx', { text: MAIN_TSX, mtime: '2026-10-17T09:00:00Z' }],
  ]);

  /** What files.list sees of each agent's worktree: git's tracked and untracked files, the ignored ones already left out. */
  listed = new Map<string, { path: string; size: number }[]>([
    [
      'handline.architect',
      [
        ['.gitignore', 7],
        ['README.md', 6],
        ['docs/domain.md', 1],
        ['lib/main.go', 1],
        ['main/run.sh', 1],
        ['notes/todo.md', 1],
        ['src/app/Main.tsx', 1],
        ['src/app/main_test.go', 1],
        ['src/my_animation.ts', 1],
      ].map(([path, size]) => ({ path: path as string, size: size as number })),
    ],
  ]);

  private on: boolean;
  /** What worktrees.list serves; a test replaces it. */
  rows: Worktree[] = seed();
  /** Why worktrees.list shows no pull request (a daemon whose gh cannot be used); null when it can. A test sets it. */
  prsUnavailable: PullUnavailable | null = null;
  repos: Repo[] = REPOS.map((r) => ({ ...r }));
  /** The project's desks (desks.list, desk.pin). */
  desks = new FakeDesks();
  recent: RecentFolder[] = RECENT.map((f) => ({ ...f }));

  /** `on` false is a daemon that lists none of these methods. */
  private projects: () => string;
  /** The lent node a machine param names, null for this one; an offline one is refused. */
  private reach: (machine: unknown) => string | null;

  constructor(on: boolean, projects: () => string, reach: (machine: unknown) => string | null) {
    this.on = on;
    this.projects = projects;
    this.reach = reach;
  }

  /** Every workspace folder that is a git checkout; the daemon sets it. */
  workspaceFolders: () => string[] = () => [];
  /** The repos of workspace folders that are not in repos, by path, made when first asked so a setup kept on one stays. */
  private kept = new Map<string, Repo>();

  /** The repos agents work in, as the daemon's Repos: every agent's folder (repos) and every workspace folder that is a git checkout. */
  known(): Repo[] {
    const out = [...this.repos];
    for (const path of this.workspaceFolders()) if (!out.some((r) => r.path === path)) out.push(this.keptAt(path));
    return out;
  }

  private keptAt(path: string): Repo {
    let r = this.kept.get(path);
    if (!r) {
      r = { name: path.split('/').pop()!, path, default_branch: 'main', setup: { script: '', copy: [], last: null } };
      this.kept.set(path, r);
    }
    return r;
  }

  /** A folder's setup kept, as workspace.create keeps one before its lead starts. */
  keepSetup(path: string, s: SetupIn): void {
    const r = this.repos.find((x) => x.path === path) ?? this.keptAt(path);
    r.setup = { ...r.setup, ...s };
  }

  lists = (name: string): boolean => this.on || !WORKTREES.test(name);

  owns = (name: string): boolean => WORKTREES.test(name);

  call(method: string, p: Record<string, unknown>): unknown {
    if (method.startsWith('desk')) return this.desks.call(method, p);
    switch (method) {
      case 'repos.list':
        return { repos: structuredClone(this.known()) };
      case 'repos.recent':
        return { folders: this.recent.map((f) => ({ ...f })) };
      case 'repos.chats':
        if (typeof p.path !== 'string' || !p.path.startsWith('/'))
          throw invalidParams('path is a folder, as repos.recent gives it', 'path');
        return { chats: (CHATS[p.path] ?? []).map((c) => ({ ...c })) };
      case 'chats.list': {
        // One folder, or every folder when none is named; newest first, 50 a page, `before` the last of the page held.
        const own = typeof p.folder === 'string' ? (OWN_CHATS[p.folder] ?? []) : Object.values(OWN_CHATS).flat();
        const before = typeof p.before === 'string' ? Date.parse(p.before) : Infinity;
        if (Number.isNaN(before)) throw invalidParams("before is a time, as a chat's last gives it", 'before');
        const beforeId = typeof p.before_id === 'string' ? p.before_id : '';
        // Equal times come by id, newest id first; with before_id only those after it are left, as the live daemon does.
        const page = own
          .filter((c) => Date.parse(c.last) < before || (beforeId !== '' && Date.parse(c.last) === before && c.id < beforeId))
          .sort((a, b) => Date.parse(b.last) - Date.parse(a.last) || (a.id < b.id ? 1 : -1));
        return { chats: page.slice(0, 50).map((c) => ({ ...c })) };
      }
      case 'repo.set': {
        const repo = this.known().find((r) => r.path === p.path);
        if (!repo)
          throw new Failure('not_found', `"${String(p.path)}" is no repo an agent works in (repos.list)`, { what: 'repo', name: p.path });
        if (p.script === undefined && p.copy === undefined) throw invalidParams('name script or copy', 'script');
        if (p.script !== undefined && p.script !== null && typeof p.script !== 'string')
          throw invalidParams('script is text, or null', 'script');
        if (p.copy !== undefined && p.copy !== null && !(Array.isArray(p.copy) && p.copy.every((c) => typeof c === 'string')))
          throw invalidParams('copy is a list of paths, or null', 'copy');
        const copy = p.copy === undefined ? repo.setup.copy : (p.copy ?? []).map((c) => c.trim());
        const bad = badCopy(copy);
        if (bad !== undefined) throw invalidParams(`copy path "${bad}" is not a path inside the repo`, 'copy');
        const long = typeof p.script === 'string' && badScript(p.script);
        if (long) throw invalidParams(long, 'script');
        repo.setup = {
          ...repo.setup,
          copy,
          script: p.script === undefined ? repo.setup.script : (p.script ?? '').trim(),
        };
        return { accepted: true, said: `setup set for ${repo.path}` };
      }
      case 'folder.clone': {
        const url = typeof p.url === 'string' ? p.url.trim() : '';
        if (!/^(https|ssh|git):\/\/|^[^/:]+:(?!:)/i.test(url) || url.startsWith('-'))
          throw invalidParams("url is a repository's https, ssh or git address", 'url');
        if (p.path !== undefined && (typeof p.path !== 'string' || !p.path.startsWith('/')))
          throw invalidParams('path is an absolute path', 'path');
        this.reach(p.machine); // a lent machine's projects folder is at the same path as this one's
        const name = url
          .replace(/\/+$/, '')
          .split(/[/:]/)
          .pop()!
          .replace(/\.git$/, '');
        const path = p.path ?? `${this.projects()}/${name}`;
        if (path === '/' || [...this.repos, ...this.recent].some((r) => r.path === path))
          throw refused({ gate: 'state', reason: `${path} already exists and is not empty: choose another folder` });
        return { accepted: true, said: `${url.replace(/\/\/[^@/]*@/, '//')} is cloned into ${path}`, path };
      }
      case 'worktrees.list': {
        if (p.repo !== undefined && typeof p.repo !== 'string') throw invalidParams('repo must be a string', 'repo');
        if (p.owner !== undefined && typeof p.owner !== 'string') throw invalidParams('owner must be a string', 'owner');
        const repo = p.repo;
        const rows = this.rows.filter((w) => (!repo || w.repo === repo) && (p.owner === undefined || w.owner === p.owner));
        return { worktrees: structuredClone(rows), prs_unavailable: this.prsUnavailable };
      }
      case 'worktree.diff': {
        if (typeof p.path !== 'string' || !p.path) throw invalidParams('worktree.diff needs a path', 'path');
        if (p.file !== undefined && (typeof p.file !== 'string' || p.file.startsWith('/') || p.file.split('/').includes('..')))
          throw invalidParams('the file must stay inside the worktree', 'file');
        if (p.against !== undefined && p.against !== 'head' && p.against !== 'base')
          throw invalidParams('against is "head" or "base"', 'against');
        if (!this.rows.some((w) => w.path === p.path)) throw new Failure('not_found', `no worktree ${p.path}`, { what: 'path' });
        const row = this.rows.find((w) => w.path === p.path)!;
        const files = row.changed.filter((c) => (p.file === undefined ? c.status !== '?' : c.path === p.file));
        const against = p.against === 'base' ? 'base' : 'head';
        const diffs = files.map(unified);
        // Counted from the lines drawn, as git's numstat counts the diff it prints.
        const count = (d: string, sign: string) => d.split('\n').filter((l) => l.startsWith(sign) && !l.startsWith(sign.repeat(3))).length;
        return {
          path: p.path,
          file: p.file ?? null,
          files: files.map((c, i) => ({ path: c.path, added: count(diffs[i], '+'), deleted: count(diffs[i], '-'), binary: false })),
          diff: diffs.join(''),
          truncated: false,
          against,
          base_ref: against === 'base' ? `origin/${row.base}` : null,
        };
      }
      case 'files.list':
        return this.list(p);
      case 'file.read':
      case 'file.write':
        return this.file(method, p);
      case 'file.get':
        return fileGet(p, this.files);
      default:
        throw new Failure('refused', `the fake daemon does not serve ${method}`, { reason: 'unsupported', gate: 'unsupported' });
    }
  }

  /** files.list as the contract ranks it: inside the name, then elsewhere in the path, then spread out; shorter, then byte order. */
  private list(p: Record<string, unknown>): unknown {
    const { agent, query, limit } = p;
    if (typeof agent !== 'string' || !agent) throw invalidParams('agent is an agent name', 'agent');
    if (query !== undefined && query !== null && typeof query !== 'string') throw invalidParams('query is a string', 'query');
    if (limit !== undefined && limit !== null && (!Number.isInteger(limit) || (limit as number) < 1 || (limit as number) > 200))
      throw invalidParams('limit is an integer from 1 to 200', 'limit');
    const files = this.listed.get(agent);
    if (!files) throw new Failure('not_found', `no worktree for ${agent}`, { what: 'agent' });
    const q = typeof query === 'string' ? query.toLowerCase() : '';
    const tier = (path: string): number => {
      const lower = path.toLowerCase();
      if (lower.slice(lower.lastIndexOf('/') + 1).includes(q)) return 0;
      if (lower.includes(q)) return 1;
      let i = 0;
      for (const c of lower) if (i < q.length && c === q[i]) i++;
      return i === q.length ? 2 : -1;
    };
    const bytes = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);
    const hits = files
      .map((f) => ({ f, t: q ? tier(f.path) : 0 }))
      .filter((h) => h.t >= 0)
      .sort((a, b) => (q ? a.t - b.t || a.f.path.length - b.f.path.length : 0) || bytes(a.f.path, b.f.path));
    const n = (limit as number | undefined) ?? 50;
    return { files: hits.slice(0, n).map((h) => ({ ...h.f })), more: hits.length > n };
  }

  private file(method: string, p: Record<string, unknown>): unknown {
    const { path, full } = placeOf(p);
    const have = this.files.get(full);
    if (method === 'file.read') {
      if (MEDIA.has(full)) throw invalidParams(`${path} is not text`, 'path');
      if (!have) throw new Failure('not_found', `${path} is not there`, { what: 'file' });
      const cut = have.text.length > FILE_CAP;
      return { text: have.text.slice(0, FILE_CAP), size: have.text.length, truncated: cut, mtime: have.mtime, etag: etagOf(have.text) };
    }
    const { text, etag } = p;
    if (typeof text !== 'string' || text.length > FILE_CAP) throw invalidParams('text is the whole new content', 'text');
    if (typeof etag !== 'string') throw invalidParams('etag is the etag read, or empty for a new file', 'etag');
    const parts = path.toLowerCase().split('/');
    const name = parts.pop()!;
    if (parts.some((d) => DENIED_DIRS.includes(d)) || DENIED_NAMES.includes(name) || !/\.(md|json)$/.test(name))
      throw refused({ gate: 'denied', reason: `${path} is not a file the daemon writes` });
    if (name.endsWith('.json')) {
      try {
        JSON.parse(text);
      } catch {
        throw invalidParams('text is not valid JSON', 'text');
      }
    }
    if (have && have.text.length > FILE_CAP) throw refused({ gate: 'too_big', reason: `${path} is over 1 MiB: it is not written back` });
    if (have ? etagOf(have.text) !== etag : etag !== '')
      throw refused({ gate: 'stale', reason: `${path} changed since that etag: read it again` });
    const mtime = new Date().toISOString().replace(/\.\d+Z$/, 'Z');
    this.files.set(full, { text, mtime });
    return { size: text.length, mtime, etag: etagOf(text) };
  }
}
