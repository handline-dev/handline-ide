import type { FileData } from '@handline/app-data/port';

/** A file as read, as the Blob a page saves, reads or draws. */
export const blobOf = ({ mime, parts }: FileData) => new Blob(parts as BlobPart[], { type: mime });
