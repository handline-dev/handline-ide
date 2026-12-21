// The images being attached to the next text, for any app: each is uploaded as soon as it is added, a failed one keeps its place with Retry, and
// the text waits while one is still going. The app brings the picture ready (picked, shrunk, a Blob and a preview address).
import type { Attachment } from '@handline/client';
import { why } from '#src/errors.ts';
import { keptState } from '#src/kept.ts';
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
  preview: string;
  /** 0..1 while sending. */
  progress: number;
  attachment?: Attachment;
  error?: string;
}

let nextKey = 1;

interface Held {
  drafts: ImageDraft[];
  live: Map<number, { aborted: boolean; src: ImageSource }>;
}
const useHeld = keptState<Held>(() => ({ drafts: [], live: new Map() }));

/** `agent`: the drafts are kept for that agent, so they are still there when the person returns to it; without it they go with the component.
 * `anyFile`: files of any type are taken too, not images alone (a non-image has an empty preview). `onRefused` is told why an add took
 * no more, once, as it happens: a refusal belongs to that add, so a later mount for the agent does not tell it again. */
export function useImageDrafts({
  agent,
  anyFile = false,
  onRefused,
}: { agent?: string; anyFile?: boolean; onRefused?: (why: string) => void } = {}) {
  const upload = useUploadImage();
  const held = useHeld(agent);
  const { drafts } = held.state;
  const live = held.get().live;
  const patch = (key: number, p: Partial<ImageDraft>) =>
    held.set((s) => ({ drafts: s.drafts.map((x) => (x.key === key ? { ...x, ...p } : x)) }));

  const start = (key: number) => {
    const l = live.get(key);
    if (!l) return;
    l.aborted = false;
    const { src } = l;
    patch(key, { progress: 0, error: undefined });
    upload({
      file: src.blob,
      name: src.name,
      mime: src.mime,
      onProgress: (sent, total) => patch(key, { progress: sent / total }),
      signal: l,
    }).then(
      (attachment) => {
        if (l.aborted) return;
        rememberAttachment(attachment);
        patch(key, { attachment, progress: 1 });
      },
      (e) => !l.aborted && patch(key, { error: why(e) }),
    );
  };

  /** Adds and starts each source; answers the keys of those taken, in order (a refused one ends the list). `besides`: what else the message
   * carries. `restored`: a draft kept from before, which comes back whole. */
  const add = (sources: ImageSource[], { besides = 0, restored = false } = {}): number[] => {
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
      live.set(key, { aborted: false, src });
      held.set((s) => ({ drafts: [...s.drafts, { key, name: src.name, preview: src.preview, progress: 0 }] }));
      start(key);
    }
    return keys;
  };
  const retry = (key: number) => start(key);
  const remove = (key: number) => {
    const l = live.get(key);
    if (!l) return;
    l.aborted = true;
    live.delete(key);
    const gone = held.get().drafts.find((x) => x.key === key)?.attachment;
    if (gone) forgetAttachment(gone.id);
    held.set((s) => ({ drafts: s.drafts.filter((x) => x.key !== key) }));
  };
  const clear = () => {
    for (const l of live.values()) l.aborted = true;
    live.clear();
    held.set({ drafts: [] });
  };
  /** Empties the box of its uploads, all of them up, with nothing dropped: `back` puts them in again before any added since. */
  const takeOut = () => {
    const { drafts: out } = held.get();
    const was = [...live];
    live.clear();
    held.set({ drafts: [] });
    return {
      sources: was.map(([key, l]) => ({ key, ...l.src })),
      back: () => {
        was.forEach(([key, l]) => live.set(key, l));
        held.set((s) => ({ drafts: [...out, ...s.drafts] }));
      },
    };
  };
  return {
    drafts,
    add,
    retry,
    remove,
    clear,
    takeOut,
    /** How many it holds at this moment, between renders too. */
    now: () => held.get().drafts.length,
    /** Uploaded in full: the ids to name in the text. */
    ids: drafts.flatMap((d) => d.attachment?.id ?? []),
    /** Still going, or failed: the text waits. */
    busy: drafts.some((d) => !d.attachment),
  };
}
