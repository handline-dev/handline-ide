// task.changes: a task's commits as its seed gives them, and the files of the one asked for or of them all, with the diff of the
// files asked for.
import type { Methods } from '@handline/contract';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { secretPath } from '#src/fileget.ts';

type Changes = Methods['task.changes']['result'];
type File = Changes['files'][number];

/** One seeded commit: its row in task.changes, and each file's counts and part of the diff. */
export type SeedCommit = Omit<Changes['commits'][number], 'files' | 'added' | 'deleted'> & {
  files: (File & { diff: string; newText?: string })[];
};

interface Tasks {
  find(id: unknown): { id: number; commits?: SeedCommit[] };
}

export function changesOf(p: Record<string, unknown>, tasks: Tasks): Changes {
  if (!Number.isInteger(p.task)) throw invalidParams('task is a task number', 'task');
  if (p.commit !== undefined && (typeof p.commit !== 'string' || !/^[0-9a-f]{4,64}$/.test(p.commit)))
    throw invalidParams("commit is a commit's hex id", 'commit');
  const asks = fileKeys(p.files);
  const t = tasks.find(p.task);
  const all = t.commits ?? [];
  const want = p.commit;
  const shown = want === undefined ? all : all.filter((c) => c.sha.startsWith(want));
  if (want !== undefined && shown.length !== 1)
    throw new Failure('not_found', `no commit ${want} of T${t.id}`, { what: 'commit', commit: want });
  // Each file once, in path order, its counts summed. As the live daemon does for commits that follow each other in one repo (the
  // seeds are one chain), a file changed in several keeps one section, the last commit's; else its parts in commit order.
  const chain = shown.every((c) => c.repo === shown[0].repo);
  const byPath = new Map<string, File & { diff: string; sections: Changes['sections'] }>();
  for (const c of shown)
    for (const f of c.files) {
      const have = byPath.get(`${f.repo}\0${f.path}`);
      const section = { repo: f.repo, path: f.path, commit: c.sha };
      if (have)
        Object.assign(have, {
          added: have.added + f.added,
          deleted: have.deleted + f.deleted,
          diff: chain ? f.diff : have.diff + f.diff,
          sections: [...have.sections, section],
        });
      else {
        const { newText: _, ...file } = f;
        byPath.set(`${f.repo}\0${f.path}`, { ...file, sections: [section] });
      }
    }
  const files = [...byPath.entries()].sort(([a], [b]) => (a < b ? -1 : 1)).map(([, f]) => f);
  return {
    task: t.id,
    commits: all.map(({ files: fs, ...c }) => ({
      ...c,
      files: fs.length,
      added: fs.reduce((n, f) => n + f.added, 0),
      deleted: fs.reduce((n, f) => n + f.deleted, 0),
    })),
    commit: want === undefined ? null : shown[0].sha,
    files: files.map(({ diff: _, sections: _sections, ...f }) => f),
    diff: files
      .filter((f) => asks.has(`${f.repo}\0${f.path}`))
      .map((f) => f.diff)
      .join(''),
    sections: files.filter((f) => asks.has(`${f.repo}\0${f.path}`)).flatMap((f) => f.sections),
    truncated: false,
    left_out: [],
  };
}

function fileKeys(files: unknown): Set<string> {
  if (files === undefined || files === null) return new Set();
  const ok = (f: unknown): f is { repo: string; path: string } =>
    typeof f === 'object' &&
    f !== null &&
    typeof (f as { repo?: unknown }).repo === 'string' &&
    typeof (f as { path?: unknown }).path === 'string';
  if (!Array.isArray(files) || !files.every(ok)) throw invalidParams('files is a list of {repo, path}', 'files');
  return new Set(files.map((f) => `${f.repo}\0${f.path}`));
}

export function fileOf(p: Record<string, unknown>, tasks: Tasks): Methods['task.file']['result'] {
  if (!Number.isInteger(p.task)) throw invalidParams('task is a task number', 'task');
  for (const key of ['repo', 'path', 'commit']) if (typeof p[key] !== 'string' || !p[key]) throw invalidParams(`${key} is a string`, key);
  if (secretPath(p.path as string)) throw refused({ gate: 'denied', reason: 'this file may contain credentials' });
  if (!/^(?:[0-9a-f]{40}|[0-9a-f]{64})$/.test(p.commit as string)) throw invalidParams('commit is a full hex id', 'commit');
  if (!Number.isSafeInteger(p.from) || (p.from as number) < 1) throw invalidParams('from is a positive line number', 'from');
  if (!Number.isSafeInteger(p.to) || (p.to as number) < (p.from as number) || (p.to as number) - (p.from as number) >= 2000)
    throw invalidParams('to is at least from and spans at most 2000 lines', 'to');
  const commit = (tasks.find(p.task).commits ?? []).find((entry) => entry.sha === p.commit && entry.repo === p.repo);
  const file = commit?.files.find((entry) => entry.path === p.path && !entry.binary && entry.newText !== undefined);
  if (file?.newText === undefined) throw new Failure('not_found', 'no seeded file for that task section');
  const all = file.newText.split('\n');
  if (all.at(-1) === '') all.pop();
  const from = p.from as number;
  const end = Math.min(p.to as number, all.length);
  const lines: string[] = [];
  let bytes = 0;
  const encoder = new TextEncoder();
  for (let line = from; line <= end; line++) {
    const size = encoder.encode(all[line - 1]).length;
    if (size > 512 * 1024) throw new Failure('bad_request', `line ${line} is too long to show`);
    if (bytes + size > 512 * 1024) break;
    lines.push(all[line - 1]);
    bytes += size;
  }
  return { lines, total: all.length, from, to: from <= all.length ? from + lines.length - 1 : all.length };
}
