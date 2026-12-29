// A kept file as a comment carries it (CommentFile), and how one, or an image part, reads once it is no longer kept.
import type { Attachment, CommentFile, ImagePart, TextPart } from '@handline/contract';

export function commentFileOf({ id, name, bytes, mime: type, width, height }: Attachment): CommentFile {
  const mime = type as CommentFile['mime'];
  if (mime.startsWith('video/')) return { id, kind: 'video', name, mime, bytes, poster: null };
  return { id, kind: kindOf(mime), name, mime, bytes, ...(width && { width, height }) };
}

export const kindOf = (mime: CommentFile['mime']): Exclude<CommentFile['kind'], 'video'> =>
  mime === 'text/markdown' ? 'markdown' : mime.startsWith('audio/') ? 'audio' : 'image';

export function marked<T extends ImagePart | CommentFile | TextPart>(x: T, removedIds: Set<string>, expiredIds: Set<string>): T {
  const id = 'image' in x ? x.image.id : 'id' in x ? x.id : undefined;
  if (id === undefined) return x;
  const removed = removedIds.has(id);
  if ('image' in x) return removed ? ({ image: { id }, caption: x.caption, gone: true, removed } as T) : x;
  if (!removed && !expiredIds.has(id)) return x;
  const { width: _w, height: _h, ...rest } = x as CommentFile;
  return { ...rest, gone: true, ...(removed && { removed }) } as T;
}
