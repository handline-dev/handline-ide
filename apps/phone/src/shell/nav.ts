// The screens of the app and what each takes, with the links that open one from outside.
import { createNavigationContainerRef, type LinkingOptions, type NavigatorScreenParams } from '@react-navigation/native';
import { Linking } from 'react-native';
import type { LoginNeed, Waits } from '@handline/app-data';
import type { Part } from '#src/agent/AgentPart.tsx';
import { inviteLinkOf, isPairingLink } from '#src/pairingLink.ts';
import type { Shown } from '#src/browser/useAgentScreen.ts';
import type { SettingsScreens } from '#src/settings/SettingsStack.tsx';

/** Town's one screen, on the workspace picked: by its own name menu, or by what opened it. */
export type TownScreens = { 'Town list': { workspace: string } | undefined };
export type TabScreens = { RequestsTab: undefined; ChatTab: undefined; TownTab: NavigatorScreenParams<TownScreens> | undefined };

// A type, as React Navigation asks: an interface is not a param list to it.
export type Screens = {
  /** No cluster joined yet. */
  First: undefined;
  Tabs: NavigatorScreenParams<TabScreens> | undefined;
  /** One thing that waits on the person and is no task, or a proposal they answered, by its row's key (app-core's turnKey). */
  Item: { row: string };
  /** The proposals of one kind waiting together, by their kind. */
  Group: { kind: string };
  /** The requests put off, and what was decided. */
  Later: undefined;
  Decided: undefined;
  /** A chat, by its agent's key. */
  Chat: { agent: string };
  /** An agent's tasks by state, by its key. */
  AgentTasks: { agent: string };
  /** The tasks a pause or a busy device holds from an agent, a sheet. */
  HeldTasks: { agent: string };
  /** An agent's settings, by its key, and one list or editor of them. */
  AgentSettings: { agent: string };
  AgentAccount: { agent: string };
  AgentPart: { agent: string; part: Part };
  Task: { task: number };
  /** The agents to give a task to: `now` hands it over at once, else the pick goes with the next comment. */
  AssignTo: { task: number; now?: boolean };
  /** The devices to run a task on, a sheet. */
  RunOn: { task: number } | { agent: string };
  /** The devices to start a waiting task on, a sheet. */
  StartOn: { task: number; on?: string };
  /** The Run window of a story's drafts. */
  RunPlan: { task: number };
  /** A file's change in `task`, or the file itself as `agent` has it. */
  Changes: { task: number; at?: number; stamp?: number };
  /** The sheet of a change's files, to jump to one; `current` is the file at the top of the diff. */
  ChangeFiles: { task: number; files: { path: string; added: number; deleted: number }[]; current: number };
  File: { path: string; task?: number; agent?: string };
  /** An agent's localhost page, by its address. */
  Page: { agent: string; url: string };
  /** An agent's browser page, full screen. */
  Browser: { agent: string; source: Shown };
  /** `box`: the message box a picture marked up here goes to, when the screen it was opened from has one; `pen`: opens ready to mark. */
  Pictures: { ids: string[]; at: number; box?: string; pen?: boolean };
  Settings: NavigatorScreenParams<SettingsScreens> | undefined;
  Scan: undefined;
  Paste: { link?: string } | undefined;
  /** A person invite link, as `inviteLinkOf` gives it. */
  Invite: { link: string };
  /** A run's whole terminal, by its proposal. */
  Run: { proposal: number };
  /** What the relay allows, and how to connect directly. */
  Relay: undefined;
  /** Where a picture for the message `box` comes from. */
  Attach: { box: string };
  /** The login a device misses. */
  Login: { need: LoginNeed };
  /** Where tasks that wait on one offline device go. */
  TakeOver: { tasks: Waits };
};

declare global {
  // React Navigation reads the app's screens here.
  // eslint-disable-next-line @typescript-eslint/no-namespace
  namespace ReactNavigation {
    interface RootParamList extends Screens {} // eslint-disable-line @typescript-eslint/no-empty-object-type -- how it asks for them
  }
}

export const nav = createNavigationContainerRef<Screens>();

// The link that started the app opens its screen once: the screens are made again for another cluster.
let started = false;
const ours = (url: string | null | undefined): url is string => !!url && !isPairingLink(url) && !inviteLinkOf(url);

/** handline://task/<number> and handline://chat/<agent's key>; a pairing or invite link is the app's own (App.tsx). */
export const linking: LinkingOptions<Screens> = {
  prefixes: ['handline://'],
  config: {
    initialRouteName: 'Tabs',
    screens: { Task: { path: 'task/:task', parse: { task: Number } }, Chat: 'chat/:agent' },
  },
  getInitialURL: async () => {
    if (started) return null;
    started = true;
    const url = await Linking.getInitialURL();
    return ours(url) ? url : null;
  },
  subscribe: (listener) => {
    const sub = Linking.addEventListener('url', ({ url }) => ours(url) && listener(url));
    return () => sub.remove();
  },
};
