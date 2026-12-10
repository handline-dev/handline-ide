// Chat of one agent on the data layer: the person's messages and the agent's transcript as paged queries, and send as a write whose
// row shows at once and, if refused, stays with its text and a Retry.
import { useEffect, useState } from 'react';
import {
  infiniteQueryOptions,
  replaceEqualDeep,
  useInfiniteQuery,
  usePrefetchInfiniteQuery,
  useQuery,
  useQueryClient,
  useSuspenseInfiniteQuery,
  type InfiniteData,
  type QueryClient,
  type UseInfiniteQueryResult,
} from '@tanstack/react-query';
import { toRefs } from '@handline/app-core/shared';
import { useStore } from '@handline/app-react';
import type { ChatMessage, TranscriptItem, Working } from '@handline/client';
import { mapPages, type Pages } from '#src/cache.ts';
import { isProvisional, NOT_WORKING, type MsgPage, type TrPage } from '#src/chat-events.ts';
import { useData, useFeed, useServes } from '#src/provider.ts';
import { qk } from '#src/reads.ts';
import { forgetRow, newOperationId, operationOf, type Delivery, type SendTask } from '#src/send-ops.ts';
import { useDirectory } from '#src/read.ts';
import { useWrite } from '#src/write.ts';

const PAGE = 30;
/** A transcript page: the daemon's most, so one read usually holds a whole turn. */
const TRANSCRIPT_PAGE = 200;

/** Keeps a row's object when a page is written again with the same row in it. React Query matches rows by position, and a message that
 * arrives shifts every row after it, so by position nothing would match and every row would draw again. */
const sharedRows =
  <P, R extends { id: number }>(rowsOf: (page: P) => R[], withRows: (page: P, rows: R[]) => P) =>
  (prev: unknown, next: unknown): Pages<P> => {
    const to = next as Pages<P>;
    const before = new Map(((prev as Pages<P> | undefined)?.pages ?? []).flatMap((p) => rowsOf(p)).map((r) => [r.id, r]));
    return mapPages(to, (page) =>
      withRows(
        page,
        rowsOf(page).map((r) => (before.has(r.id) ? replaceEqualDeep(before.get(r.id), r) : r)),
      ),
    );
  };

export interface Chat {
  /** off: the daemon does not serve chat; loading: nothing cached yet (draw a skeleton); error; ready. */
  status: 'off' | 'loading' | 'error' | 'ready';
  error: unknown;
  messages: ChatMessage[]; // oldest first
  items: TranscriptItem[]; // oldest first
  working: Working;
  hasOlder: boolean;
  /** The daemon has older messages / transcript lines than the oldest read: what `chatView` needs to draw only the stretch both have read. */
  moreMessages: boolean;
  moreItems: boolean;
  loadingOlder: boolean;
  /** The last older page failed: the top asks no more until the chat is read again, so a refused read does not repeat at every render. */
  olderFailed: boolean;
  loadOlder: () => void;
  /** Reads both again (the error block's Retry). */
  refetch: () => void;
  /** Tells the data layer the person is reading up in the older messages (true) or is back at the newest (false), so a reconnect knows what to keep. */
  holdPlace: (held: boolean) => void;
}

/** Per cache, the agents whose chat a person is reading above the newest messages: a reconnect keeps those older pages. */
const heldPlace = new WeakMap<QueryClient, Set<string>>();
export const placesHeld = (qc: QueryClient): ReadonlySet<string> => heldPlace.get(qc) ?? new Set();

const byId = <T extends { id: number }>(lists: T[][]): T[] => [...new Map(lists.flat().map((x) => [x.id, x])).values()];

/** The two paged reads a chat is drawn from: its messages and the agent's transcript. */
function chatQueries(store: ReturnType<typeof useStore>, daemon: string, agent: string) {
  return [
    infiniteQueryOptions({
      queryKey: qk.chatMessages(daemon, agent),
      staleTime: Infinity,
      initialPageParam: undefined as number | undefined,
      structuralSharing: sharedRows<MsgPage, ChatMessage>(
        (p) => p.messages,
        (p, messages) => ({ ...p, messages }),
      ),
      queryFn: ({ pageParam }) => store.client.call('chat.messages', { agent, before: pageParam, limit: PAGE }),
      getNextPageParam: (last: MsgPage) => {
        // A send not yet numbered (or failed) sits in the newest page with a negative id; the daemon's ids alone place the cursor.
        const ids = last.messages.filter((x) => !isProvisional(x)).map((x) => x.id);
        return last.more && ids.length ? Math.min(...ids) : undefined;
      },
    }),
    infiniteQueryOptions({
      queryKey: qk.transcript(daemon, agent),
      staleTime: Infinity,
      initialPageParam: undefined as number | undefined,
      structuralSharing: sharedRows<TrPage, TranscriptItem>(
        (p) => p.items,
        (p, items) => ({ ...p, items }),
      ),
      queryFn: ({ pageParam }) => store.client.call('chat.transcript', { agent, before: pageParam, limit: TRANSCRIPT_PAGE }),
      getNextPageParam: (last: TrPage) => (last.more && last.items.length ? last.items[0].id : undefined),
    }),
  ] as const;
}

type Paged<P> = Pick<
  UseInfiniteQueryResult<InfiniteData<P>>,
  'data' | 'isError' | 'isPending' | 'error' | 'hasNextPage' | 'isFetchingNextPage' | 'isFetchNextPageError' | 'refetch' | 'fetchNextPage'
>;

/** What both chat hooks share: the place a reader holds, and the feed that keeps the chat live. */
function useChatBase(agent: string) {
  const qc = useQueryClient();
  const holdPlace = (held: boolean) => {
    const set = heldPlace.get(qc) ?? heldPlace.set(qc, new Set()).get(qc)!;
    if (held) set.add(agent);
    else set.delete(agent);
  };
  useEffect(() => () => void heldPlace.get(qc)?.delete(agent), [qc, agent]);
  const m = useServes('chat.messages');
  const t = useServes('chat.transcript');
  const served = m.served && t.served;
  useFeed('chat', served);
  return { holdPlace, served, on: served && m.open, store: useStore(), daemon: useData().daemon };
}

/** The pages each read had when an older load began: until both reads have landed theirs, the chat draws these, so it grows once. */
type Shown = { m: number; t: number } | null;

function chatOf({
  msgs,
  tr,
  served,
  holdPlace,
  shown,
  began,
}: {
  msgs: Paged<MsgPage>;
  tr: Paged<TrPage>;
  served: boolean;
  holdPlace: (held: boolean) => void;
  shown: Shown;
  began: (s: Shown) => void;
}): Chat {
  const loadingOlder = msgs.isFetchingNextPage || tr.isFetchingNextPage;
  const held = loadingOlder ? shown : null;
  const mPages = (msgs.data?.pages ?? []).slice(0, held?.m);
  const tPages = (tr.data?.pages ?? []).slice(0, held?.t);
  const mCut = !!held && (msgs.data?.pages.length ?? 0) > held.m;
  const tCut = !!held && (tr.data?.pages.length ?? 0) > held.t;
  return {
    status: !served ? 'off' : msgs.isError || tr.isError ? 'error' : msgs.isPending || tr.isPending ? 'loading' : 'ready',
    error: msgs.error ?? tr.error,
    messages: byId(mPages.map((p) => p.messages)).sort((a, b) => a.id - b.id),
    items: byId([...tPages].reverse().map((p) => p.items)).sort((a, b) => a.id - b.id),
    working: tr.data?.pages[0]?.working ?? NOT_WORKING,
    hasOlder: !!msgs.hasNextPage || !!tr.hasNextPage || mCut || tCut,
    moreMessages: !!msgs.hasNextPage || mCut,
    moreItems: !!tr.hasNextPage || tCut,
    loadingOlder,
    olderFailed: msgs.isFetchNextPageError || tr.isFetchNextPageError,
    refetch: () => {
      void msgs.refetch();
      void tr.refetch();
    },
    holdPlace,
    loadOlder: () => {
      if (loadingOlder) return;
      began({ m: msgs.data?.pages.length ?? 0, t: tr.data?.pages.length ?? 0 });
      if (msgs.hasNextPage) void msgs.fetchNextPage({ cancelRefetch: false });
      if (tr.hasNextPage) void tr.fetchNextPage({ cancelRefetch: false });
    },
  };
}

/** One agent's conversation: the lines its chat lists, and its transcript. */
export function useChat(agent: string): Chat {
  const { holdPlace, served, on, store, daemon } = useChatBase(agent);
  const [mq, tq] = chatQueries(store, daemon, agent);
  const messages = useInfiniteQuery({ ...mq, enabled: on });
  const transcript = useInfiniteQuery({ ...tq, enabled: on });
  const [shown, began] = useState<Shown>(null);
  return chatOf({ msgs: messages, tr: transcript, served, holdPlace, shown, began });
}

/** useChat for a React Suspense boundary: it suspends until the first page of both the messages and the transcript is read, both asked at
 * once, so the chat appears whole. Older pages (loadOlder) and live lines never suspend: they arrive as `loadingOlder` and events. Render
 * it only where the chat is served and the daemon connected (`useChatServed`); a failed read throws to the nearest error boundary. */
export function useChatSuspense(agent: string): Chat {
  const { holdPlace, served, store, daemon } = useChatBase(agent);
  const [mq, tq] = chatQueries(store, daemon, agent);
  // Both reads start before either suspends, so the second does not wait for the first.
  usePrefetchInfiniteQuery(mq);
  usePrefetchInfiniteQuery(tq);
  const messages = useSuspenseInfiniteQuery(mq);
  const transcript = useSuspenseInfiniteQuery(tq);
  const [shown, began] = useState<Shown>(null);
  return chatOf({ msgs: messages, tr: transcript, served, holdPlace, shown, began });
}

/** Whether a chat can be read now: the daemon serves it and is connected. */
export function useChatServed(): boolean {
  const m = useServes('chat.messages');
  const t = useServes('chat.transcript');
  return m.served && t.served && m.open;
}

/** The ready-made verbs of a conversation. A refused send stays as a `failed` row: Retry sends its text again, Discard drops it. */
export function useChatActions(agent: string) {
  const qc = useQueryClient();
  const { daemon } = useData();
  const send = useWrite('chat.send', agent);
  const dir = useDirectory();
  const sendNow = useWrite('chat.send_now', agent);
  const cancel = useWrite('chat.cancel', agent);
  const rows = (f: (m: ChatMessage) => boolean) => {
    for (const [key] of qc.getQueriesData<Pages<MsgPage>>({ queryKey: qk.chatMessages(daemon, agent) }))
      qc.setQueryData<Pages<MsgPage>>(key, (d) => d && mapPages(d, (p) => ({ ...p, messages: p.messages.filter(f) })));
  };
  const failed = (id: number) =>
    qc
      .getQueriesData<Pages<MsgPage>>({ queryKey: qk.chatMessages(daemon, agent) })
      .flatMap(([, d]) => d?.pages.flatMap((p) => p.messages) ?? [])
      .find((m) => m.id === id && m.state === 'failed');
  /** One operation id per message; a retry of a failed row sends the row's own. */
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
  }) =>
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
      }),
    retry: (id: number) => {
      const m = failed(id);
      if (!m) return;
      const was = operationOf(id);
      rows((x) => x.id !== id);
      forgetRow(id);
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
      });
    },
    discard: (id: number) => {
      rows((x) => x.id !== id);
      forgetRow(id);
    },
    /** Writes a queued message to the agent now; its receipt goes to sent. */
    sendNow: (request: number) => sendNow.mutate({ request }),
    /** Takes the message back, delivered or not (a queued one of a structured agent leaves the conversation, with no confirm); one the agent already has needs `confirm`. Resolves when the daemon has done it, rejects when it refuses. */
    cancel: (request: number, confirm = false) => cancel.mutateAsync({ request, ...(confirm ? { confirm: true } : {}) }),
    sending: send.isPending,
  };
}

/** What a seat did for one task, from its hire to its leave (or to now): chat.transcript with task, kept current by the chat feed. */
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
