// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, RequestId, Role, Topic, Who, WriteKind } from './core.ts';

export interface ChatsMethods {
  "chats.list": { params: {
  machine?: string;
  folder?: string;
  since_days?: number;
  before?: string;
  before_id?: string;
}; result: {
    chats: {
      id: string;
      tool: "claude" | "codex";
      folder: string;
      /** The person's first ask, one line. */
      title: string;
      last: string;
      /** What the person and the agent said, tool lines not counted. */
      messages: number;
      branch: string;
    }[];
  } };
  "chats.read": { params: {
  machine?: string;
  id: string;
  page?: number;
}; result: {
    id: string;
    tool: "claude" | "codex";
    folder: string;
    title: string;
    pages: number;
    page: number;
    /** The page, one item a line: you:, agent:, ran:, edited:, read: or used:. */
    text: string;
  } };
  "chats.search": { params: {
  machine?: string;
  words: string[];
  folder?: string;
  since_days?: number;
}; result: {
    hits: {
      id: string;
      tool: "claude" | "codex";
      folder: string;
      page: number;
      /** About 160 characters of the matching line. */
      line: string;
    }[];
  } };
  "chats.continue": { params: {
  agent: Who;
  chat: string;
  machine?: string;
  request_id: RequestId;
}; result: Accepted };
}

export const CHATS_METHODS: { [K in keyof ChatsMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "chats.list": { role: "agent", callers: null, write: false, since: 1 },
  "chats.read": { role: "agent", callers: null, write: false, since: 1 },
  "chats.search": { role: "agent", callers: null, write: false, since: 1 },
  "chats.continue": { role: "agent", callers: null, write: true, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const CHATS_APP_CACHE: { [K in "chats.list" | "chats.read" | "chats.search"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "chats.list": false,
  "chats.read": false,
  "chats.search": false,
};

/** x-app-write of each write (x-app in core.json). */
export const CHATS_APP_WRITES: { [K in "chats.continue"]: { kind: WriteKind; label: string } | false } = {
  "chats.continue": {"kind": "decided", "label": "continue chat"},
};
