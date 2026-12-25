import { useStore } from '@handline/app-react';
import { useData } from '#src/data-context.ts';
import { dropKept, keptDraft, setKeptDraft, type DraftKey } from '#src/kept-files.ts';
import { newOperationId } from '#src/send-ops.ts';
import { discardDrafts } from '#src/attachment-drafts/discard.ts';

const uploaded = new Map<string, DraftKey>();
const byAttachment = (daemon: string, attachment: string) => JSON.stringify([daemon, attachment]);

export function takeUploadedDrafts(daemon: string, attachments: string[]): DraftKey[] {
  return attachments.flatMap((attachment) => {
    const index = byAttachment(daemon, attachment);
    const draft = uploaded.get(index);
    uploaded.delete(index);
    return draft ? [draft] : [];
  });
}

/** The entry outlives both the upload attempt and the component. Each attempt has its own daemon key. */
export function useDraftOwnership(box?: string) {
  const store = useStore();
  const { daemon } = useData();
  const discard = (draft: DraftKey) => discardDrafts({ store, daemon, drafts: [draft] });
  return {
    begin: async (entry: string | undefined, signal: { aborted: boolean }): Promise<string | undefined> => {
      if (!box || !entry || signal.aborted) return;
      const prior = keptDraft(box, entry);
      if (prior) await discardDrafts({ store, daemon, drafts: [prior], waitForDaemon: true });
      if (signal.aborted) return;
      const draft =
        store.me && store.can('attachment.discard') ? { daemon, person: store.me, key: newOperationId().padEnd(16, '0') } : undefined;
      setKeptDraft(box, entry, draft);
      if (draft && keptDraft(box, entry)?.key !== draft.key) throw new Error('Could not save the attachment draft');
      return draft?.key;
    },
    failed: async (entry: string, attempt: string) => {
      if (!box) return;
      const draft = keptDraft(box, entry);
      if (draft?.key === attempt) await discard(draft);
    },
    complete: (entry: string | undefined, attachment: string) => {
      const draft = box && entry ? keptDraft(box, entry) : undefined;
      if (draft) uploaded.set(byAttachment(daemon, attachment), draft);
    },
    remove: async (entry: string, attachment?: string) => {
      if (!box) return;
      const draft = keptDraft(box, entry);
      if (draft) await discard(draft);
      if (attachment) uploaded.delete(byAttachment(daemon, attachment));
      await dropKept(box, entry);
    },
    release: (entry: string, attachment?: string) => {
      if (attachment) uploaded.delete(byAttachment(daemon, attachment));
      if (box) void dropKept(box, entry);
    },
  };
}
