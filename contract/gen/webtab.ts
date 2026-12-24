// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, RequestId, Role, Topic, WriteKind } from './core.ts';

export interface WebtabMethods {
  "webtab.set": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  url: string;
  title: string;
  /** http://127.0.0.1:<port>/<token>: the page's DevTools endpoint, /json/list and its websocket under it. The token is a secret. */
  endpoint: string;
  /** Whether the page has history to go back to. */
  can_back?: boolean;
  /** Whether it has history to go forward to. */
  can_forward?: boolean;
  /** True while the page loads. */
  loading?: boolean;
  /** The open of the webtab_open or webtab_go notice this tab answers: a tab the app opened because an agent asked for one, or readied for the address its agent goes to. */
  open?: string;
  /** The agent the app last heard uses this tab, named on its sets after its connection dropped until one is answered or the daemon tells the tab's user: when the daemon has another user for the tab, or none (it restarted, or let the dropped connection's tabs go), it tells the app with webtab_user. */
  user?: string;
  request_id: RequestId;
}; result: Accepted };
  "webtab.drop": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  /** True: the person closed the tab. The agent that used it is refused, gate web_tab_closed, in a webtab.open that readies that tab for its url and in webtab.mine, until it asks to open, take or let go of one, a person moves its page (webtab.here) or its session ends. Absent or false: the tab went another way, and that gate is not set off. */
  closed?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "webtab.serve": { params: {
  /** True: this connection no longer serves web tabs (its window closed); webtab.open is refused at once. */
  stop?: boolean;
  /** True: the app answers webtab_go. One that does not say so is not asked, and an agent's tab is given as it is. */
  readies?: boolean;
  /** When the person last pressed or typed in this app, in unix ms; said again when it changes. An agent's new page opens in the app used last. */
  used?: number;
  request_id: RequestId;
}; result: Accepted };
  "webtab.view": { params: {
  /** True: this connection no longer counts as used. */
  stop?: boolean;
  /** The width of the device's view in CSS px, 100 to 8000; required with height unless stop. */
  width?: number;
  /** The height of the device's view in CSS px, 100 to 8000. */
  height?: number;
  /** The device is a touch device. */
  touch?: boolean;
  /** When the person last pressed or typed in this device's app, in unix ms; said again when it changes. */
  used?: number;
  request_id: RequestId;
}; result: Accepted };
  "webtab.open": { params: {
  /** The http(s) address the agent goes to next over the endpoint: the page is in the session it loads in. Absent: the page as it is, a new one blank. */
  url?: string;
  request_id: RequestId;
}; result: {
    tab: string;
    /** The page's DevTools endpoint, http://127.0.0.1:<port>/<token>. For this agent only, while it uses the tab: the app makes a new token when the tab's user changes. */
    endpoint: string;
    /** The machine the page is on. */
    machine?: string;
    /** Present once after a person moved the agent's page (webtab.here): the machine it is on now. What was read of the page before is gone. */
    moved?: string;
  } };
  "webtab.use": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  request_id: RequestId;
}; result: {
    tab: string;
    /** The page's DevTools endpoint, http://127.0.0.1:<port>/<token>. For this agent only, while it uses the tab: the app makes a new token when the tab's user changes. */
    endpoint: string;
  } };
  "webtab.mine": { params: { [key: string]: unknown }; result: {
    tab: string | null;
    endpoint: string | null;
    /** The machine the page is on; absent with no tab. */
    machine?: string;
    /** Present once after a person moved the agent's page (webtab.here): the machine it is on now. What was read of the page before is gone. */
    moved?: string;
  } };
  "webtab.list": { params: { [key: string]: unknown }; result: {
    /** An app serves web tabs (webtab.serve), on this machine or another. */
    served: boolean;
    tabs: {
      tab: string;
      url: string;
      title: string;
      /** The agent that uses it. */
      user: string | null;
      /** The agent it was opened for; null for a tab the person opened. */
      opened_by: string | null;
      /** The machine the tab is on. */
      machine: string;
    }[];
  } };
  "webtab.release": { params: {
  request_id: RequestId;
}; result: Accepted };
  "webtab.close": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  request_id: RequestId;
}; result: Accepted };
  "webtab.frame": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  /** The picture, a JPEG in base64. */
  data: string;
  /** The page's width in the units a person's input on it is given in. */
  width: number;
  /** The page's height, in the same units. */
  height: number;
  request_id: RequestId;
}; result: Accepted };
  "webtab.passkey": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  /** Whether the page waits on one now: a request it made that has not settled, not counting a passkey offered in a sign-in field's suggestions. */
  pending: boolean;
  request_id: RequestId;
}; result: Accepted };
  "webtab.held": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  request_id: RequestId;
}; result: Accepted };
  "webtab.continue": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  request_id: RequestId;
}; result: Accepted };
  "webtab.here": { params: {
  /** The agent whose page it is. */
  agent: string;
  /** The tab this app told (webtab.set) that becomes the agent's. */
  tab: string;
  request_id: RequestId;
}; result: Accepted };
}

export const WEBTAB_METHODS: { [K in keyof WebtabMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "webtab.set": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.drop": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.serve": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.view": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.open": { role: "agent", callers: null, write: true, since: 1 },
  "webtab.use": { role: "agent", callers: null, write: true, since: 1 },
  "webtab.mine": { role: "agent", callers: null, write: false, since: 1 },
  "webtab.list": { role: "agent", callers: null, write: false, since: 1 },
  "webtab.release": { role: "agent", callers: null, write: true, since: 1 },
  "webtab.close": { role: "agent", callers: null, write: true, since: 1 },
  "webtab.frame": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.passkey": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.held": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.continue": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.here": { role: "owner", callers: null, write: true, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const WEBTAB_APP_CACHE: { [K in "webtab.mine" | "webtab.list"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "webtab.mine": false,
  "webtab.list": false,
};

/** x-app-write of each write (x-app in core.json). */
export const WEBTAB_APP_WRITES: { [K in "webtab.set" | "webtab.drop" | "webtab.serve" | "webtab.view" | "webtab.open" | "webtab.use" | "webtab.release" | "webtab.close" | "webtab.frame" | "webtab.passkey" | "webtab.held" | "webtab.continue" | "webtab.here"]: { kind: WriteKind; label: string } | false } = {
  "webtab.set": false,
  "webtab.drop": false,
  "webtab.serve": false,
  "webtab.view": false,
  "webtab.open": false,
  "webtab.use": false,
  "webtab.release": false,
  "webtab.close": false,
  "webtab.frame": false,
  "webtab.passkey": false,
  "webtab.held": false,
  "webtab.continue": false,
  "webtab.here": false,
};
