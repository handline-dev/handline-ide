// The read hooks: `useRead` is the one place a read becomes a query, and every named hook is a line over it.
import { createContext, createElement, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { keepPreviousData, matchQuery, useInfiniteQuery, useQuery, useQueryClient, type UseQueryResult } from '@tanstack/react-query';
import { EMPTY_DIRECTORY, nameOf, ownerOf, type Directory } from '@handline/app-core/shared';
import { useMe, useStore } from '@handline/app-react';
import type { CallParams, InboxItem, Methods } from '@handline/client';
import { useOrLost } from '#src/lost.ts';
import { useData, useFeed, useServes } from '#src/data-context.ts';
import { keyOf, qk, reads, type ReadMethod, type ReadSpec } from '#src/reads.ts';
import { useReading } from '#src/reading.ts';
import { inWorkspaceOrder } from '#src/workspace-order.ts';

export const SNAPSHOT_STALE_MS = 30_000;

type Result<M extends ReadMethod> = Methods[M]['result'];
export type ReadResult<M extends ReadMethod> = UseQueryResult<Result<M>>;

/** A read as a query, run while the connection is open and the daemon lists the method; an event-fed read is never stale. With nothing
 * read yet and the connection lost it is a failed read. A changed filter shows loading; `keepRows` keeps the old rows where they stay
 * true (paging, a typed search). `refetchMs` reads it again on a clock; as a function of the last answer it can stop (false). */
export function useRead<M extends ReadMethod, T = Result<M>>(
  method: M,
  params: CallParams<M>,
  opts: {
    enabled?: boolean;
    keepRows?: boolean;
    refetchMs?: number | ((last: Result<M> | undefined) => number | false);
    /** A constant function: the view takes this part of the answer and draws again only when it changes. */
    select?: (answer: Result<M>) => T;
  } = {},
): UseQueryResult<T> {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes(method);
  const spec: ReadSpec = reads[method];
  useFeed(spec.feed, served);
  const again = opts.refetchMs;
  const wanted = opts.enabled ?? true;
  const q = useQuery({
    queryKey: keyOf(daemon, method, params),
    queryFn: () => store.client.call(method, params),
    enabled: served && open && wanted,
    staleTime: spec.feed ? Infinity : SNAPSHOT_STALE_MS,
    refetchInterval: typeof again === 'function' ? (q) => again(q.state.data) : again,
    placeholderData: opts.keepRows && !spec.id ? keepPreviousData : undefined,
    select: opts.select,
  });
  return useOrLost(q, { wanted: served && wanted });
}

/** The agents, without seats (hired_from: a temp beside an agent's own work), which show only under their agent's name. */
export function useAgents(): ReadResult<'agents.list'> {
  const q = useRead('agents.list', {});
  const all = q.data;
  const reading = useReading();
  // The chat being read shows no unread: its messages are read as they land.
  const data = useMemo(
    () =>
      all && {
        ...all,
        agents: all.agents
          .filter((a) => !a.hired_from)
          .map((a) => (a.key === reading && a.founder_unread ? { ...a, founder_unread: 0 } : a)),
      },
    [all, reading],
  );
  return { ...q, data } as ReadResult<'agents.list'>;
}

const DIRECTORY_LISTS = ['agents.list', 'people.list', 'workspaces.list', 'prefs.get'] as const;

const DirectoryContext = createContext<{ directory: Directory; ready: boolean; want: () => void } | null>(null);

/** What names are written from, so an agent's other news (its state, its unread) leaves the directory as it was. Seats too: nameOf
 *  writes a seat's key as its agent. */
const namesOf = ({ agents }: Result<'agents.list'>): Directory['agents'] =>
  agents.map(({ key, name, workspace, hired_from }) => ({ key, name, workspace, hired_from }));

/** The same of people: not who is here or how much waits on them. */
const peopleOf = ({ people }: Result<'people.list'>): Directory['people'] =>
  people.map(({ key, display_name, handle, removed }) => ({ key, display_name, handle, removed }));

const orderOf = (prefs: Result<'prefs.get'>) => prefs.nav.workspace_order;

/** Reads the directory once for every name drawn in `children`, from the first one drawn on. */
export function DirectoryScope({ children }: { children?: ReactNode }) {
  const [enabled, setEnabled] = useState(false);
  const agentsRead = useRead('agents.list', {}, { enabled, select: namesOf });
  const peopleRead = useRead('people.list', {}, { enabled, select: peopleOf });
  const workspacesRead = useRead('workspaces.list', {}, { enabled });
  const agents = agentsRead.data;
  const people = peopleRead.data;
  const workspaces = workspacesRead.data?.workspaces;
  // By what is held, not by the last read: a later one that failed leaves the names as they were.
  const ready = !!agents && !!people && !!workspaces;
  const order = useRead('prefs.get', {}, { enabled, select: orderOf }).data;
  const queries = useQueryClient();
  const { daemon } = useData();
  const me = useMe();
  const directory = useMemo(
    () => ({
      agents: agents ?? EMPTY_DIRECTORY.agents,
      people: people ?? EMPTY_DIRECTORY.people,
      workspaces: inWorkspaceOrder(workspaces ?? EMPTY_DIRECTORY.workspaces, order ?? []),
      me: me ?? undefined,
    }),
    [agents, people, workspaces, order, me],
  );
  const want = useCallback(() => {
    setEnabled(true);
    // A name drawn later reads a list that failed again, as each name did when it read the lists itself.
    const keys = DIRECTORY_LISTS.map((method) => keyOf(daemon, method, {}));
    void queries.refetchQueries({
      type: 'active',
      predicate: (q) => q.state.status === 'error' && keys.some((k) => matchQuery({ queryKey: k }, q)),
    });
  }, [queries, daemon]);
  const value = useMemo(() => ({ directory, ready, want }), [directory, ready, want]);
  return createElement(DirectoryContext.Provider, { value }, children);
}

/** The three lists every key is written out through (app-core names.ts); a list not read yet is empty, so its keys show as they are.
 *  The workspaces stand in the person's order, so a screen that lists them reads them here. */
export function useDirectory(): Directory {
  const scope = useContext(DirectoryContext);
  if (!scope) throw new Error('useDirectory needs a DataProvider above it');
  const { directory, want } = scope;
  useEffect(want, [want]);
  return directory;
}

/** Whether the three lists every key is written out through have been read: until then a screen shows a skeleton, never a raw key. */
export function useDirectoryReady(): boolean {
  const scope = useContext(DirectoryContext);
  if (!scope) throw new Error('useDirectoryReady needs a DataProvider above it');
  const { ready, want } = scope;
  useEffect(want, [want]);
  return ready;
}

/** nameOf over the directory: what a screen shows for a key; `here`, a workspace key, when the screen is that workspace's. */
export function useNameOf(here?: string): (key: string) => string {
  const d = useDirectory();
  return useCallback((key: string) => nameOf(d, key, here), [d, here]);
}

/** nameOf over the directory, numbered: what a tab shows for a key, a seat's agent with the seat's number; `here` as for useNameOf. */
export function useTagOf(here?: string): (key: string) => string {
  const d = useDirectory();
  return useCallback((key: string) => nameOf({ ...d, numbered: true }, key, here), [d, here]);
}

/** ownerOf over the directory: the agent a key stands for, a seat's being its agent's, so a seat draws as its agent everywhere. */
export function useOwnerOf(): (key: string) => string {
  const d = useDirectory();
  return useCallback((key: string) => ownerOf(d, key), [d]);
}

export const useAgentDetail = (agent: string) => useRead('agent.get', { agent });

/** What the new-agent form and a model menu offer; with `agent`, also the tools it may move to. */
export const useAgentOptions = (agent?: string) => useRead('agent.options', agent ? { agent } : {});
export const useStatus = () => useRead('daemon.status', {});
export const useAccounts = () => useRead('accounts.list', {});
export const useGithub = () => useRead('github.list', {});
/** The accounts with what `hl account list` adds (plan, windows, can it take work and why): a read of its own, fetched again every 30 s because the accounts topic does not carry those fields. */
export const useAccountUsage = () => useRead('accounts.list', { usage: true, roster: true }, { refetchMs: SNAPSHOT_STALE_MS });
export const useInbox = (filter: CallParams<'inbox.list'> = {}) => useRead('inbox.list', filter);
/** The unread items of the whole inbox: the bell, the tab title and the unread dot of the page all read the one cached list, so a mark drops them together. */
export function useUnread(): InboxItem[] {
  const items = useInbox().data?.items;
  return useMemo(() => (items ?? []).filter((i) => !i.read), [items]);
}
export const useTasks = (filter: CallParams<'tasks.list'> = {}, opts: { enabled?: boolean } = {}) => useRead('tasks.list', filter, opts);

export const useAgentStrip = (agent: string) => useRead('agent.strip', { agent }, { enabled: agent !== '' });
export const useTask = (task: number, opts: { enabled?: boolean } = {}) => useRead('task.get', { task }, opts);
export const useTaskHistory = (task: number) => useRead('task.history', { task });
export const useTaskTime = (task: number) => useRead('task.time', { task });
/** Logins already on this Mac outside Handline (~/.claude, ~/.codex), for onboarding's AI step: read when the screen opens, not kept. */
export function useFoundLogins() {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('accounts.discover');
  return useQuery({
    queryKey: [daemon, 'accounts.discover'],
    queryFn: () => store.client.call('accounts.discover', {}),
    enabled: served && open,
    gcTime: 0,
    select: (r) => r.found,
  });
}
/** What the person's own Claude Code and Codex folders hold that Handline has not brought yet, for onboarding's Bring your setup step:
 *  read when the step opens, not kept. */
export function useSetupScan({ enabled = true }: { enabled?: boolean } = {}) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('setup.scan');
  return useQuery({
    queryKey: [daemon, 'setup.scan'],
    queryFn: () => store.client.call('setup.scan', {}),
    enabled: enabled && served && open,
    gcTime: 0,
  });
}
/** One folder's Claude Code chats for a new workspace's lead to carry on from: read when the picker opens, not kept. Only the owner's Mac
 *  answers; any other caller sees an error, which a picker reads as no chats. */
export function useRepoChats(path: string) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('repos.chats');
  return useQuery({
    queryKey: [daemon, 'repos.chats', path],
    queryFn: () => store.client.call('repos.chats', { path }),
    enabled: served && open,
    gcTime: 0,
    retry: false,
  });
}
type ChatRow = Methods['chats.list']['result']['chats'][number];
/** The person's own Claude Code and Codex chats in one folder, newest first, for an empty lead chat to carry on from: read when it shows, not kept. */
export function useFolderChats(folder: string) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('chats.list');
  return useQuery({
    queryKey: [daemon, 'chats.list', folder],
    queryFn: async () => {
      // A page is 50 chats, newest first; a full page may have another after it, asked for before the last chat held.
      const chats: ChatRow[] = [];
      for (let cursor: { before: string; before_id: string } | undefined; ;) {
        const page = (await store.client.call('chats.list', { folder, since_days: 30, ...cursor })).chats;
        chats.push(...page.filter((c) => !chats.some((held) => held.id === c.id)));
        const final = page.at(-1);
        if (page.length < CHATS_PAGE || !final) return { chats };
        cursor = { before: final.last, before_id: final.id };
      }
    },
    enabled: !!folder && served && open,
    gcTime: 0,
    retry: false,
  });
}
/** The team template the workspace's folders point to, asked when the person opens the template picker (`undefined` when it cannot say). */
export function useSuggestTeam(workspace: string) {
  const store = useStore();
  return () =>
    store.client.call('team.suggest', { workspace }).then(
      (r) => ({ template: r.template, why: r.why }),
      () => undefined,
    );
}
/** How many chats chats.list gives a page; fewer than this is the end of the list. */
const CHATS_PAGE = 50;
/** The person's Claude Code and Codex chats across every folder, newest first, a page more at a time (`next`) from the last chat held;
 * an id that repeats on a later page (a chat resumed in another folder) is kept once. Read when the screen shows, not kept. */
export function useRecentChats() {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('chats.list');
  const q = useInfiniteQuery({
    queryKey: [daemon, 'chats.list', 'recent'],
    queryFn: ({ pageParam }) => store.client.call('chats.list', { since_days: 365, ...(pageParam ? { before: pageParam } : {}) }),
    initialPageParam: '',
    getNextPageParam: (page) => (page.chats.length < CHATS_PAGE ? undefined : page.chats.at(-1)?.last),
    enabled: served && open,
    gcTime: 0,
    retry: false,
  });
  const seen = new Set<string>();
  const chats = (q.data?.pages ?? []).flatMap((p) => p.chats).filter((c) => !seen.has(c.id) && !!seen.add(c.id));
  return {
    chats,
    pending: q.isPending,
    // A failed page is not asked for again by itself.
    more: q.hasNextPage && !q.isFetchNextPageError,
    loadingMore: q.isFetchingNextPage,
    next: () => {
      if (!q.isFetchingNextPage && q.hasNextPage) void q.fetchNextPage({ cancelRefetch: false });
    },
  };
}
/** An agent's lessons, oldest first, as lessons.list gives them. No topic feeds them: read when the screen opens and after lesson.remove. */
export function useLessons(agent: string) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('lessons.list');
  return useQuery({
    queryKey: qk.lessons(daemon, agent),
    queryFn: () => store.client.call('lessons.list', { agent }),
    enabled: served && open,
  });
}

/** An agent's role and standing context, the versions in force. Read when its settings open and after an edit. */
export function useAgentContext(agent: string) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('agent.context');
  return useQuery({
    queryKey: qk.context(daemon, agent),
    queryFn: () => store.client.call('agent.context', { agent }),
    enabled: served && open,
  });
}

/** An agent's memory notes, in its index's order. Read when its settings open and after a removal. */
export function useAgentMemory(agent: string) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('agent.memory');
  return useQuery({
    queryKey: qk.memory(daemon, agent),
    queryFn: () => store.client.call('agent.memory', { agent }),
    enabled: served && open,
  });
}
/** A project's desks; no feed, so read each minute while open and again after desk.pin. */
export function useDesks(repo: string) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('desks.list');
  return useQuery({
    queryKey: qk.desks(daemon, repo),
    queryFn: () => store.client.call('desks.list', { repo }),
    enabled: served && open,
    refetchInterval: 60_000,
  });
}
export function useProposals(filter: CallParams<'proposal.list'> = {}) {
  useFeed('office');
  return useRead('proposal.list', filter);
}
export const usePrefs = () => useRead('prefs.get', {});
export const useRepos = () => useRead('repos.list', {});
export const useWorktrees = (filter: CallParams<'worktrees.list'> = {}) => useRead('worktrees.list', filter);
export const useStats = (window: CallParams<'stats.get'>['window']) => useRead('stats.get', { window });
export const useOutlook = (range: CallParams<'stats.outlook'>['range']) => useRead('stats.outlook', { range });
export const useSettings = (agent?: string) => useRead('settings.get', { agent });
export const useOperation = (operation: string) => useRead('operation.get', { operation });

/** An app's icon by bundle id as a data URL, for an img or an Image; read once per app, and undefined while it loads or when this
 * Mac does not have the app. */
export function useAppIcon(bundle: string | undefined) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open } = useServes('screen.icon');
  return useQuery({
    queryKey: [daemon, 'screen.icon', bundle],
    queryFn: () => store.client.call('screen.icon', { bundle: bundle! }),
    enabled: served && open && !!bundle,
    staleTime: Infinity,
    retry: false,
    select: (r) => `data:${r.mime};base64,${r.data}`,
  }).data;
}
