import { baseName } from '#src/format/path.ts';
import { isMarkdownPath, parseFileLink } from '#src/viewer/fileTarget.ts';
import {
  CircleHelp,
  FileCode,
  FileDiff,
  FileText,
  Globe,
  Gauge,
  Inbox,
  SlidersHorizontal,
  Settings,
  ListTodo,
  Workflow,
  MessageSquare,
  MessageSquareDot,
  Monitor,
  Plus,
  SquareTerminal,
  type LucideIcon,
} from 'lucide-react';
import type { ReactNode } from 'react';
import { workspaceIcon } from '#src/workspace/icon.tsx';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';

/** Every kind of tab: its title and icon, shown alike in the tab bar, the + menu and an Empty tab's picker. */
/** `newTab`: a new tab offers it (the + menu, an Empty tab). `needs: 'agent'`: the kind shows one agent's thing, so a tab of it opens only from an agent's screen, naming it. */
type KindInfo = { label: string; icon: ReactNode; needs?: 'agent'; newTab?: boolean };
const tab = (label: string, Icon: LucideIcon, needs?: 'agent'): KindInfo => ({ label, icon: <Icon size={14} />, needs });
const kinds: Record<string, KindInfo> = {
  chat: tab('Chat', MessageSquare),
  workspace: { label: 'Workspace', icon: workspaceIcon },
  shell: tab('Agent terminal', SquareTerminal, 'agent'),
  screen: tab('Agent screen', Monitor, 'agent'),
  newshell: { ...tab('Terminal', SquareTerminal), newTab: true },
  diff: tab('Changes', FileDiff, 'agent'),
  tasks: { ...tab('Tasks', ListTodo), newTab: true },
  plan: tab('Plan', Workflow),
  markdown: tab('Markdown', FileText, 'agent'),
  web: { ...tab('Web', Globe), newTab: true },
  requests: tab('Requests', Inbox),
  usage: tab('Usage', Gauge),
  settings: tab('Settings', Settings),
  preferences: tab('Settings', SlidersHorizontal),
  help: tab('Help', CircleHelp),
  unread: tab('Unread', MessageSquareDot),
};

/** An agent's chat: `chat:<name>`. */
export const chatOf = (name: string) => `chat:${name}`;

/** A kind that cannot draw without an agent (kinds' `needs`). */
export const needsAgent = (kind: string) => kinds[kind]?.needs === 'agent';
/** Kinds that show one agent's thing (needsAgent, a shell of its, its files). Their tabs carry the agent:
 * `<kind>|<agent>`, as a chat carries it in `chat:<agent>`. */
export const agentKind = (kind: string) => needsAgent(kind) || kind === 'newshell' || /^(shell|file):/.test(kind);
export const withAgent = (kind: string, agent: string) => `${kind}|${agent}`;
/** Tasks may name an agent too, `tasks|<agent>` (opened from its desk in the town), though opening Tasks never carries one. */
const namesAgent = (kind: string) => agentKind(kind) || kind === 'tasks';
export const ownedBy = (opens: string) => {
  // | and a key with no slash: a file path or an address never reads as an agent.
  const i = opens.lastIndexOf('|');
  const agent = opens.slice(i + 1);
  return i > 0 && /^[\w.-]+$/.test(agent) && namesAgent(opens.slice(0, i)) ? { kind: opens.slice(0, i), agent } : null;
};
/** `opens` naming agent `from` when it is one of an agent's kinds that does not yet. A shell's owner is set when it opens (a plain one
 *  has none), so moving or reopening it never gives it one. */
export const carry = (opens: string, from: string | null) =>
  from && agentKind(opens) && !ownedBy(opens) && !shellHandle(opens) ? withAgent(opens, from) : opens;
const chatName = (kind: string) => (kind.startsWith('chat:') ? kind.slice(5) : null);

/** A plain shell shell.open opened (`shell:<handle>`); `newshell` is the menu's pick that opens one; `shell` alone is the agent's own terminal. */
export const shellOf = (handle: string) => `shell:${handle}`;
export const shellHandle = (kind: string) => (kind.startsWith('shell:') ? kind.slice(6) : null);

/** A tab on one thing, opened from a link: a task (`task:8503`), a page (`web:<address>`), a repo file (`file:<path>`). */
export const taskOf = (id: number) => `task:${id}`;
/** taskOf for a written id such as "T12". */
export const taskOfId = (id: string) => {
  const n = Number(id.slice(1));
  return taskOf(n);
};
/** A chat message with the lines around it, as a search hit or a schedule's last run opens it (chat/Located): `msg:4521`. */
export const messageOf = (id: number) => `msg:${id}`;
/** A task's sub-tasks as a graph (tools/Story): `plan:8503`, or `plan:8503/8510` with that sub-task open beside it. */
export const planOf = (id: number, sub?: number | null) => (sub ? `plan:${id}/${sub}` : `plan:${id}`);
/** The story and the open sub-task of a `plan:` kind. */
export const planRoute = (kind: string) => {
  const [id, sub] = (opened(kind, 'plan') ?? '').split('/');
  return { id: Number(id), sub: sub ? Number(sub) : null };
};
/** A kind as its view is mounted: a plan tab stays mounted while its open sub-task changes. */
export const mountKey = (kind: string | undefined) => (kind?.startsWith('plan:') ? kind.split('/')[0] : kind);
/** A task's changes, whole and per commit (tools/TaskCode): `code:8503`. */
export const codeOf = (id: number) => `code:${id}`;
export const webOf = (url: string) => `web:${url}`;
export const fileOf = (path: string) => `file:${path}`;
/** A text kept in this browser (tools/TextTab): `text:<when>/<name>`, titled by its name. */
export const textOf = (when: string, name: string) => `text:${when}/${name}`;
/** A Markdown file attached to a message or a task (tools/DocTab): `doc:<attachment id>/<name>`, titled by its name. */
export const docOf = (id: string, name: string) => `doc:${id}/${name}`;
/** An HR proposal's detail (requests/ProposalView): `proposal:41`. */
export const proposalOf = (id: number) => `proposal:${id}`;
/** A review step-down offer's detail (requests/ReviewOfferView): `offer:<agent>/<work>`. */
export const offerOf = (agent: string, work: string) => `offer:${agent}/${work}`;
/** The agent and kind of work of an `offer:` kind. */
export const offerRoute = (kind: string) => {
  const at = opened(kind, 'offer') ?? '';
  const i = at.lastIndexOf('/');
  return { agent: at.slice(0, i), work: at.slice(i + 1) };
};
/** One agent's settings (its role, memory, what it learned, what it may do), a tab of their own. */
export const agentSettingsOf = (agent: string) => `agent:${agent}`;
/** A workspace's page. */
export const workspaceOf = (key: string) => `ws:${key}`;
export const opened = (
  kind: string,
  prefix: 'task' | 'plan' | 'code' | 'web' | 'file' | 'text' | 'doc' | 'proposal' | 'ws' | 'agent' | 'msg' | 'offer',
) => (kind.startsWith(`${prefix}:`) ? kind.slice(prefix.length + 1) : null);
const onThing = (kind: string): { label: string; icon: ReactNode } | null => {
  if (shellHandle(kind)) return kinds.newshell;
  const ws = opened(kind, 'ws');
  if (ws) return { ...kinds.workspace, icon: <WorkspaceMark ws={ws} /> };
  const task = opened(kind, 'task');
  if (task) return { label: `T${task}`, icon: kinds.tasks.icon };
  if (opened(kind, 'msg')) return { label: 'Message', icon: kinds.chat.icon };
  const plan = opened(kind, 'plan');
  if (plan) return { label: `Plan · T${plan.split('/')[0]}`, icon: kinds.plan.icon };
  const code = opened(kind, 'code');
  if (code) return { label: `T${code} Code`, icon: kinds.diff.icon };
  const web = opened(kind, 'web');
  if (web) {
    let host = web;
    try {
      host = new URL(web).host;
    } catch {
      /* shown as typed */
    }
    return { label: host, icon: kinds.web.icon };
  }
  const file = opened(kind, 'file');
  if (file) {
    const { path } = parseFileLink(file);
    return { label: baseName(path), icon: isMarkdownPath(path) ? kinds.markdown.icon : <FileCode size={14} /> };
  }
  const hr = opened(kind, 'proposal');
  if (hr) return { label: `HR ${hr}`, icon: kinds.markdown.icon };
  if (opened(kind, 'offer')) return { label: 'Review offer', icon: kinds.markdown.icon };
  const text = opened(kind, 'text') ?? opened(kind, 'doc');
  if (text) return { label: text.slice(text.indexOf('/') + 1), icon: kinds.markdown.icon };
  return null;
};

/** What a new tab can open. Chat is not here: the first pane's Chat is the one chat; an agent's kinds open from its own screen. */
export const choices = Object.entries(kinds)
  .filter(([, k]) => k.newTab && !k.needs)
  .map(([kind, k]) => ({ kind, ...k }));

/** `nameOf` writes out the agent key a chat tab carries (useNameOf). */
export const labelOf = (kind: string, nameOf: (key: string) => string = (k) => k): string => {
  // A joined cluster's tab, `@<cluster>/<opens>`, is labelled as the tab it opens.
  const joined = /^@[^/]+\/(?<opens>.+)$/.exec(kind)?.groups?.opens;
  if (joined) return labelOf(joined, nameOf);
  const own = ownedBy(kind);
  // A file is named by its file alone: the agent it was opened from is told only when two tabs share a name (sameNames).
  if (own) return own.kind.startsWith('file:') ? labelOf(own.kind) : `${labelOf(own.kind, nameOf)} · ${nameOf(own.agent)}`;
  const key = chatName(kind);
  const ws = opened(kind, 'ws');
  if (ws) return nameOf(ws);
  const settingsOf = opened(kind, 'agent');
  if (settingsOf) return `${nameOf(settingsOf)} settings`;
  return kinds[kind]?.label ?? (key ? `${nameOf(key)} chat` : (onThing(kind)?.label ?? kind));
};
/** Each tab's title, the agent added to a file's when another tab has the same title. */
export const sameNames = (opens: string[], nameOf: (key: string) => string) => {
  const titles = opens.map((o) => labelOf(o, nameOf));
  return titles.map((t, i) => {
    const own = ownedBy(opens[i]);
    return own && titles.indexOf(t) !== titles.lastIndexOf(t) ? `${t} · ${nameOf(own.agent)}` : t;
  });
};
/** An Empty tab (no kind) shows +. */
export const iconOf = (kind?: string): ReactNode => {
  if (!kind) return <Plus size={14} />;
  const joined = /^@[^/]+\/(?<opens>.+)$/.exec(kind)?.groups?.opens;
  // Another cluster's workspace is not in this one's list, so its mark has no letter to show.
  if (joined) return opened(joined, 'ws') ? kinds.workspace.icon : iconOf(joined);
  const own = ownedBy(kind);
  if (own) return iconOf(own.kind);
  if (opened(kind, 'agent')) return kinds.settings.icon;
  return kinds[kind]?.icon ?? (chatName(kind) ? kinds.chat.icon : (onThing(kind)?.icon ?? null));
};

/** The app's pages, which a tab can be. */
export const pages = ['tasks', 'requests', 'usage'].map((kind) => ({ kind, ...kinds[kind] }));
/** The sidebar's pages: above the agents, and at the bottom (the app's settings and help). */
export const sidebarPages = ['tasks', 'requests'].map((kind) => ({ kind, ...kinds[kind] }));
export const footerPages = ['preferences', 'help'].map((kind) => ({ kind, ...kinds[kind] }));
