import { findImageRefs } from '@handline/app-core/shared';
import type { Comment } from '@handline/client';

/** The pictures of a comment, once each: those in its words, then its files; a video's poster is the video's, not one of them. */
export function picturesOf(c: Pick<Comment, 'text' | 'files'> | undefined): string[] {
  if (!c) return [];
  const files = c.files ?? [];
  const posters = new Set(files.map((f) => f.poster));
  const own = files.filter((f) => f.kind === 'image' && !f.gone && !posters.has(f.id));
  return [...new Set([...findImageRefs(c.text).map((r) => r.id), ...own.map((f) => f.id)])];
}
