// Chat of one agent on the data layer: its messages, the agent's steps and its own task changes, read together in whole parts
// (chat.page) and kept current by the chat feed; and send as a write whose row shows at once and, if refused, stays with its text and a Retry.
import { useEffect } from 'react';
import {
  infiniteQueryOptions,
  replaceEqualDeep,
  useInfiniteQuery,
  useQuery,
  useQueryClient,
  useSuspenseInfiniteQuery,
  type QueryClient,
  type UseInfiniteQueryResult,
} from '@tanstack/react-query';
import { toRefs, type Store } from '@handline/app-core/shared';
import { useStore } from '@handline/app-react';
import type { ChatMessage, Task, TranscriptItem, Working } from '@handline/client';
import { mapChat, NOT_WORKING, withTasks, type ChatPage, type ChatPages } from '#src/chat-events.ts';
import { edit } from '#src/cache.ts';
import { useOrLost } from '#src/lost.ts';
import { useData, useFeed, useServes } from '#src/data-context.ts';
import { qk } from '#src/reads.ts';
import { rememberAttachment } from '#src/attachments.ts';
import {
  discardingRows,
  failedTo,
  forgetRow,
  leaveMakeFrom,
  newOperationId,
  operationOf,
  transferDrafts,
  type Delivery,
  type SendTask,
} from '#src/send-ops.ts';
import { takeUploadedDrafts } from '#src/attachment-drafts/ownership.ts';
import { discardDrafts } from '#src/attachment-drafts/discard.ts';
import { useDirectory } from '#src/read.ts';
import { useWrite } from '#src/write.ts';

/** The parts in one page: the daemon's default. */
const PAGE = 8;

/** Keeps a line's object when a page is written again with the same line in it. React Query matches rows by position, and a line that
 * arrives shifts every row after it, so by position nothing would match and every row would draw again. */
function sharedLines(prev: unknown, next: unknown): ChatPages {
  const to = next as ChatPages;
  const was = (prev as ChatPages | undefined)?.pages ?? [];
  const keep = <R extends { id: number }>(rows: R[], before: Map<number, R>) =>
    rows.map((r) => (before.has(r.id) ? replaceEqualDeep(before.get(r.id), r) : r));
  const messages = new Map(was.flatMap((p) => p.messages).map((r) => [r.id, r]));
  const items = new Map(was.flatMap((p) => p.items).map((r) => [r.id, r]));
  return mapChat(to, (p) => ({ ...p, messages: keep(p.messages, messages), items: keep(p.items, items) }));
}

export interface Chat {
  /** off: the daemon does not serve chat; loading: nothing cached yet (draw a skeleton); error; ready. */
  status: 'off' | 'loading' | 'error' | 'ready';
  error: unknown;
  messages: ChatMessage[]; // oldest first
  items: TranscriptItem[]; // oldest first
  /** The tasks the lines name, as tasks.list gives them, kept current by task.changed. */
  tasks: Task[];
  /** When the oldest part read begins; null when the chat was read to its start. */
  from: string | null;
  working: Working;
  hasOlder: boolean;
  loadingOlder: boolean;
  /** Any read of it is out: an older page asked for meanwhile is not read. */
  reading: boolean;
  /** The last older page failed: the top asks no more until the chat is read again, so a refused read does not repeat at every render. */
  olderFailed: boolean;
  loadOlder: () => void;
  /** Reads it again (the error block's Retry). */
  refetch: () => void;
  /** Tells the data layer the person is reading up in the older messages (true) or is back at the newest (false), so a reconnect knows what to keep. */
  holdPlace: (held: boolean) => void;
}

/** Per cache, the agents whose chat a person is reading above the newest messages: a reconnect keeps those older pages. */
const heldPlace = new WeakMap<QueryClient, Set<string>>();
export const placesHeld = (qc: QueryClient): ReadonlySet<string> => heldPlace.get(qc) ?? new Set();

const byId = <T extends { id: number }>(rows: T[]): T[] => [...new Map(rows.map((x) => [x.id, x])).values()];

/** The paged read a chat is drawn from. */
function chatQuery(store: ReturnType<typeof useStore>, daemon: string, agent: string) {
  return infiniteQueryOptions({
    queryKey: qk.chatPage(daemon, agent),
    staleTime: Infinity,
    initialPageParam: undefined as string | undefined,
    structuralSharing: sharedLines,
    queryFn: async ({ pageParam }) => {
      const page = await store.client.call('chat.page', { agent, before: pageParam, limit: PAGE });
      return pageParam ? page : { ...page, messages: [...page.messages, ...failedTo(daemon, agent)] };
    },
    getNextPageParam: (last: ChatPage) => (last.more && last.before ? last.before : undefined),
  });
}

/** What both chat hooks share: the place a reader holds, and the feed that keeps the chat live. */
function useChatBase(agent: string) {
  const qc = useQueryClient();
  const holdPlace = (held: boolean) => {
    const set = heldPlace.get(qc) ?? heldPlace.set(qc, new Set()).get(qc)!;
    if (held) set.add(agent);
    else set.delete(agent);
  };
  useEffect(() => () => void heldPlace.get(qc)?.delete(agent), [qc, agent]);
  const page = useServes('chat.page');
  useFeed('chat', page.served);
  // The rows of the tasks its lines name follow task.changed.
  useFeed('tasks', page.served);
  return { holdPlace, served: page.served, on: page.served && page.open, store: useStore(), daemon: useData().daemon };
}

type Paged = Pick<
  UseInfiniteQueryResult<ChatPages>,
  | 'data'
  | 'isError'
  | 'isPending'
  | 'error'
  | 'hasNextPage'
  | 'isFetchingNextPage'
  | 'isFetchNextPageError'
  | 'refetch'
  | 'fetchNextPage'
  | 'isFetching'
>;

function chatOf({ q, served, holdPlace }: { q: Paged; served: boolean; holdPlace: (held: boolean) => void }): Chat {
  const pages = q.data?.pages ?? [];
  // Pages are newest first; each holds its lines oldest first.
  const older = [...pages].reverse();
  return {
    status: !served ? 'off' : q.isError ? 'error' : q.isPending ? 'loading' : 'ready',
    error: q.error,
    messages: byId(older.flatMap((p) => p.messages)).sort((a, b) => a.id - b.id),
    items: byId(older.flatMap((p) => p.items)).sort((a, b) => a.id - b.id),
    tasks: older.reduce<Task[]>((all, p) => withTasks(all, p.tasks), []),
    from: pages.at(-1)?.from ?? null,
    working: pages[0]?.working ?? NOT_WORKING,
    hasOlder: !!q.hasNextPage,
    loadingOlder: q.isFetchingNextPage,
    reading: q.isFetching,
    olderFailed: q.isFetchNextPageError,
    refetch: () => void q.refetch(),
    holdPlace,
    loadOlder: () => {
      if (!q.isFetchingNextPage && q.hasNextPage) void q.fetchNextPage({ cancelRefetch: false });
    },
  };
}

/** One agent's conversation, whole. */
export function useChat(agent: string): Chat {
  const { holdPlace, served, on, store, daemon } = useChatBase(agent);
  const read = useInfiniteQuery({ ...chatQuery(store, daemon, agent), enabled: on });
  const q = useOrLost(read, { wanted: served });
  return chatOf({ q, served, holdPlace });
}

/** useChat for a React Suspense boundary: it suspends until the first page is read. Older pages (loadOlder) and live lines never
 * suspend: they arrive as `loadingOlder` and events. Render it only where the chat is served and the daemon connected
 * (`useChatServed`); a failed read throws to the nearest error boundary. */
export function useChatSuspense(agent: string): Chat {
  const { holdPlace, served, store, daemon } = useChatBase(agent);
  const q = useSuspenseInfiniteQuery(chatQuery(store, daemon, agent));
  return chatOf({ q, served, holdPlace });
}

/** Whether a chat can be read now: the daemon serves it and is connected. */
export function useChatServed(): boolean {
  const { served, open } = useServes('chat.page');
  return served && open;
}

function discardChatOperation(row: number, store: Store, restore: () => void): void {
  const operation = operationOf(row);
  if (!operation) return;
  store.client.abandon?.(operation.op);
  if (!operation.attachmentDrafts?.length) return forgetRow(row);
  discardingRows.add(row);
  void discardDrafts({ store, daemon: operation.daemon, drafts: operation.attachmentDrafts }).then(
    () => {
      forgetRow(row);
      discardingRows.delete(row);
    },
    () => {
      discardingRows.delete(row);
      restore();
    },
  );
}

/** The ready-made verbs of a conversation. A refused send stays as a `failed` row: Retry sends its text again, Discard drops it. */
export function useChatActions(agent: string) {
  const qc = useQueryClient();
  const store = useStore();
  const { daemon } = useData();
  const send = useWrite('chat.send', agent);
  const dir = useDirectory();
  const sendNow = useWrite('chat.send_now', agent);
  const cancel = useWrite('chat.cancel', agent);
  const rows = (f: (m: ChatMessage) => boolean) => {
    edit<ChatPages>({
      qc,
      key: qk.chatPage(daemon, agent),
      fn: (d) => mapChat(d, (p) => ({ ...p, messages: p.messages.filter(f) })),
    });
  };
  const failed = (id: number) =>
    qc
      .getQueriesData<ChatPages>({ queryKey: qk.chatPage(daemon, agent) })
      .flatMap(([, d]) => d?.pages.flatMap((p) => p.messages) ?? [])
      .find((m) => m.id === id && m.state === 'failed');
  /** One operation id per message; a retry of a failed row sends the one its failure left it. */
  const post = ({
    to,
    body,
    parent,
    op = newOperationId(),
    delivery,
    attachments = [],
    parentItem,
    quote,
    task,
    makeFrom,
  }: {
    to: string;
    body: string;
    parent: number | null;
    op?: string;
    delivery?: Delivery;
    attachments?: string[];
    parentItem?: number;
    quote?: string;
    task?: SendTask;
    makeFrom?: unknown;
  }) => {
    leaveMakeFrom(op, makeFrom);
    transferDrafts(op, takeUploadedDrafts(daemon, attachments));
    send.mutate({
      agent: to,
      body: toRefs(dir, body),
      ...(parent != null ? { parent } : {}),
      ...(parentItem != null ? { parent_item: parentItem } : {}),
      ...(quote ? { quote } : {}),
      ...(attachments.length ? { attachments } : {}),
      ...(delivery ? { delivery } : {}),
      ...(task ? { task } : {}),
      request_id: op,
    });
  };
  return {
    /** `parent` replies to a message, `parent_item` to one of the agent's own replies; `to` is another agent's chat. */
    send: (
      body: string,
      opts?: {
        parent?: number;
        parent_item?: number;
        quote?: string;
        to?: string;
        delivery?: Delivery;
        attachments?: string[];
        /** The message opens a task for the agent: it is the brief, and `title` the task's name. */
        task?: SendTask;
        /** The files are still to be made: the message shows `attachments` at once and goes with what the app's maker makes from this. */
        makeFrom?: unknown;
      },
    ) =>
      post({
        to: opts?.to ?? agent,
        body,
        parent: opts?.parent ?? null,
        op: undefined,
        delivery: opts?.delivery,
        attachments: opts?.attachments,
        parentItem: opts?.parent_item,
        quote: opts?.quote,
        task: opts?.task,
        makeFrom: opts?.makeFrom,
      }),
    retry: (id: number) => {
      if (discardingRows.has(id)) return;
      const m = failed(id);
      if (!m) return;
      const was = operationOf(id);
      if (was) transferDrafts(was.op, was.attachmentDrafts ?? []);
      m.attachments?.forEach(rememberAttachment); // the new row shows them, and keeps them for another retry
      rows((x) => x.id !== id);
      post({
        to: m.to,
        body: m.body,
        parent: m.parent,
        op: was?.op,
        delivery: was?.delivery,
        attachments: m.attachments?.map((a) => a.id),
        parentItem: m.parent_item?.id,
        quote: m.quote,
        task: was?.task,
        makeFrom: was?.makeFrom,
      });
    },
    discard: (id: number) => {
      if (discardingRows.has(id)) return;
      rows((x) => x.id !== id);
      discardChatOperation(id, store, () => void qc.invalidateQueries({ queryKey: qk.chatPage(daemon, agent) }));
    },
    /** Writes a queued message to the agent now; its receipt goes to sent. */
    sendNow: (request: number) => sendNow.mutate({ request }),
    /** Takes the message back, delivered or not (a queued one of a structured agent leaves the conversation, with no confirm); one the agent already has needs `confirm`. Resolves when the daemon has done it, rejects when it refuses. */
    cancel: (request: number, confirm = false) => cancel.mutateAsync({ request, ...(confirm ? { confirm: true } : {}) }),
    sending: send.isPending,
  };
}

/** What a seat did for one task, from its hire to its leave (or to now): chat.transcript, kept current by the chat feed. */
export function useWorkTranscript(seat: string, task: number) {
  const { store, daemon, served } = useChatBase(seat);
  return useQuery({
    queryKey: qk.work(daemon, seat, task),
    queryFn: () => store.client.call('chat.transcript', { agent: seat, task, limit: WORK_LIMIT }),
    enabled: served,
    staleTime: Infinity,
  });
}
/** The newest this many items of one hire: the most a transcript page holds (the daemon's maxLimit). */
const WORK_LIMIT = 200;
