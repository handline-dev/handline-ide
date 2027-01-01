// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, AgentRef, RequestId, Role, Topic, Who, WriteKind } from './core.ts';

/** A kind of screen an agent can have open: its browser (hl browser), the iOS Simulator it booted last (hl sim), which takes a press and release as a tap or a swipe and typed keys and text as typing, or the window it captured last (hl screen), which is named in the agent view and, while the agent controls it (an Allow until Stop, or an app always allowed), has pictures to watch: one with each act and one every few seconds while it idles. A window takes no screen.input: screen.take on it is a Take over that ends the agent's control at once, so its next act asks again, or is refused while the person holds the window. Later kinds arrive on the same methods. */
export type ScreenSource = "browser" | "sim" | "window";

export type ScreenFrame = {
  /** Base64 of a JPEG. */
  data: string;
  width: number;
  /** With width, the size of what the frame shows in the units screen.input and ScreenBox use; the picture may be smaller. */
  height: number;
};

/** Who drives the source: the agent unless a person or device took it. */
export type ScreenHolder = {
  kind: "agent" | "person" | "device";
  name: string;
  /** When the person or device took it; null for the agent. */
  since: unknown;
};

export type ScreenSnapshot = {
  agent: AgentRef;
  source: ScreenSource;
  /** The frame's number; each screen_frame after it is one more. */
  seq: number;
  frame: ScreenFrame | null;
  holder: ScreenHolder;
  in_use: boolean;
};

/** A box on the source from its top left, in the frame's units. */
export type ScreenBox = {
  x: number;
  y: number;
  width: number;
  height: number;
};

export type ScreenInput = {
  /** button: a device's button (sim only); rotate: turns the device (sim only); nav: moves the page as a browser's own bar does (browser only). */
  kind: "mouse" | "wheel" | "key" | "text" | "button" | "rotate" | "nav";
  /** mouse: move, down or up; key: down or up. */
  action?: "move" | "down" | "up";
  x?: number;
  y?: number;
  /** A mouse down or up's. */
  button?: "left" | "middle" | "right";
  /** A mouse down or up's click count; default 1. */
  clicks?: number;
  dx?: number;
  dy?: number;
  /** The DOM key value (Enter, a, ArrowUp). */
  key?: string;
  /** The DOM code (KeyA). */
  code?: string;
  /** key down: the text it types (\r for Enter), absent for a key that types nothing; text: 1 to 16384 bytes, pasted as it is. */
  text?: string;
  /** Alt 1, Ctrl 2, Meta 4, Shift 8, summed. */
  modifiers?: number;
  /** A button event's: refused on a platform without it (an iOS Simulator has only home). */
  name?: "home" | "back" | "appswitch";
  /** A rotate event's: the way the device turns to. */
  to?: "portrait" | "left" | "right" | "upsidedown";
  /** A nav event's: back or forward in the page's history, reload, stop its loading, or open url. */
  go?: "back" | "forward" | "reload" | "stop" | "open";
  /** A nav open's address, whole with its scheme (https://example.com): the app's bar makes one from what is typed. */
  url?: string;
};

export interface ScreenMethods {
  "screen.attach": { params: {
  agent: Who;
  source: ScreenSource;
}; result: ScreenSnapshot };
  "screen.detach": { params: {
  agent: Who;
  source: ScreenSource;
}; result: { [key: string]: unknown } };
  "screen.take": { params: {
  agent: Who;
  source: ScreenSource;
  /** Take it from the person or device holding it instead of being refused; the screen_holder notice tells them. */
  force?: boolean;
  /** The width of the holder's view in CSS px, 100 to 8000; given with height. Only an agent's browser that is the app's web tab is laid out at it while held; any other source ignores it. Watching without taking sends none. */
  width?: number;
  /** The height of the holder's view in CSS px, 100 to 8000; given with width. */
  height?: number;
  /** The holder's view is a touch device (the page gets its mobile layout and touch events). */
  touch?: boolean;
  request_id: RequestId;
}; result: Accepted & {
    holder: ScreenHolder;
  } };
  "screen.release": { params: {
  agent: Who;
  source: ScreenSource;
  request_id: RequestId;
}; result: Accepted & {
    holder: ScreenHolder;
  } };
  "screen.close": { params: {
  agent: Who;
  source: ScreenSource;
  request_id: RequestId;
}; result: Accepted };
  "screen.stop": { params: {
  agent: Who;
  source: ScreenSource;
  /** True: give the source back, within 10 s of the stop. */
  undo?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "screen.need": { params: {
  source: ScreenSource;
  /** What the login is for, in the agent's words; at most 200 characters. */
  for?: string;
  request_id: RequestId;
}; result: Accepted & {
    /** True: a person held the page and gave it back. False: the wait ran out and the need is kept; call again. */
    done: boolean;
  } };
  "screen.input": { params: {
  agent: Who;
  source: ScreenSource;
  event: ScreenInput;
  request_id: RequestId;
}; result: Accepted };
  "screen.act": { params: {
  source: ScreenSource;
  /** open, click, type, press, hover, drag, select, scroll, back, forward, reload, tab, viewport, upload, download, dialog, eval, close, tap, swipe, button, rotate, launch and install act on the source and are sent to watchers as screen_action; read, wait, console, network and shot only read it. */
  kind: "open" | "click" | "type" | "press" | "hover" | "drag" | "select" | "scroll" | "back" | "forward" | "reload" | "tab" | "viewport" | "upload" | "download" | "dialog" | "eval" | "close" | "tap" | "swipe" | "button" | "rotate" | "launch" | "install" | "read" | "wait" | "console" | "network" | "shot";
  /** The target's box on the source. A browser's click, type, hover, drag, select, scroll and download, and a device's tap, are called once before the target is found, which only checks the hold, and once with its box (drag with each end's), which is shown. */
  box?: ScreenBox;
}; result: Accepted };
  "screen.status": { params: {
  source: ScreenSource;
}; result: {
    holder: ScreenHolder;
    /** The name of each person or device watching it now, once each, sorted; [] when no one does. */
    watchers: string[];
    /** The runner it runs on, by its name; null for the master's own machine. */
    machine: unknown;
  } };
}

export const SCREEN_METHODS: { [K in keyof ScreenMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "screen.attach": { role: "member", callers: null, write: false, since: 1 },
  "screen.detach": { role: "member", callers: null, write: false, since: 1 },
  "screen.take": { role: "member", callers: null, write: true, since: 1 },
  "screen.release": { role: "member", callers: null, write: true, since: 1 },
  "screen.close": { role: "member", callers: null, write: true, since: 1 },
  "screen.stop": { role: "member", callers: null, write: true, since: 1 },
  "screen.need": { role: "agent", callers: null, write: false, since: 1 },
  "screen.input": { role: "member", callers: null, write: true, since: 1 },
  "screen.act": { role: "agent", callers: null, write: false, since: 1 },
  "screen.status": { role: "agent", callers: null, write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const SCREEN_APP_CACHE: { [K in "screen.attach" | "screen.detach" | "screen.need" | "screen.act" | "screen.status"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "screen.attach": false,
  "screen.detach": false,
  "screen.need": false,
  "screen.act": false,
  "screen.status": false,
};

/** x-app-write of each write (x-app in core.json). */
export const SCREEN_APP_WRITES: { [K in "screen.take" | "screen.release" | "screen.close" | "screen.stop" | "screen.input"]: { kind: WriteKind; label: string } | false } = {
  "screen.take": {"kind": "decided", "label": "take over"},
  "screen.release": {"kind": "decided", "label": "give back"},
  "screen.close": {"kind": "decided", "label": "close"},
  "screen.stop": {"kind": "decided", "label": "stop"},
  "screen.input": {"kind": "uncached", "label": "send keys"},
};
