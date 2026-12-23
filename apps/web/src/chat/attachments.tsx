// What a message carries besides its text: files go up as added (attachment.put; 10 MB each, 20 a message), kept per browser until sent
// so a reload brings them back (app-data's kept-files.ts). A folder is one attachment; a daemon without folders holds it as a chip and `sendable`
// stays false meanwhile, so nothing is dropped unseen.
import { bytesText } from '@handline/app-core/shared';
import {
  atMost,
  keepAdded,
  keptState,
  MAX_PER_MESSAGE,
  rememberAttachment,
  takeKept,
  uploadFolder,
  useData,
  useDraftOwnership,
  useImageDrafts,
  useServes,
  useWrite,
  type Dropped,
  type ImageDraft,
} from '@handline/app-data';
import { FileKindIcon } from '#src/chat/MessageImages.tsx';
import { Folder, RotateCw, X } from 'lucide-react';
import { useEffect, type ReactNode } from 'react';
import { askFocus } from '#src/chat/focusAsked.ts';
import { useMarked } from '#src/chat/marked.tsx';
import { spaceOf, useCluster } from '#src/connection/clusters.tsx';
import { toast } from '#src/ui/toast.tsx';

const IMAGE = /^image\/(png|jpeg|gif|webp)$/;

/** A folder with the message: going up (`progress` of its bytes), up (`id`), failed (`error`), or held back and why. */
export type FolderDraft = Dropped & {
  key: number;
  entry: Promise<string>;
  state: 'uploading' | 'up' | 'failed' | 'unsupported';
  progress: number;
  id?: string;
  error?: string;
};

let nextKey = 1;
const restored = new Set<string>();
const useHeld = keptState(() => ({ folders: [] as FolderDraft[], live: new Map<number, { aborted: boolean }>() }));

/** Says that a message carries too many files. */
export const tellTooMany = () => toast(atMost('files'), { tone: 'warning' });

/** An agent's attachments for its next message, kept while the founder looks elsewhere. */
export function useAttachments(agent: string) {
  // Old keys remain with the home board. A joined board only reads its own drafts.
  const cluster = useCluster();
  const box = spaceOf(cluster, agent);
  const { daemon } = useData();
  const uploads = useImageDrafts({ agent, box, anyFile: true, onRefused: (why) => toast(why, { tone: 'warning' }) });
  const ownership = useDraftOwnership(box);
  const marked = useMarked(agent);
  const held = useHeld(agent);
  const { folders, live } = held.state;
  const takes = useServes('attachment.folder').served;
  const put = useWrite('attachment.put');
  const open = useWrite('attachment.folder');
  const drop = useWrite('attachment.remove');
  const patch = (key: number, p: Partial<FolderDraft>) =>
    held.set((s) => ({ folders: s.folders.map((f) => (f.key === key ? { ...f, ...p } : f)) }));
  const send = async (d: FolderDraft) => {
    const signal = { aborted: false };
    live.set(d.key, signal);
    patch(d.key, { state: 'uploading', progress: 0, error: undefined });
    const call = (m: string, p: unknown) =>
      (m === 'attachment.folder' ? open : m === 'attachment.remove' ? drop : put).mutateAsync(p as never);
    const files = d.files.map((f) => ({ path: f.path, file: f.file, mime: (f.file.type || 'application/octet-stream') as never }));
    let entry: string | undefined;
    let draft: string | undefined;
    try {
      entry = await d.entry;
      draft = await ownership.begin(entry, signal);
      const attachment = await uploadFolder({
        call,
        name: d.name,
        files,
        draft,
        signal,
        onProgress: (sent, total) => !signal.aborted && patch(d.key, { progress: total ? sent / total : 1 }),
      });
      if (signal.aborted) return;
      ownership.complete(entry, attachment.id);
      rememberAttachment(attachment);
      patch(d.key, { state: 'up', id: attachment.id });
    } catch (cause) {
      if (signal.aborted) return;
      if (entry && draft) void ownership.failed(entry, draft);
      const error = cause instanceof Error ? cause.message : String(cause);
      toast(`${d.name} did not upload: ${error}`, { tone: 'warning' });
      patch(d.key, { state: 'failed', error });
    } finally {
      if (live.get(d.key) === signal) live.delete(d.key);
    }
  };
  // One total for the message: files, folders and marked pictures. What fits is taken, and one toast says the rest is not.
  const take = (dropped: (Dropped & { entry?: string })[], { restored: whole = false } = {}) => {
    const besides = held.get().folders.length + marked.now();
    const singles = dropped.filter((d) => d.kind === 'file');
    const files = singles.flatMap((d) => d.files.map(({ file }) => ({ file, entry: d.entry })));
    const keys = uploads.add(
      files.map(({ file, entry }) => ({
        blob: file,
        name: file.name,
        mime: file.type || 'application/octet-stream',
        // Only an image has a picture to show while it goes up.
        preview: IMAGE.test(file.type) ? URL.createObjectURL(file) : '',
        entry,
      })),
      { besides, restored: whole },
    );
    const droppedFolders = dropped.filter((d) => d.kind === 'folder');
    const room = whole ? droppedFolders.length : Math.max(0, MAX_PER_MESSAGE - besides - uploads.now());
    // A refused file has told already.
    if (droppedFolders.length > room && keys.length === files.length) tellTooMany();
    const more = droppedFolders.slice(0, room).map((d): FolderDraft => ({
      ...d,
      entry: d.entry ? Promise.resolve(d.entry) : keepAdded(box, d),
      key: nextKey++,
      state: takes ? 'uploading' : 'unsupported',
      progress: 0,
    }));
    if (!more.length) return;
    held.set((s) => ({ folders: [...s.folders, ...more] }));
    if (takes) more.forEach((folder) => void send(folder));
  };
  const releaseFolders = (sent: FolderDraft[]) => {
    for (const folder of sent) void folder.entry.then((entry) => ownership.release(entry, folder.id));
  };
  // What a reload left behind comes back once per page, and goes up again.
  useEffect(() => {
    if (restored.has(box)) return;
    restored.add(box);
    void takeKept(box, daemon).then((back) => {
      for (const item of back) if (!item.files.length) void ownership.remove(item.entry);
      take(
        back.filter((item) => item.files.length),
        { restored: true },
      );
    });
    // take reads this render's hooks; it runs once per box
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [box, daemon]);
  return {
    uploads: uploads.drafts,
    folders,
    /** Pictures marked up, kept as their marks until the message goes (marked.tsx). */
    marked,
    /** Adds what a person attached; the message box, the one in `near` when a chat is open twice, takes the cursor, so Enter sends. */
    add: (dropped: Dropped[], near?: Element | null) => {
      take(dropped);
      askFocus(agent, near);
    },
    remove: uploads.remove,
    retry: uploads.retry,
    retryFolder: (key: number) => {
      const d = folders.find((f) => f.key === key);
      if (d) void send(d);
    },
    removeFolder: (key: number) => {
      const signal = live.get(key);
      if (signal) signal.aborted = true;
      const folder = held.get().folders.find((candidate) => candidate.key === key);
      if (folder) void folder.entry.then((entry) => ownership.remove(entry, folder.id));
      held.set((s) => ({ folders: s.folders.filter((f) => f.key !== key) }));
    },
    clear: () => {
      for (const signal of live.values()) signal.aborted = true;
      releaseFolders(held.get().folders);
      uploads.clear();
      marked.clear();
      held.set({ folders: [] });
    },
    /** Empties the box for an answer that can still be taken back: `back` puts everything in again, `gone` once it went. */
    takeOut: () => {
      const files = uploads.takeOut();
      const pictures = marked.takeOut();
      const { folders: out } = held.get();
      held.set({ folders: [] });
      return {
        back: () => {
          files.back();
          pictures.back();
          held.set((s) => ({ folders: [...out, ...s.folders] }));
        },
        gone: () => {
          files.gone();
          pictures.gone();
          releaseFolders(out);
        },
      };
    },
    /** Uploaded in full: the ids to name in the text. */
    ids: [...uploads.ids, ...folders.flatMap((f) => (f.id ? [f.id] : []))],
    /** More than one message carries: a restored draft or a marked picture can make it so. */
    over: uploads.drafts.length + folders.length + marked.list.length > MAX_PER_MESSAGE,
    /** Every file and folder is up and nothing is held back. */
    sendable: !uploads.busy && folders.every((f) => f.state === 'up'),
  };
}

export type Attachments = ReturnType<typeof useAttachments>;

/** A file on its way with the message: an image as its picture (a click opens it to look or mark up), another file as its name; faded until it is up, with remove
 * and, after a failure, retry. */
export function UploadChip({
  draft,
  onOpen,
  onRemove,
  onRetry,
}: {
  draft: ImageDraft;
  onOpen?: () => void;
  onRemove: () => void;
  onRetry: () => void;
}) {
  const up = Boolean(draft.attachment);
  const bar = !up && !draft.error && (
    <div className="absolute inset-x-0 bottom-0 h-1 bg-border">
      <div className="h-full bg-accent transition-all" style={{ width: `${draft.progress * 100}%` }} />
    </div>
  );
  const retry = draft.error && (
    <button type="button" aria-label="Retry" onClick={onRetry} className="absolute inset-0 grid place-items-center text-danger">
      <RotateCw size={16} />
    </button>
  );
  if (draft.preview)
    return (
      <div className="group relative size-16 overflow-hidden rounded-md border border-border" title={draft.error ?? draft.name}>
        <button type="button" aria-label={`Open ${draft.name}`} onClick={onOpen} className="size-full outline-none">
          <img src={draft.preview} alt={draft.name} className={`size-full object-cover ${up ? '' : 'opacity-50'}`} />
        </button>
        {bar}
        {retry}
        <Remove onClick={onRemove} />
      </div>
    );
  return (
    <Card icon={<FileKindIcon name={draft.name} />} name={draft.name} title={draft.error ?? draft.name} faded={!up}>
      <span className="truncate text-xs text-muted">{draft.error ?? (up ? bytesText(draft.attachment!.bytes) : 'Uploading')}</span>
      {bar}
      {retry}
      <Remove onClick={onRemove} />
    </Card>
  );
}

const why = { unsupported: 'Folders are not taken yet', failed: 'Did not upload' };

/** A folder with the message: its name, its file count and size; faded with a bar while it goes up, and why when it failed or is held. */
export function FolderChip({ draft, onRemove, onRetry }: { draft: FolderDraft; onRemove: () => void; onRetry: () => void }) {
  const bytes = draft.files.reduce((n, f) => n + f.file.size, 0);
  const facts = `${draft.files.length} files, ${bytesText(bytes)}`;
  return (
    <Card icon={<Folder size={20} />} name={draft.name} title={draft.error ?? draft.name} faded={draft.state !== 'up'}>
      {draft.state === 'up' || draft.state === 'uploading' ? (
        <span className="truncate text-xs text-muted">{facts}</span>
      ) : (
        <span className="truncate text-xs text-warning-text">{why[draft.state]}</span>
      )}
      {draft.state === 'uploading' && (
        <div className="absolute inset-x-0 bottom-0 h-1 bg-border">
          <div className="h-full bg-accent transition-all" style={{ width: `${draft.progress * 100}%` }} />
        </div>
      )}
      {draft.state === 'failed' && (
        <button type="button" aria-label="Retry" onClick={onRetry} className="absolute inset-0 grid place-items-center text-danger">
          <RotateCw size={16} />
        </button>
      )}
      <Remove onClick={onRemove} />
    </Card>
  );
}

function Card({
  icon,
  name,
  title,
  faded = false,
  children,
}: {
  icon: ReactNode;
  name: string;
  title: string;
  faded?: boolean;
  children: ReactNode;
}) {
  return (
    <div
      className="group relative flex h-16 max-w-60 items-center gap-2 overflow-hidden rounded-md border border-border px-3"
      title={title}
    >
      <span className={`text-muted ${faded ? 'opacity-50' : ''}`}>{icon}</span>
      <span className="flex min-w-0 flex-col">
        <span className="truncate text-sm text-fg">{name}</span>
        {children}
      </span>
    </div>
  );
}

function Remove({ onClick }: { onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label="Remove"
      onClick={onClick}
      className="absolute top-1 right-1 grid size-4 place-items-center rounded-full bg-fg text-bg opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
    >
      <X size={12} />
    </button>
  );
}
