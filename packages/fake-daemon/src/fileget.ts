// The fake daemon's file.get: a picture and a video by path, a chunk at a time, only inside the workspace folders and never a key file.
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { CHUNK } from '#src/attachments.ts';
import { BEFORE_JPG } from '#src/seedpictures.ts';
import { DEMO_MP4 } from '#src/seedvideo.ts';

/** The workspace folders, worktrees and Handline home paths open in. */
const FOLDERS = ['/work/handline', '/work/handline.worktrees.noindex', '~/.handline'];

/** The worktree a relative path is in, by agent. */
const WORKTREE: Record<string, string> = { 'handline.architect': '/work/handline' }; // local-ref-ok: the fake's own agent

/** The files file.get serves, by full path. */
const FILES = new Map<string, { mime: string; bytes: Buffer }>([
  ['/work/handline/docs/shot.jpg', { mime: 'image/jpeg', bytes: BEFORE_JPG }],
  ['/work/handline/docs/demo.mp4', { mime: 'video/mp4', bytes: DEMO_MP4 }],
]);

const KEY_DIRS = ['.ssh', '.aws', '.gnupg', '.kube', '.docker'];

/** Whether a path names a file that holds a login, a key or env values, as the daemon's rule says. */
const secret = (path: string): boolean => {
  const parts = path.toLowerCase().split('/');
  const name = parts.pop()!;
  const inKeyDir = parts.some((d) => KEY_DIRS.includes(d));
  const login = ['.credentials.json', '.claude.json', 'auth.json'].some((n) => name === n || name.startsWith(`${n}.`));
  const key = ['.npmrc', '.netrc'].includes(name) || ['.env', 'id_rsa', 'id_ed25519'].some((s) => name.startsWith(s));
  return inKeyDir || login || key || ['.pem', '.key', '.p12'].some((s) => name.endsWith(s));
};

export function fileGet(p: Record<string, unknown>): unknown {
  const { agent, path, offset = 0 } = p;
  if (
    typeof path !== 'string' ||
    !path ||
    /[\\\0]/.test(path) ||
    path.split('/').some((x, i) => (x === '' && i > 0) || x === '.' || x === '..')
  )
    throw invalidParams("path is a file's path", 'path');
  if (!Number.isInteger(offset) || (offset as number) < 0) throw invalidParams('offset is where the chunk starts in the file', 'offset');
  let full = path;
  if (!path.startsWith('/') && !path.startsWith('~/')) {
    if (typeof agent !== 'string' || !agent) throw invalidParams('agent is the agent whose worktree a relative path is in', 'agent');
    const wt = WORKTREE[agent];
    if (!wt) throw new Failure('not_found', `no worktree for ${agent}`, { what: 'agent' });
    full = `${wt}/${path}`;
  }
  if (secret(full)) throw refused({ gate: 'denied', reason: `${path} holds a login or key` });
  if (!FOLDERS.some((f) => full.startsWith(`${f}/`))) throw refused({ gate: 'denied', reason: `${path} is outside the workspace folders` });
  const file = FILES.get(full);
  if (!file) throw new Failure('not_found', `${path} is not there`, { what: 'file' });
  const at = offset as number;
  if (at > file.bytes.length) throw invalidParams('offset is within the file', 'offset');
  const data = file.bytes.subarray(at, at + CHUNK);
  return {
    mime: file.mime,
    bytes: file.bytes.length,
    offset: at,
    data: data.toString('base64'),
    done: at + data.length >= file.bytes.length,
  };
}
