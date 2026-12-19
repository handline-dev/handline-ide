// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, Cursor, InputHolder, RequestId, Role, Row, Topic, Who, WriteKind } from './core.ts';

export type TerminalSnapshot = {
  terminal: string;
  /** `styled` is text rows with `spans`; see x-terminal-styled. */
  format: "text" | "styled";
  seq: number;
  cols: number;
  rows: number;
  lines: Row[];
  cursor: Cursor;
  history: {
    /** Absolute index of the first line returned. */
    first: number;
    lines: Row[];
    more: boolean;
  };
  /** The first of holders; kept for clients written to the single value. */
  holder: InputHolder;
  /** Everyone who holds the input, oldest first; one in v1. */
  holders: InputHolder[];
};

export type HistoryPage = {
  first: number;
  lines: Row[];
  more: boolean;
};

export type TerminalBytesSnapshot = {
  terminal: string;
  format: "bytes";
  /** The last notice of this attach the screen includes; the next notice has seq+1. */
  seq: number;
  cols: number;
  rows: number;
  /** Base64. Written unchanged to a freshly reset terminal of cols by rows, it paints the screen, the modes and the cursor. */
  data: string;
  /** The pane is on the alternate screen; data begins by switching to it. */
  alt_screen: boolean;
  /** 0-based column and row; also where data leaves the cursor. */
  cursor: {
    x: number;
    y: number;
  };
  cursor_visible: boolean;
  history: HistoryBytesPage;
  /** The first of holders; kept for clients written to the single value. */
  holder: InputHolder;
  /** Everyone who holds the input, oldest first; one in v1. */
  holders: InputHolder[];
};

export type HistoryBytesPage = {
  /** Absolute index of the first line, as in HistoryPage. */
  first: number;
  lines: string[];
  more: boolean;
};

export type TerminalOpening = {
  agent: Who;
  /** The terminal handle, as terminal.attach takes it. */
  terminal: string;
  /** tmux; open set. */
  host: string;
  attach: {
    argv: string[];
  } | null;
  focused: boolean;
  local: boolean;
};

export type ShellOpening = {
  /** The agent the shell opened beside; null for a shell in the home folder. */
  agent: Who | null;
  /** The shell's handle, as terminal.attach takes it. */
  terminal: string;
  /** The directory the shell started in. */
  cwd: string;
  host: string;
};

export type ToolInstalling = {
  tool: string;
  /** The install window's handle, as terminal.attach and shell.close take it. */
  terminal: string;
  host: string;
};

export type TerminalWhere = {
  terminal: string;
  /** The machine's name. */
  machine: string;
  /** The terminal runs on the caller's own machine. */
  here: boolean;
};

export interface TerminalMethods {
  "terminal.attach": { params: {
  agent?: Who;
  /** Handle; give agent or terminal, not both. */
  terminal?: string;
  /** History lines to include; default 100. */
  history?: number;
  /** Default text. bytes is served on tmux-hosted terminals; styled on a host whose screen read carries cell attributes; see x-terminal-bytes and x-terminal-styled. */
  format?: "text" | "bytes" | "styled";
}; result: TerminalSnapshot | TerminalBytesSnapshot };
  "terminal.history": { params: {
  terminal: string;
  before: number;
  limit: number;
  /** Default text. bytes is served on tmux-hosted terminals; styled on a host whose screen read carries cell attributes; see x-terminal-bytes and x-terminal-styled. */
  format?: "text" | "bytes" | "styled";
}; result: HistoryPage | HistoryBytesPage };
  "terminal.resize": { params: {
  terminal: string;
  cols: number;
  rows: number;
  request_id: RequestId;
}; result: Accepted };
  "terminal.input": { params: {
  terminal: string;
  /** Base64 of the bytes a terminal sends for the keys (xterm's own: ESC [ A for up, 0x03 for ctrl-c, a bracketed paste with its markers); 1 to 16384 bytes decoded, else bad_request. */
  data: string;
  request_id: RequestId;
}; result: Accepted };
  "terminal.open": { params: {
  agent: Who;
}; result: TerminalOpening };
  "terminal.where": { params: {
  /** A terminal handle, as terminal.attach takes it. */
  terminal: string;
}; result: TerminalWhere };
  "shell.open": { params: {
  agent?: Who;
  command?: string;
  block?: string;
  request_id: RequestId;
}; result: ShellOpening };
  "shell.close": { params: {
  /** The handle shell.open answered. */
  terminal: string;
  request_id: RequestId;
}; result: Accepted };
  "tools.install": { params: {
  tool: "claude" | "codex" | "git";
  request_id: RequestId;
}; result: ToolInstalling };
  "terminal.detach": { params: {
  terminal: string;
  /** With it, ends only that format's attach of the terminal on this connection; without it, every attach of that terminal on the connection. Neither is an error when there is nothing to end; any other word is bad_request naming `format`. */
  format?: "text" | "bytes" | "styled";
}; result: { [key: string]: unknown } };
}

export const TERMINAL_METHODS: { [K in keyof TerminalMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "terminal.attach": { role: "member", callers: null, write: false, since: 1 },
  "terminal.history": { role: "member", callers: null, write: false, since: 1 },
  "terminal.resize": { role: "member", callers: null, write: true, since: 1 },
  "terminal.input": { role: "member", callers: null, write: true, since: 1 },
  "terminal.open": { role: "member", callers: null, write: false, since: 1 },
  "terminal.where": { role: "member", callers: null, write: false, since: 1 },
  "shell.open": { role: "owner", callers: null, write: true, since: 1 },
  "shell.close": { role: "owner", callers: null, write: true, since: 1 },
  "tools.install": { role: "owner", callers: null, write: true, since: 1 },
  "terminal.detach": { role: "member", callers: null, write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const TERMINAL_APP_CACHE: { [K in "terminal.attach" | "terminal.history" | "terminal.open" | "terminal.where" | "terminal.detach"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "terminal.attach": false,
  "terminal.history": false,
  "terminal.open": false,
  "terminal.where": false,
  "terminal.detach": false,
};

/** x-app-write of each write (x-app in core.json). */
export const TERMINAL_APP_WRITES: { [K in "terminal.resize" | "terminal.input" | "shell.open" | "shell.close" | "tools.install"]: { kind: WriteKind; label: string } | false } = {
  "terminal.resize": {"kind": "uncached", "label": "resize"},
  "terminal.input": {"kind": "uncached", "label": "key"},
  "shell.open": {"kind": "uncached", "label": "open shell"},
  "shell.close": {"kind": "uncached", "label": "close shell"},
  "tools.install": {"kind": "uncached", "label": "install tool"},
};
