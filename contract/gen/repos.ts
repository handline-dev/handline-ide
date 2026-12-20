// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, AgentRef, PersonRef, PullUnavailable, Repo, RequestId, Role, Timestamp, Topic, Who, WriteKind } from './core.ts';

export type ChangedFile = {
  path: string;
  /** M, A, D, R or ?. */
  status: string;
  added: number;
  deleted: number;
};

export type WorktreePR = {
  number: number;
  url: string;
  /** merged: it was merged. draft: it is a draft. checks_failing: a check failed (`failing` counts them). changes_requested: a reviewer asked for changes. waiting_review: a review is required and none approved. ready: nothing holds it. */
  verdict: "ready" | "checks_failing" | "waiting_review" | "changes_requested" | "draft" | "merged";
  /** Present only when verdict is checks_failing: how many checks failed. */
  failing?: number;
};

export type Worktree = {
  path: string;
  repo: string;
  branch: string;
  owner: Who | null;
  parent: string | null;
  children: string[];
  status: string;
  changed: ChangedFile[];
  /** The branch it merges into: its repo's default branch. */
  base: string;
  /** Its changed and untracked files, as git status counts them. */
  files_changed: number;
  /** Its commits not on base. */
  commits_ahead: number;
  /** The bytes it takes on disk, as housekeeping last measured them (at most hourly, off the daemon's tick); null until measured. */
  size_bytes: number | null;
  /** The pull request of its branch, read with the daemon's own gh login and kept about a minute; null when the branch has none open or merged, it is base itself, or gh could not answer (never a guess). */
  pr: WorktreePR | null;
};

/** CodeMirror's ChangeSet.toJSON(): in document order, an integer is that many characters kept, and an array [n, ...lines] replaces n characters with the lines joined by \n ([n] deletes them). Lengths count UTF-16 code units, as CodeMirror does. The kept and replaced lengths add up to the document's length. */
export type ChangeSet = (number | ((number | string)[]))[];

export type DocUpdate = {
  /** The pushing editor's client id, which collab matches its own updates by; `disk` for a change made to the file outside the doc. */
  client: string;
  changes: ChangeSet;
  /** Who made it: the person's key for a push; for a disk change, the agent whose Edit, Write or MultiEdit named the file in the 10 s before it was seen; absent when the daemon cannot tell. */
  by?: AgentRef | PersonRef;
};

export type RecentFolder = {
  path: string;
  /** The folder's own name. */
  name: string;
  /** A session folder's newest session; a scanned one's later mtime of its .git/HEAD and .git/index. */
  touched_at: Timestamp;
  /** Claude Code and Codex sessions run in it over the last 30 days; 0 for a scanned folder. */
  sessions_30d: number;
  /** Ticked at first: 3 or more sessions_30d, the 5 with most at most. */
  picked: boolean;
  setup: ProposedSetup;
};

export type RepoFacts = {
  /** What runs its tests, by the files at its top: a package.json test script (pnpm, yarn or bun test by lockfile, bun.lock or bun.lockb for bun, else npm test), go.mod (go test ./...), a pytest or Python project file (pytest), a Makefile test target (make test), in that order; null for none. */
  test_command: string | null;
  /** The two newest open issues of its GitHub repo, by gh within 3 s; null when gh cannot tell. */
  issues: {
    number: number;
    title: string;
  }[] | null;
  /** How many issues of its GitHub repo are open, from the same gh answer as issues; null when gh cannot tell. */
  open_issues: number | null;
  /** Lines of tracked text files holding the word TODO or FIXME, at most 999. */
  todos: number;
  /** Files git status lists, untracked ones included. */
  uncommitted: number;
};

/** The worktree setup to offer for a folder (RepoSetup's script and copy). Proposed from the repo's own files when it has none: the install command of each lockfile at its top (pnpm-lock.yaml pnpm install, package-lock.json npm ci, yarn.lock yarn install, uv.lock uv sync, Gemfile.lock bundle install; joined by &&) and the .env files at its top git ignores, to copy. Nothing is saved: repo.set saves it once the person keeps the folder. */
export type ProposedSetup = {
  /** "" when no lockfile asks for one. */
  script: string;
  copy: string[];
  /** True when it is the setup already kept for this folder: shown, not saved again. */
  saved: boolean;
};

export interface ReposMethods {
  "repos.list": { params: { [key: string]: unknown }; result: {
    repos: Repo[];
  } };
  "repos.recent": { params: { [key: string]: unknown }; result: {
    folders: RecentFolder[];
  } };
  "repo.facts": { params: {
  path: string;
}; result: RepoFacts };
  "repo.set": { params: {
  path: string;
  script?: string | null;
  copy?: string[] | null;
  request_id: RequestId;
}; result: Accepted };
  "folder.clone": { params: {
  url: string;
  path?: string;
  /** The node id of the machine to clone on, path being on it and the default under its own Handline folder. Left out, blank or this machine's: this machine. Another machine offline is refused (gate state). */
  machine?: string;
  request_id: RequestId;
}; result: Accepted & {
    /** The folder the repository is in. */
    path: string;
  } };
  "worktrees.list": { params: {
  repo?: string;
  owner?: Who;
}; result: {
    worktrees: Worktree[];
    /** Why no row carries a pull request though a branch was asked about: gh is not installed or not logged in on the daemon's machine (reason gh_missing or gh_logged_out). null when gh can be used, or nothing was asked. Absent from a daemon that does not send it. */
    prs_unavailable?: PullUnavailable | null;
  } };
  "worktree.diff": { params: {
  path: string;
  file?: string;
  /** head (absent): against HEAD. base: against the merge-base with the base branch, so the branch's commits show too; no base ref answers as head. */
  against?: "head" | "base";
}; result: {
    path: string;
    file: string | null;
    /** Unified diff. */
    diff: string;
    truncated: boolean;
    /** What the diff was taken against: base falls back to head when the repo has no base ref. */
    against: "head" | "base";
    /** The ref `base` measured against, e.g. origin/main; null when against is head. */
    base_ref: string | null;
    /** Every file the diff covers, in its order, with git's numstat counts for the same comparison (an untracked file's lines all added); it lists a file the size cap cut from `diff` too. */
    files: {
      /** The path after the change. */
      path: string;
      added: number;
      deleted: number;
      /** A binary file: it counts no lines. */
      binary: boolean;
    }[];
  } };
  "desks.list": { params: {
  repo?: string;
}; result: {
    desks: {
      path: string;
      /** desk-<n>, or an older folder's own name */
      name: string;
      repo: string;
      /** the agent working in it now; empty when free */
      holder: AgentRef;
      last_agent: AgentRef;
      /** unix seconds */
      last_used: number;
      /** an agent, 'founder', 'removing' while the prune deletes it, or empty: nobody else takes a pinned desk */
      pinned_to: string;
      /** what its files take, as last measured (hourly); null before the first */
      size_bytes: number | null;
      /** the task its holder works on; null when free or none */
      task: number | null;
    }[];
  } };
  "desk.pin": { params: {
  /** the desk's path or name (desk-3) */
  desk: string;
  to?: Who;
  request_id: RequestId;
}; result: Accepted };
  "files.list": { params: {
  agent: Who;
  /** Matched case-insensitively as a subsequence of the path: its letters appear in the path in order, not necessarily side by side. Absent, null or empty lists every file. Anything else that is not a string is bad_request (field query). */
  query?: string;
  /** The most files returned; absent or null is 50. Outside 1..200, or not an integer: bad_request (field limit). */
  limit?: number;
}; result: {
    /** With no query, every file in byte order of path. With one, the matches best first: a match inside the file's name (the part after the last `/`) comes first, then one elsewhere in the path, then a subsequence that is not side by side; within each, the shorter path first, then byte order. */
    files: {
      /** Relative to the worktree, with `/` between parts. */
      path: string;
      /** The file's size in bytes. */
      size: number;
    }[];
    /** More files matched than limit let through. */
    more: boolean;
  } };
  "file.read": { params: {
  /** The agent whose worktree a relative path is in; an absolute or ~/ path needs none. A relative path without it is bad_request, field agent. */
  agent?: Who;
  /** Relative to the agent's worktree, or an absolute or ~/ path, with `/` between parts. No .., no empty or . part, no backslash: bad_request (field path) otherwise. The path opens only inside a workspace's folders (its folder, the folders added to it and its worktrees) or the Handline home, judged on its real location after links, and no part of it inside that folder may be a symlink; elsewhere it is refused, gate denied ("outside the workspace folders"). A file that holds a login, key or env values (.credentials.json, .claude.json, auth.json, .env*, *.pem, *.key, *.p12, id_rsa*, id_ed25519*, .npmrc, .netrc, or anything under a .ssh, .aws, .gnupg, .kube or .docker folder) is refused, gate denied ("holds a login or key"). */
  path: string;
}; result: {
    /** UTF-8 text; the first 1 MiB when the file is longer (truncated). */
    text: string;
    /** The file's size in bytes. */
    size: number;
    /** The file is over 1 MiB and text is its first 1 MiB. Do not write it back. */
    truncated: boolean;
    mtime: Timestamp;
    /** SHA-256 of the whole file, hex: file.write takes it back. */
    etag: string;
  } };
  "file.write": { params: {
  /** The agent whose worktree a relative path is in; an absolute or ~/ path needs none. A relative path without it is bad_request, field agent. */
  agent?: Who;
  /** Relative to the agent's worktree, or an absolute or ~/ path, with `/` between parts. No .., no empty or . part, no backslash: bad_request (field path) otherwise. The path opens only inside a workspace's folders (its folder, the folders added to it and its worktrees) or the Handline home, judged on its real location after links, and no part of it inside that folder may be a symlink; elsewhere it is refused, gate denied ("outside the workspace folders"). A file that holds a login, key or env values (.credentials.json, .claude.json, auth.json, .env*, *.pem, *.key, *.p12, id_rsa*, id_ed25519*, .npmrc, .netrc, or anything under a .ssh, .aws, .gnupg, .kube or .docker folder) is refused, gate denied ("holds a login or key"). */
  path: string;
  /** The whole new content: UTF-8 text without NUL, at most 1 MiB; for a .json file, valid JSON. */
  text: string;
  /** The etag file.read gave; empty to create a file that must not exist (its folder must). */
  etag: string;
  request_id: RequestId;
}; result: {
    size: number;
    mtime: Timestamp;
    /** The new file's etag. */
    etag: string;
  } };
  "file.get": { params: {
  /** The agent whose worktree a relative path is in; an absolute or ~/ path needs none. A relative path without it is bad_request, field agent. */
  agent?: Who;
  /** As file.read's path. A path inside the daemon's attachment store is that attachment, read through the store by its id (a folder's file by its path inside it), as attachment.get reads it. */
  path: string;
  /** Where to read from. Default 0; past the end is bad_request, field offset. */
  offset?: number;
  /** For an attachment's image: its small copy, as attachment.get's thumb. Ignored for any other file. Default false. */
  thumb?: boolean;
}; result: {
    /** The type the file's first bytes say (a video's by its ending when they do not), or the attachment's. */
    mime: string;
    /** The size of the whole file. */
    bytes: number;
    offset: number;
    /** At most 512 KiB of file; the rest is another call at offset + the length read. */
    data: string;
    /** True when this reply reaches the end. */
    done: boolean;
  } };
  "doc.open": { params: {
  agent: Who;
  /** As file.write's path, and a .md file: bad_request (field path) otherwise. */
  path: string;
}; result: {
    /** The id of this loaded copy. The daemon loads the file again (a new id, versions from 0) after the last connection closed it. */
    doc: string;
    /** How many updates the doc has taken since it was loaded. */
    version: number;
    /** The document at that version. */
    text: string;
  } };
  "doc.push": { params: {
  agent: Who;
  /** As file.write's path, and a .md file: bad_request (field path) otherwise. */
  path: string;
  /** The doc id doc.open gave. */
  doc: string;
  /** The version the updates were made on: must be the doc's current one. */
  version: number;
  updates: {
    client: string;
    changes: ChangeSet;
  }[];
  request_id: RequestId;
}; result: {
    /** The doc's version after the updates. */
    version: number;
  } };
  "doc.pull": { params: {
  agent: Who;
  /** As file.write's path, and a .md file: bad_request (field path) otherwise. */
  path: string;
  /** The doc id doc.open gave. */
  doc: string;
  /** The version the caller has. */
  version: number;
}; result: {
    version: number;
    updates: DocUpdate[];
  } };
  "doc.close": { params: {
  agent: Who;
  /** As file.write's path, and a .md file: bad_request (field path) otherwise. */
  path: string;
}; result: { [key: string]: unknown } };
}

export const REPOS_METHODS: { [K in keyof ReposMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "repos.list": { role: "member", callers: null, write: false, since: 1 },
  "repos.recent": { role: "member", callers: null, write: false, since: 1 },
  "repo.facts": { role: "member", callers: null, write: false, since: 1 },
  "repo.set": { role: "owner", callers: null, write: true, since: 1 },
  "folder.clone": { role: "owner", callers: null, write: true, since: 1 },
  "worktrees.list": { role: "member", callers: null, write: false, since: 1 },
  "worktree.diff": { role: "member", callers: null, write: false, since: 1 },
  "desks.list": { role: "agent", callers: null, write: false, since: 1 },
  "desk.pin": { role: "owner", callers: null, write: true, since: 1 },
  "files.list": { role: "member", callers: null, write: false, since: 1 },
  "file.read": { role: "owner", callers: null, write: false, since: 1 },
  "file.write": { role: "owner", callers: null, write: true, since: 1 },
  "file.get": { role: "owner", callers: null, write: false, since: 1 },
  "doc.open": { role: "owner", callers: null, write: false, since: 1 },
  "doc.push": { role: "owner", callers: null, write: true, since: 1 },
  "doc.pull": { role: "owner", callers: null, write: false, since: 1 },
  "doc.close": { role: "owner", callers: null, write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const REPOS_APP_CACHE: { [K in "repos.list" | "repos.recent" | "repo.facts" | "worktrees.list" | "worktree.diff" | "desks.list" | "files.list" | "file.read" | "file.get" | "doc.open" | "doc.pull" | "doc.close"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "repos.list": {"resource": "repos", "feed": null},
  "repos.recent": {"resource": "recent_repos", "feed": null},
  "repo.facts": {"resource": "repo_facts", "feed": null},
  "worktrees.list": {"resource": "worktrees", "feed": null},
  "worktree.diff": {"resource": "worktree-diff", "feed": null},
  "desks.list": false,
  "files.list": {"resource": "files", "feed": null},
  "file.read": {"resource": "file", "feed": null},
  "file.get": false,
  "doc.open": false,
  "doc.pull": false,
  "doc.close": false,
};

/** x-app-write of each write (x-app in core.json). */
export const REPOS_APP_WRITES: { [K in "repo.set" | "folder.clone" | "desk.pin" | "file.write" | "doc.push"]: { kind: WriteKind; label: string } | false } = {
  "repo.set": {"kind": "decided", "label": "save project setup"},
  "folder.clone": {"kind": "decided", "label": "clone"},
  "desk.pin": {"kind": "authored", "label": "pin a desk"},
  "file.write": {"kind": "decided", "label": "save file"},
  "doc.push": {"kind": "uncached", "label": "edit"},
};
