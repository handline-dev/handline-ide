import { bytesText } from '@handline/app-core/shared';
import { folderFileId, useAttachmentUrl, useFolderFiles, useReadAttachment, type FileData } from '@handline/app-data';
import { File as FileIcon, FileArchive, FileAudio, FileCode, FileSpreadsheet, FileText, FileVideo, Folder, Play } from 'lucide-react';
import { createContext, useContext, useState } from 'react';
import { InCluster, useCluster } from '#src/connection/clusters.tsx';
import { blobOf } from '#src/ui/blob.ts';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import type { Marked } from '#src/chat/marked.tsx';
import { docOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { playVideo } from '#src/viewer/VideoPlayer.tsx';
import { ImageViewer, type Picture } from '#src/viewer/ImageViewer.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { SoundChip } from '#src/chat/SoundChip.tsx';

/** Where a picture marked up from a chat or a task goes: the box below, as a marked chip (chat/marked.tsx). */
export const MarkReply = createContext<{ marked: Marked; label: string } | null>(null);

/** One attachment: `mime` and `size` when the sender knows them; a reference in a text has neither, and the read answers them.
 * With a picture's own `width` and `height` its thumbnail takes its final room before the picture is read. */
export type Shown = {
  id: string;
  name: string;
  mime?: string;
  size?: number;
  width?: number;
  height?: number;
  video?: { id: string; name: string };
};

const kinds = {
  video: FileVideo,
  audio: FileAudio,
  archive: FileArchive,
  sheet: FileSpreadsheet,
  code: FileCode,
  text: FileText,
  other: FileIcon,
};

/** A file's kind, by its type or else its extension. */
function kindOf(name: string, mime?: string | null): keyof typeof kinds {
  const ext = name.split('.').pop()?.toLowerCase() ?? '';
  const t = mime ?? '';
  if (t.startsWith('video/')) return 'video';
  if (t.startsWith('audio/')) return 'audio';
  if (/zip|tar|gzip|compressed|7z|rar/.test(t) || ['zip', 'tar', 'gz', 'tgz', '7z', 'rar'].includes(ext)) return 'archive';
  if (/csv|spreadsheet|excel/.test(t) || ['csv', 'tsv', 'xls', 'xlsx', 'numbers'].includes(ext)) return 'sheet';
  if (
    /json|javascript|typescript|x-sh|xml|yaml/.test(t) ||
    ['json', 'js', 'ts', 'tsx', 'go', 'py', 'sh', 'yaml', 'yml', 'xml', 'html', 'css'].includes(ext)
  )
    return 'code';
  if (t.startsWith('text/') || t === 'application/pdf' || ['md', 'txt', 'pdf', 'doc', 'docx', 'rtf'].includes(ext)) return 'text';
  return 'other';
}

/** The icon for a file's kind. */
export function FileKindIcon({ name, mime, size = 20 }: { name: string; mime?: string | null; size?: number }) {
  const Icon = kinds[kindOf(name, mime)];
  return <Icon size={size} className="shrink-0 text-muted" />;
}

const FOLDER = 'inode/directory';
const isSound = (mime: string | null | undefined) => !!mime?.startsWith('audio/');
const isPicture = (mime: string | null | undefined) => !mime || mime.startsWith('image/');

/** Every place's attachments: a picture as a thumbnail (opens the viewer), a video as its poster, any other file as a chip that saves it; `small` halves thumbnails; `end` sits the rows flush right, under one's own message. */
export function MessageImages({ images, small = false, end = false }: { images: Shown[]; small?: boolean; end?: boolean }) {
  const [open, setOpen] = useState<string | null>(null);
  if (!images.length) return null;
  const pictures: Picture[] = images.filter((a) => !a.video && isPicture(a.mime)).map((a) => ({ id: a.id, name: a.name }));
  // Files and pictures in rows of their own: a short file chip beside a tall picture looks out of place.
  const files = images.filter((a) => !isPicture(a.mime));
  const shown = images.filter((a) => isPicture(a.mime));
  return (
    // Never wider than the column it sits in: in a right-aligned message a wider row would run out on the left, where it is cut.
    <div className={`flex max-w-full min-w-0 flex-col gap-2 ${end ? 'items-end' : ''}`}>
      <div className={`flex max-w-150 min-w-0 flex-col gap-2 ${end ? 'items-end' : ''}`}>
        {files.length > 0 && (
          <div className={`flex flex-wrap gap-2 ${end ? 'justify-end' : ''}`}>
            {files.map((a) =>
              a.mime === FOLDER ? (
                <FolderChip key={a.id} id={a.id} name={a.name} bytes={a.size} />
              ) : isSound(a.mime) ? (
                <SoundChip
                  key={a.id}
                  id={a.id}
                  name={a.name}
                  fallback={<FileChip id={a.id} name={a.name} mime={a.mime} bytes={a.size} />}
                />
              ) : (
                <FileChip key={a.id} id={a.id} name={a.name} mime={a.mime} bytes={a.size} />
              ),
            )}
          </div>
        )}
        {shown.length > 0 && (
          <div className={`flex flex-wrap gap-2 ${end ? 'justify-end' : ''}`}>
            {shown.map((a) => (
              <Thumb key={a.id} a={a} small={small} onOpen={() => (a.video ? playVideo(a.video.id, a.video.name) : setOpen(a.id))} />
            ))}
          </div>
        )}
      </div>
      <PicturesViewer pictures={pictures} open={open} onClose={() => setOpen(null)} />
    </div>
  );
}

/** The viewer on these pictures, at the one whose id is `open` (closed while none is); marks go to the box below, where there is one. */
export function PicturesViewer({ pictures, open, onClose }: { pictures: Picture[]; open: string | null; onClose: () => void }) {
  const reply = useContext(MarkReply);
  const start = open === null ? -1 : pictures.findIndex((p) => p.id === open);
  if (start < 0) return null;
  return (
    <ImageViewer
      pictures={pictures}
      start={start}
      onClose={onClose}
      onMarked={reply ? (marked) => reply.marked.add(marked) : undefined}
      doneLabel={reply?.label}
      from={reply?.marked.count}
    />
  );
}

/** What stands where a picture that cannot show would be. */
export const missingWord = ({ failed, removed, gone }: { failed?: boolean; removed?: boolean; gone?: boolean }) =>
  failed ? 'Did not load' : removed ? 'Deleted' : gone ? 'Not kept' : '';

/** Saves an attachment as a file in the browser's downloads. */
export const saveAttachment = (read: (id: string) => Promise<FileData>) => async (id: string, name: string) => {
  const file = await read(id).catch((e: unknown) => void toastFailed(`${name} did not save`, e));
  if (!file) return;
  const url = URL.createObjectURL(blobOf(file));
  Object.assign(document.createElement('a'), { href: url, download: name }).click();
  setTimeout(() => URL.revokeObjectURL(url), 60_000); // a browser may still be starting the download
};

const isMarkdown = (name: string, mime?: string | null) => mime === 'text/markdown' || /\.(md|markdown)$/i.test(name);

/** A file that is not a picture: an icon for its kind, its name, its extension and size. A click opens a Markdown file in a tab of
 * its own (tools/DocTab), plays a video in a window and saves any other. */
function FileChip({ id, name, mime, bytes }: { id: string; name: string; mime?: string | null; bytes?: number | null }) {
  const read = useReadAttachment();
  const ext = name.includes('.') ? name.split('.').pop()!.toUpperCase() : '';
  const md = isMarkdown(name, mime);
  const video = !!mime?.startsWith('video/');
  const open = useOpenable(md ? docOf(id, name) : null);
  const save = saveAttachment(read);
  return (
    <button
      type="button"
      {...(md ? open : { onClick: () => (video ? playVideo(id, name) : void save(id, name)) })}
      title={md ? `Open ${name}` : video ? `Play ${name}` : `Save ${name}`}
      className="flex h-16 max-w-60 items-center gap-2 overflow-hidden rounded-md border border-border px-3 text-left outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent"
    >
      <FileKindIcon name={name} mime={mime} />
      <span className="flex min-w-0 flex-col">
        <span className="truncate text-sm text-fg">{name}</span>
        <span className="text-xs text-muted">{[ext, bytes != null ? bytesText(bytes) : ''].filter(Boolean).join(' · ')}</span>
      </span>
    </button>
  );
}

/** A folder: its icon, name, how many files and their size. A click opens its files in a modal, as this message shows its own. */
function FolderChip({ id, name, bytes }: { id: string; name: string; bytes?: number }) {
  const files = useFolderFiles(id);
  const cluster = useCluster();
  const reply = useContext(MarkReply);
  const count = files ? `${files.length} ${files.length === 1 ? 'file' : 'files'}` : '';
  const shown: Shown[] = (files ?? []).map((f) => ({ id: folderFileId(id, f.path), name: f.path, mime: f.mime, size: f.size }));
  const open = () =>
    void openModal((close) => (
      <InCluster id={cluster}>
        <MarkReply.Provider value={reply}>
          <ModalFrame title={name} description={count} size="wide" onClose={() => close()}>
            <MessageImages images={shown} />
          </ModalFrame>
        </MarkReply.Provider>
      </InCluster>
    ));
  return (
    <button
      type="button"
      onClick={open}
      disabled={!files?.length}
      title={`Open ${name}`}
      className="flex h-16 max-w-60 items-center gap-2 overflow-hidden rounded-md border border-border px-3 text-left outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent"
    >
      <Folder size={20} className="shrink-0 text-muted" />
      <span className="flex min-w-0 flex-col">
        <span className="truncate text-sm text-fg">{name}</span>
        <span className="text-xs text-muted">{[count, bytes ? bytesText(bytes) : ''].filter(Boolean).join(' · ')}</span>
      </span>
    </button>
  );
}

function Thumb({ a, small, onOpen }: { a: Shown; small: boolean; onOpen: () => void }) {
  const { url, mime, size, failed, removed, gone } = useAttachmentUrl(a.id, { thumb: true });
  // A reference in a text names no type: one that reads back as another kind of file is drawn as a file.
  if (!a.video && !isPicture(mime)) return <FileChip id={a.id} name={a.name} mime={mime} bytes={size} />;
  const missing = !!(failed || removed || gone);
  // The picture's width at the height inside the border, as `w-auto` draws it once it is here.
  const wide = a.width && a.height ? Math.min(320, Math.max(80, ((small ? 78 : 158) * a.width) / a.height)) : undefined;
  const unsized = url || wide ? '' : small ? 'w-20' : 'w-40';
  return (
    <button
      type="button"
      onClick={onOpen}
      title={a.name}
      aria-busy={!url && !missing}
      style={{ width: wide && wide + 2 }}
      className={`relative max-w-full ${url || missing ? '' : 'animate-pulse'} ${unsized} ${small ? 'h-20' : 'h-40'} overflow-hidden rounded-lg border border-border bg-surface outline-none focus-visible:ring-2 focus-visible:ring-accent`}
    >
      {/* The picture's own shape at one height, its width kept between 80 and 320: a long one shows its top. In a column narrower
          than that the button clips it, from the right. */}
      {url ? (
        <img src={url} alt={a.name} style={{ width: wide }} className="h-full w-auto max-w-80 min-w-20 object-cover object-top" />
      ) : (
        <span className="grid size-full place-items-center text-xs text-muted">{missingWord({ failed, removed, gone })}</span>
      )}
      {a.video && (
        <span className="absolute inset-0 m-auto flex size-8 items-center justify-center rounded-full bg-fg/60 text-bg">
          <Play size={14} />
        </span>
      )}
    </button>
  );
}
