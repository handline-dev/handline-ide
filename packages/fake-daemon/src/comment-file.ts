// A kept file as a comment carries it (CommentFile).
import type { Attachment, CommentFile } from '@handline/contract';

export function commentFileOf({ id, name, bytes, mime: type, width, height }: Attachment): CommentFile {
  const mime = type as CommentFile['mime'];
  if (mime.startsWith('video/')) return { id, kind: 'video', name, mime, bytes, poster: null };
  return { id, kind: kindOf(mime), name, mime, bytes, ...(width && { width, height }) };
}

export const kindOf = (mime: CommentFile['mime']): Exclude<CommentFile['kind'], 'video'> =>
  mime === 'text/markdown' ? 'markdown' : mime.startsWith('audio/') ? 'audio' : 'image';
