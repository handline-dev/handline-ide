// The images being attached to the next text, for any app: each is uploaded as soon as it is added, a failed one keeps its place with Retry, and
// the text waits while one is still going. The app brings the picture ready (picked, shrunk, a Blob and a preview address).
import type { Attachment } from '@handline/client';
import { why } from '#src/errors.ts';
import { keptState } from '#src/kept.ts';
import { keepAdded } from '#src/kept-files.ts';
import { useDraftOwnership } from '#src/attachment-drafts/ownership.ts';
import {
  MAX_PER_MESSAGE,
  atMost,
  forgetAttachment,
  rememberAttachment,
  useUploadImage,
  whyNotFile,
  whyNotImage,
} from '#src/attachments.ts';

export interface ImageSource {
  blob: Blob;
  name: string;
  mime: string;
  /** An address the app can draw the picture from while it uploads. */
  preview: string;
}

export interface ImageDraft {
  key: number;
  name: string;
  mime: string;
  size: number;
  preview: string;
  /** 0..1 while sending. */
  progress: number;
  attachment?: Attachment;
  error?: string;
}

let nextKey = 1;

interface Held {
  drafts: ImageDraft[];
  live: Map<number, { signal: { aborted: boolean }; src: ImageSource; entry?: Promise<string> }>;
}
const useHeld = keptState<Held>(() => ({ drafts: [], live: new Map() }));

/** `agent`: the drafts are kept for that agent, so they are still there when the person returns to it; without it they go with the component.
 * `anyFile`: files of any type are taken too, not images alone (a non-image has an empty preview). `onRefused` is told why an add took
 * no more, once, as it happens: a refusal belongs to that add, so a later mount for the agent does not tell it again. */
export function useImageDrafts({
  agent,
  box,
  anyFile = false,
  onRefused,
}: { agent?: string; box?: string; anyFile?: boolean; onRefused?: (why: string) => void } = {}) {
  const upload = useUploadImage();
  const ownership = useDraftOwnership(box);
  const held = useHeld(agent);
  const { drafts } = held.state;
  const live = held.get().live;
  const patch = (key: number, p: Partial<ImageDraft>) =>
    held.set((s) => ({ drafts: s.drafts.map((x) => (x.key === key ? { ...x, ...p } : x)) }));

  const start = async (key: number) => {
    const l = live.get(key);
    if (!l) return;
    l.signal.aborted = true;
    const signal = { aborted: false };
    l.signal = signal;
    const { src } = l;
    patch(key, { progress: 0, error: undefined });
    try {
      const entry = await l.entry;
      const draft = await ownership.begin(entry, signal);
      if (signal.aborted) return;
      const attachment = await upload({
        file: src.blob,
        name: src.name,
        mime: src.mime,
        onProgress: (sent, total) => !signal.aborted && patch(key, { progress: sent / total }),
        signal,
        draft,
      });
      if (signal.aborted) return;
      ownership.complete(entry, attachment.id);
      rememberAttachment(attachment);
      patch(key, { attachment, progress: 1 });
    } catch (error) {
      if (!signal.aborted) patch(key, { error: why(error) });
    }
  };

  /** Adds and starts each source; answers the keys of those taken, in order (a refused one ends the list). `besides`: what else the message
   * carries. `restored`: a draft kept from before, which comes back whole. */
  const add = (sources: (ImageSource & { entry?: string })[], { besides = 0, restored = false } = {}): number[] => {
    const keys: number[] = [];
    for (const src of sources) {
      const why = (anyFile ? whyNotFile : whyNotImage)({ type: src.mime, size: src.blob.size, name: src.name });
      if (why) {
        onRefused?.(why);
        return keys;
      }
      if (!restored && live.size + besides >= MAX_PER_MESSAGE) {
        onRefused?.(atMost(anyFile ? 'files' : 'images'));
        return keys;
      }
      const key = nextKey++;
      keys.push(key);
      const entry = src.entry
        ? Promise.resolve(src.entry)
        : box &&
          keepAdded(box, {
            kind: 'file',
            name: src.name,
            files: [{ path: src.name, file: src.blob instanceof File ? src.blob : new File([src.blob], src.name, { type: src.mime }) }],
          });
      live.set(key, { signal: { aborted: false }, src, entry: entry || undefined });
      held.set((s) => ({
        drafts: [...s.drafts, { key, name: src.name, mime: src.mime, size: src.blob.size, preview: src.preview, progress: 0 }],
      }));
      void start(key);
    }
    return keys;
  };
  const retry = (key: number) => void start(key);
  const remove = (key: number) => {
    const l = live.get(key);
    if (!l) return;
    l.signal.aborted = true;
    live.delete(key);
    const gone = held.get().drafts.find((x) => x.key === key)?.attachment;
    if (gone) forgetAttachment(gone.id);
    void l.entry?.then((entry) => ownership.remove(entry, gone?.id));
    held.set((s) => ({ drafts: s.drafts.filter((x) => x.key !== key) }));
  };
  /** Empties the box, retaining the entries for `back` until `gone` releases the sent files. */
  const takeOut = () => {
    const { drafts: out } = held.get();
    const was = new Map(live);
    live.clear();
    held.set({ drafts: [] });
    return {
      back: () => {
        was.forEach((l, key) => live.set(key, l));
        for (const d of out) if (d.attachment) rememberAttachment(d.attachment); // the text sent took their names
        held.set((s) => ({ drafts: [...out, ...s.drafts] }));
      },
      gone: () => {
        for (const draft of out) {
          const source = was.get(draft.key);
          if (!source) continue;
          source.signal.aborted = true;
          void source.entry?.then((entry) => ownership.release(entry, draft.attachment?.id));
        }
      },
    };
  };
  return {
    drafts,
    add,
    retry,
    remove,
    clear: () => takeOut().gone(),
    takeOut,
    /** How many it holds at this moment, between renders too. */
    now: () => held.get().drafts.length,
    /** Uploaded in full: the ids to name in the text. */
    ids: drafts.flatMap((d) => d.attachment?.id ?? []),
    /** Still going, or failed: the text waits. */
    busy: drafts.some((d) => !d.attachment),
  };
}
