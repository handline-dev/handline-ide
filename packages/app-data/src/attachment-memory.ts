// Uploaded images remembered by id: apart from attachments.ts so the writes can read them without importing the hooks that write.
import type { Attachment } from '@handline/client';

const known = new Map<string, Attachment>();
/** An uploaded image remembered by id, so the row a send shows at once can draw it before the daemon's own arrives. */
export const rememberAttachment = (a: Attachment) => void known.set(a.id, a);
export const forgetAttachment = (id: string) => void known.delete(id);
/** Taken once, by the row a send shows: the daemon's own row carries the images from then on. */
export const knownAttachments = (ids: string[] = []): Attachment[] =>
  ids.flatMap((id) => {
    const a = known.get(id);
    known.delete(id);
    return a ?? [];
  });
