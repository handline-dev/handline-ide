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
  request_id: RequestId;
}; result: Accepted };
  "webtab.drop": { params: {
  /** The web tab's id in the app's layout. */
  tab: string;
  request_id: RequestId;
}; result: Accepted };
}

export const WEBTAB_METHODS: { [K in keyof WebtabMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "webtab.set": { role: "owner", callers: null, write: true, since: 1 },
  "webtab.drop": { role: "owner", callers: null, write: true, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const WEBTAB_APP_CACHE: { [K in never]: { resource: string; id?: string; feed: Topic | null } | false } = {
};

/** x-app-write of each write (x-app in core.json). */
export const WEBTAB_APP_WRITES: { [K in "webtab.set" | "webtab.drop"]: { kind: WriteKind; label: string } | false } = {
  "webtab.set": false,
  "webtab.drop": false,
};
