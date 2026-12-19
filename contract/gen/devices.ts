// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, Cluster, RequestId, Role, Timestamp, Topic, WriteKind } from './core.ts';

export type Device = {
  id: string;
  name: string;
  /** The role of the device's person, which it acts with. */
  role: "owner" | "member";
  person?: string | null;
  created: Timestamp;
  last_seen: Timestamp | null;
  /** The device has a connection to the master open now. */
  connected: boolean;
  /** Whether the device gave a push token (device.push_token) that the daemon still holds. */
  push: boolean;
  /** What the client said it is at device.redeem; null when it did not say. A mac or a server lends its machine. Absent on a daemon that does not serve it. */
  kind?: ("ios" | "android" | "web" | "desktop" | "mac" | "server") | null;
  /** True in devices.list for the caller's own device; false in events. Absent on a daemon that does not serve it. */
  current?: boolean;
  /** The client its last hello named (hello's client); null before one. Absent on a daemon that does not serve it. */
  client?: string | null;
  /** On device.paired only: the pairing device.pair answered for the code this device redeemed, so the screen that made the code shows who joined. */
  pairing?: string;
  /** The master's own machine: listed, never set or revoked. Absent on a daemon that does not serve it. */
  master?: boolean;
  /** Which notices the device is sent as a phone, its own two switches (device.notices), both on until it turns one off: waiting, what waits for its person and a finished task; replies, an agent's chat message they have not read. Absent on a daemon that does not serve it. */
  notices?: {
    waiting: boolean;
    replies: boolean;
  };
};

/** A machine of this master: its own, and the ones people lend it. */
export type Node = {
  /** The machine's node id (DaemonStatus.machine.id on that machine). */
  id: string;
  /** The key of the person whose machine it is. */
  person: string | null;
  /** The machine's name, as it calls itself. */
  name: string;
  joined_at: Timestamp;
  /** When the master last heard from it: for its own row, the daemon's start. */
  last_seen: Timestamp | null;
  /** The master number this machine last took; the master's own is the board's, raised by one each time the master moves (node.promote). */
  master_number: number;
  /** It is the master. */
  master: boolean;
  /** It is the machine this daemon runs on. */
  self: boolean;
  /** The master hears from it now; always true for the master's own row. */
  online: boolean;
  /** Its switch: true is On, which takes new work; false is Off, which starts nothing new there while what runs finishes. Every machine is listed, On or Off, the master's own included. */
  on: boolean;
  /** What stops agents starting there, by the same check that places them, beyond its switch and its link: one row a reason (on an account row, one for each account and cause, and with cause rule for each workspace), with the agents it stops. The one that stops every agent first, then those a person must fix, then those that pass by themselves. An agent with a session open is not counted. Empty for a machine not heard from. */
  blockers: {
    /** What stops them, which the app pairs with its fix: login, no login of their vendor there, or one it refused; cli, their CLI is not installed there; version, it runs another Handline version than the master; push, its last push of a repo failed, until one there goes through; account, none of the accounts they may use can start there; load, it is at its CPU limit; moving, their workspace is moving to another machine. */
    kind: "login" | "cli" | "version" | "push" | "account" | "load" | "moving";
    /** The reason in a few words. */
    text: string;
    /** More of the reason when there is any: git's words of a failed push, the versions of another build, what keeps the agents off `account`. */
    detail?: string;
    /** The vendor whose login is missing or refused, or whose CLI is not installed; on a login or a cli row only. */
    vendor?: string;
    /** The account `detail` is about (accounts.list name): the agents' pinned one, else the one nearest to starting there. On an account row only, left out when none of theirs is known there. */
    account?: string;
    /** What keeps the agents off `account`, which the app picks the row's link by: paused; pinned_paused, the agents are pinned to it and it is paused; other_person, another person's; rule, left out by the accounts rule of `workspace`; no_credits, no usage credits for their model. On an account row only, left out for any other cause. */
    cause?: "paused" | "pinned_paused" | "other_person" | "rule" | "no_credits";
    /** The key of the workspace whose accounts rule leaves `account` out; on an account row with cause rule only. */
    workspace?: string;
    /** The person, by key, whose GitHub connected on that machine (github.connect) clears it: GitHub refused the machine's ssh key, or their agents' push waits for it. The failed push is tried again once it is connected. On a push row only, and not there when connecting would change nothing. */
    connect_github?: string;
    /** The keys of the agents it stops; empty for push, which is told by repo. */
    agents?: string[];
    /** No agent of the team can start there. At most one row has it, the first. */
    all?: boolean;
  }[];
  /** The paired device (devices.list id) it is; null before it has one. */
  device?: string | null;
  /** The machine's CPU limit, in percent of the whole machine (the cpu_limit_pct setting): at it no new session starts there; on the master's own row new sessions start to go to other machines with room. null for no limit. */
  cpu_limit_pct?: (25 | 50 | 75) | null;
  /** A cluster update under way (update) waits for this machine: the master until it runs its version, another machine until the master does and it takes the master's build and release; not one that cannot take them. */
  updating?: boolean;
  /** How busy the machine was over the last hour: the mean of each minute's CPU use of every process, in percent of the whole machine. A minute it was offline counts for nothing. null when nothing was read in the hour. */
  cpu_hour_pct?: number | null;
  /** Its memory in use now, in percent. null while offline or not measured. */
  mem_pct?: number | null;
  /** It runs on its battery now; null before its first heartbeat since the master started. */
  battery?: boolean | null;
  /** Its Handline version: the master's own row the master's, a lent machine's from its newest heartbeat (null before its first since the master started). One not the master row's takes no work until it runs the master's build (the owner's machines by themselves, another person's at its Update, device.update). */
  version?: string | null;
  /** Where it serves, or would serve, as master: addr (host:port) and fp (its certificate's sha256, "" for a plain door); null before it said. */
  door?: {
    addr: string;
    fp: string;
  } | null;
  /** The Mac app around its engine: its version, and ready, the newer one its update channel has downloaded ('' for none); null for none (a server, or no app open). */
  app?: {
    version: string;
    ready: string;
  } | null;
  /** How busy it is now, in percent of the whole machine, the figure its CPU limit compares. null while offline or not measured. null to a caller who is neither the owner nor the person whose machine it is. */
  cpu_pct?: number | null;
  /** Its logical cores. null while offline or not measured. null to a caller who is neither the owner nor the person whose machine it is. */
  cores?: number | null;
  /** Its memory in bytes. null as cores is. */
  ram_total?: number | null;
  /** The agents on it while it is online; null for an offline one. null to a caller who is neither the owner nor the person whose machine it is. */
  agents?: {
    /** Its agents mid-turn. */
    working: number;
    /** Its agents with a session there. */
    total: number;
    /** The keys of the agents total counts, in key order. */
    keys: string[];
  } | null;
  /** The version its Update (device.update) installs: the master's build on another machine that can take it, else the version its Mac app has ready; on the master's own the cluster's newest (newest). null when it runs the newest it can take. */
  update_to?: string | null;
  /** Its copy of the board: when it last held all of the master's; null for a machine that keeps none (another person's, or one that has not pulled). Not on the master's own row. */
  copy?: {
    matched_at: Timestamp;
    /** Seconds since its copy last held all of the master's. */
    behind_s: number;
  } | null;
};

export interface DevicesMethods {
  "devices.list": { params: { [key: string]: unknown }; result: {
    devices: Device[];
    /** The platforms a notice can be sent to now: apns while this master is signed in at the account server, which sends them. Empty is push off: no device is sent a notice, whatever token it gave. */
    push_platforms: "apns"[];
  } };
  "device.pair": { params: {
  name?: string;
  /** Seconds the code lives; default 300. */
  ttl_s?: number;
  host?: string;
  request_id: RequestId;
}; result: Accepted & {
    code: string;
    /** This pairing, which device.paired names (Device.pairing) when its code is redeemed. */
    pairing: string;
    expires_at: Timestamp;
    /** How many seconds the code lives from this reply: a client counts down from when the reply came, so a clock that differs from the daemon's cannot cut it short. */
    expires_in_s: number;
    /** The fingerprint of the door's self-made certificate, which a client pins; empty on a plain door and on Tailscale's own certificate, which is verified the normal way. */
    fingerprint: string;
    /** The pairing link, what the QR carries: http(s)://host:port/#pair=code, with &fp= the fingerprint on a self-made certificate. https on the Tailscale name when the tailnet has HTTPS (no fingerprint), http on it otherwise; a Wi-Fi door's link is for a Mac's app, which pins the fingerprint, as a Wi-Fi door serves no web page. */
    web_link: string;
    /** Whether web_link carries the relay for a device on another network: nk, the master's public key; tk, a one-time ticket for the relay; as, the account server when it is not Handline's own. The code then also redeems through the relay. */
    relay?: boolean;
  } };
  "device.redeem": { params: {
  code: string;
  name: string;
  /** What the client is: ios, android, web, desktop, or mac or server for a machine that lends itself, kept as Device.kind. Any other value is kept as null, so a newer client still pairs. */
  kind?: string;
  /** The machine's node id: required with kind mac or server, refused with any other. The device comes with that machine's node row, On. */
  node?: string;
  /** A one-way fingerprint of the machine's hardware id, the same for every home on it: with node, it finds the machine again when it joins from a new home. Ignored without node, and kept as none when it is not 1 to 64 letters, digits, - or _. */
  machine?: string;
  replaces?: string;
  enc_pub?: string;
  request_id: RequestId;
}; result: Accepted & {
    token: string;
    device: string;
    /** The node the machine is in this cluster, which it takes as its node id: another than the one it sent when it joined again from a new home. Null for a device that is no machine. */
    node?: unknown;
    /** The device's place on the relay, when the master is signed in at the account server; a machine (node) is answered one only when it joins over the relay: server, the account server; device, the device's id there; key, its device key, only when made now, which the device keeps where no agent reads it; owner, whether it is an owner machine; keys, the public keys (base64url X25519) of the cluster's owner machines, any of which the device takes as its master over the relay. */
    relay?: unknown;
  } };
  "signin.status": { params: {
  wait_s?: number;
}; result: {
    signed_in: boolean;
    /** The account's email, on the machine that signed in. */
    email: unknown;
    /** Whether this machine is an owner machine of the account's cluster, which keeps the master on the relay. */
    owner: boolean;
    /** A sign-in waiting for the person: they open verify_url on any screen, check user_code and press Sign in. */
    pending: unknown;
    /** Why the last sign-in did not finish. */
    error: unknown;
  } };
  "signin.start": { params: {
  code?: string;
  code_verifier?: string;
  request_id: RequestId;
}; result: {
    signed_in: boolean;
    /** The account's email, on the machine that signed in. */
    email: unknown;
    /** Whether this machine is an owner machine of the account's cluster, which keeps the master on the relay. */
    owner: boolean;
    /** A sign-in waiting for the person: they open verify_url on any screen, check user_code and press Sign in. */
    pending: unknown;
    /** Why the last sign-in did not finish. */
    error: unknown;
  } };
  "signin.out": { params: {
  request_id: RequestId;
}; result: Accepted };
  "device.relay": { params: {
  enc_pub: string;
  renew?: boolean;
  request_id: RequestId;
}; result: {
    /** The device's place on the relay, when the master is signed in at the account server: server, the account server; device, the device's id there; key, its device key, only when made now, which the device keeps where no agent reads it; owner, whether it is an owner machine; keys, the public keys (base64url X25519) of the cluster's owner machines, any of which the device takes as its master over the relay. */
    relay: unknown;
  } };
  "device.revoke": { params: {
  device: string;
  request_id: RequestId;
}; result: Accepted };
  "device.update": { params: {
  /** The device's id, or its name when one device has it. */
  device: string;
  request_id: RequestId;
}; result: Accepted };
  "devices.update_all": { params: {
  request_id: RequestId;
}; result: {
    /** The machines whose update was handed over. */
    updated: {
      device: string;
      name: string;
      /** The master's own machine: its app was asked to install the cluster's newest. */
      master: boolean;
    }[];
    /** The machines that did not take it, and why, as device.update refuses. */
    refused: {
      device: string;
      name: string;
      reason: string;
    }[];
  } };
  "app.state": { params: {
  version: string;
  /** The newer version its update channel has downloaded; '' or absent for none. */
  ready?: string;
  /** The update channel it uses (stable, nightly or canary); '' or absent for a build that reads no updates. */
  channel?: string;
  /** Its build's own update channel, the one it uses with none picked; '' or absent as channel. */
  own?: string;
  /** How much of its update download is done, in percent, while it downloads or holds a downloaded update; absent otherwise. */
  progress?: number;
}; result: { [key: string]: unknown } };
  "device.make_master": { params: {
  device: string;
  request_id: RequestId;
}; result: Accepted };
  "device.rename": { params: {
  device: string;
  name: string;
  request_id: RequestId;
}; result: Accepted };
  "device.push_token": { params: {
  platform: "apns";
  token: string;
  /** An APNs token of a development build, which goes to Apple's sandbox host. Default false. */
  sandbox?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "device.notices": { params: {
  waiting?: boolean;
  replies?: boolean;
  request_id: RequestId;
}; result: Accepted };
  "node.status": { params: { [key: string]: unknown }; result: {
    /** The master's node id and its number. */
    master: {
      id: string;
      number: number;
    };
    nodes: Node[];
    cluster: Cluster;
    /** The newest Handline release in the cluster when newer than the master's build, '' otherwise: the one the master's Mac app's channel has (app.state) and the one each lent Mac online runs. The master's own Update installs it, and the master's app installs it by itself once no window is open there. */
    newest: string;
    /** The cluster update an Update started (device.update, devices.update_all, from any machine): kept by the master, through its own restart, until every machine online at the press runs to. It ends with the ones that did not as failed: one that cannot take the build once the others are there, any other after 15 minutes; the last that gave up stays until the next press. null for none. nodes.changed is told at each change. */
    update: {
      /** The release it takes every machine to: the cluster's newest at the press. */
      to: string;
      started: string;
      /** It ended without every machine: failed names the ones that did not get there and why. An update every machine got through is gone. */
      ended: boolean;
      /** How many of its machines got to it. */
      done: number;
      /** Its machines: the master and each one online at the press. */
      total: number;
      /** How far it is, 0 to 100: each machine that got to it counts whole, each other by the most of its update download it told since the press. It never goes back: not when an app quits to install, a heartbeat tells none, or the master starts again. */
      pct: number;
      /** Each of its machines with its own share of pct: 0 until it tells a download, 100 once it has all of it or got there. Absent from a daemon that does not send it. */
      machines?: {
        node: string;
        pct: number;
      }[];
      failed: {
        node: string;
        name: string;
        reason: string;
      }[];
    } | null;
  } };
  "node.forward": { params: {
  /** The agent whose session made the call, as the runner proved it. */
  agent: string;
  method: string;
  /** The call's own params, request_id included for a write. */
  params?: { [key: string]: unknown };
  /** The client the agent's hello named on the runner (hl). */
  client?: string;
  /** The folder that hello was sent from. */
  cwd?: string;
}; result: { [key: string]: unknown } };
  "node.turn": { params: {
  /** The agent whose session is on that runner. */
  agent: string;
  /** The turn as the runner's tracker holds it: state (0 unknown, 1 working, 2 idle), at, doing, background, bg_known, settled, live (its session process is watched there), ended. */
  view: { [key: string]: unknown };
}; result: { [key: string]: unknown } };
  "node.macos_ask": { params: {
  /** The row as the runner's watcher holds it: ref (its id there), agent (empty when the asking process leads to no agent), command, since, ended, and asks, each with msg, service, name, state (waiting, allowed, denied, answered) and at. */
  row: { [key: string]: unknown };
}; result: { [key: string]: unknown } };
  "node.transcript": { params: {
  /** The agent whose session is on that runner. */
  agent: string;
  session: string;
  /** When the line was written, epoch seconds. */
  at: number;
  /** Each {kind, body} as transcript_events keeps it: text, tool_use, tool_result (its output already cut to 16 KiB). */
  rows: { [key: string]: unknown }[];
}; result: { [key: string]: unknown } };
  "node.heartbeat": { params: {
  /** The runner's Handline version, shown and used for its updates. */
  version: string;
  /** What the runner speaks on its link to the master; one whose wire is below the master's min_wire, or whose min_wire is above the master's wire, takes no new session. */
  wire?: number;
  /** The oldest wire the runner still serves. */
  min_wire?: number;
  /** Its GOOS/GOARCH (darwin/arm64): the master hands its own build only to a runner of the same. */
  platform?: string;
  /** The machine's boot: another one means it restarted. */
  boot?: string;
  /** cores, cpu_pct and agents_cpu_pct (what every process and its sessions' process trees use, in percent of the whole machine), ram_total, ram_free and agents_rss (what its sessions' process trees use), as the runner read them. cpu_pct and agents_cpu_pct are absent when the runner has no reading yet. */
  load?: { [key: string]: unknown };
  /** Each session it holds: agent and handle. */
  sessions?: { [key: string]: unknown }[];
  /** Each Claude account folder there logged in to an account: name, email, dir (its config dir, relative to the runner's home), reading (its newest usage reading: age_s, said_age_s (how long ago the vendor gave the figures, for a Codex account, whose CLI keeps them in its own files), and windows of minutes, pct and reset) and login_failed (its login was refused even after a real turn). */
  accounts?: { [key: string]: unknown }[];
  /** What it has for an agent's work: clis, mcp, xcode, simulators. */
  has?: { [key: string]: unknown };
  /** The machine runs on its battery now. */
  battery?: boolean;
  /** Where it would serve as master: addr (host:port) and fp (its certificate's sha256, "" for a plain door). The master keeps it on the node row; a machine with none is not made the master. */
  door?: { [key: string]: unknown };
  /** The board it set aside when it was master and a newer master outranked it: since (unix seconds) and master (the number that outranked it). */
  set_aside?: { [key: string]: unknown };
  /** Why it refused the master's build it was offered (a file whose sha256 is not the one named); its row says so in place of taking work. */
  build_refused?: string;
  /** What each folder the master's last answer listed (folders) is cloned from, by folder: its origin's URL with any password cut and, but over ssh, the user too; '' for none another machine can reach. A folder git could not read is left out. The master keeps them on the workspace, and a move off this machine while it is offline clones from them. */
  origins?: { [key: string]: string };
  /** The Mac app around this runner (a cluster engine's), as its shell wrote it: version, ready when a newer one is downloaded, channel (the update channel it uses) and own (its build's own); channel and own '' for a build that reads no updates or an app that quit. */
  app?: { [key: string]: unknown };
  /** Each agent with detached jobs (hl detach) recorded on this machine: the answer names those no longer agents (forget_jobs). */
  jobs?: string[];
}; result: {
    /** The agents of the sessions it holds that the master no longer places there: the runner pushes what each left to a rescue branch and stops it. */
    stop: string[];
    /** To one of the owner's machines only: each of the owner's machines with a door, in the order they joined: {node, addr, fp}. A runner keeps it and, once its master is gone, asks each of them who is master now. */
    doors?: { [key: string]: unknown }[];
    /** When the master wants it on its own build: it runs another version on the master's platform, and it is the owner's, or its row's Update was asked (device.update). version, and files: each {name, size, sum} (handlined and hl, sum their sha256). The runner reads each with node.build.read, checks it, keeps it under its home (build/, the newest only) and starts again on it; at a later start it runs the kept build while its master is on that version. Sessions there go on through the restart. */
    build?: { [key: string]: unknown };
    /** The folders (main and added) of the workspaces on this machine: the runner's next heartbeats say what each is cloned from (origins). */
    folders?: string[];
    /** Of the agents its heartbeat named with jobs, those that are no longer agents on the board (removed): the runner forgets their jobs, which then stop proving to be them. */
    forget_jobs?: string[];
    /** The cluster's name (SettingsValues.cluster_name), absent before it has one: the runner keeps it with its master, and the mark it leaves once the master no longer knows its device names it. */
    cluster?: string;
    /** To a machine whose Mac app reads updates, while the master runs a release: version, the master's release, which the app runs when it runs an older one (an app ahead of the master stays, and the master goes up to it); install, when the app runs an older one: now (its row's Update, device.update, or a cluster update on that release), idle (the owner's Mac, once no Handline window is open there), or none (it waits for an Update); newer, the version the master's own Update installs, which a person's Update on that Mac asks of the master (devices.update_all); updating, the version a cluster update under way takes every machine to, '' for none: the app shows its update under way until it runs it. The app starts again on it; sessions there go on. */
    app_update?: { [key: string]: unknown };
  } };
  "node.tokens": { params: {
  /** The account's name on that runner. */
  account: string;
  /** Each call as the token log reads it: session, req, ts, model, cwd, side and tokens {inp, cc, cr, out, thinking, cc1h}. */
  calls: { [key: string]: unknown }[];
}; result: { [key: string]: unknown } };
  "node.copy.pull": { params: {
  /** The snapshot its copy restores from: {path, size}; none before its first has arrived. */
  snapshot?: { [key: string]: unknown };
  /** The last transaction its snapshot and the changes after it restore to. */
  upto?: number;
  /** The files it is still receiving, with the bytes it has: {path, size}. */
  parts?: { [key: string]: unknown }[];
}; result: {
    /** Pieces of the files it lacks, at most 512 KiB of data in all: {path, size, offset, data}; a file's last piece carries its sha256 sum, which the runner checks before it renames the file in. */
    send: { [key: string]: unknown }[];
    /** More data waits: pull again. */
    more: boolean;
  } };
  "node.build.read": { params: {
  name: "handlined" | "hl";
  offset: number;
}; result: {
    /** Up to 512 KiB of the file from offset; empty past its end. */
    data: string;
  } };
  "node.promote": { params: { [key: string]: unknown }; result: {
    /** The master number this machine takes. */
    number: number;
    /** The master was reached and handed over, so nothing was lost; false: this machine took over from its copy, and what the master wrote after the copy's last pull is lost. */
    handed_over: boolean;
  } };
  "node.handover": { params: { [key: string]: unknown }; result: {
    /** The master number the runner takes. */
    number: number;
  } };
  "node.launch": { params: {
  /** The agent whose session asks, as the runner proved it. */
  agent: string;
  /** session.launch_prepare's own params, as hl launch sent them on the runner. */
  params?: { [key: string]: unknown };
}; result: {
    argv: string[];
    env: string[];
    warnings: string[];
    files: { [key: string]: unknown }[];
    shipped: string[];
    agent_dir: string;
    memory_dir?: string;
  } };
  "node.agent_files": { params: {
  /** The agent whose session wrote them, as the runner proved it. */
  agent: string;
  /** Each {path under the agent's folder, data in base64, mode}, memory/<file> under the memory folder its launch named (memory_dir); a piece of a file too big for one message adds offset and size, the whole file's. */
  files?: { [key: string]: unknown }[];
  /** Paths under the agent's folder it removed. */
  deleted?: string[];
}; result: Accepted };
  "traffic.get": { params: {
  /** How many days back (7 when absent). */
  days?: number;
}; result: {
    days: number;
    /** The start of the first hour counted in the window; null when nothing was. */
    since: string | null;
    rows: {
      /** The kind of device on the other end: another machine of the cluster, an app window (desktop or web), a phone, one that named no kind (or a connection before its hello); all is every kind together, its peak the cluster's own. */
      device: "computer" | "app" | "phone" | "other" | "all";
      /** screen: the live screens (screen_frame, a screen's attach, detach, input, take, close, act and status, webtab.*, and their answers) and the agents' web pages (/port, counted on both legs when another machine serves the page), which never cross the relay; rest: everything else, screen shots and pictures included. */
      traffic: "screen" | "rest";
      /** Messages the device sent. */
      msgs_in: number;
      /** Messages sent to the device. */
      msgs_out: number;
      bytes_in: number;
      bytes_out: number;
      /** The most bytes, in and out, of one second in any hour read. */
      peak_bps: number;
    }[];
  } };
}

export const DEVICES_METHODS: { [K in keyof DevicesMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "devices.list": { role: "member", callers: null, write: false, since: 1 },
  "device.pair": { role: "member", callers: null, write: true, since: 1 },
  "device.redeem": { role: "anonymous", callers: null, write: true, since: 1 },
  "signin.status": { role: "owner", callers: null, write: false, since: 1 },
  "signin.start": { role: "owner", callers: null, write: true, since: 1 },
  "signin.out": { role: "owner", callers: null, write: true, since: 1 },
  "device.relay": { role: "member", callers: null, write: true, since: 1 },
  "device.revoke": { role: "member", callers: null, write: true, since: 1 },
  "device.update": { role: "agent", callers: null, write: true, since: 1 },
  "devices.update_all": { role: "agent", callers: null, write: true, since: 1 },
  "app.state": { role: "owner", callers: null, write: false, since: 1 },
  "device.make_master": { role: "owner", callers: null, write: true, since: 1 },
  "device.rename": { role: "owner", callers: null, write: true, since: 1 },
  "device.push_token": { role: "member", callers: null, write: true, since: 1 },
  "device.notices": { role: "member", callers: null, write: true, since: 1 },
  "node.status": { role: "agent", callers: null, write: false, since: 1 },
  "node.forward": { role: "member", callers: null, write: false, since: 1 },
  "node.turn": { role: "member", callers: null, write: false, since: 1 },
  "node.macos_ask": { role: "member", callers: null, write: false, since: 1 },
  "node.transcript": { role: "member", callers: null, write: false, since: 1 },
  "node.heartbeat": { role: "member", callers: null, write: false, since: 1 },
  "node.tokens": { role: "member", callers: null, write: false, since: 1 },
  "node.copy.pull": { role: "member", callers: null, write: false, since: 1 },
  "node.build.read": { role: "member", callers: null, write: false, since: 1 },
  "node.promote": { role: "owner", callers: null, write: false, since: 1 },
  "node.handover": { role: "member", callers: null, write: false, since: 1 },
  "node.launch": { role: "owner", callers: null, write: false, since: 1 },
  "node.agent_files": { role: "owner", callers: null, write: false, since: 1 },
  "traffic.get": { role: "agent", callers: null, write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const DEVICES_APP_CACHE: { [K in "devices.list" | "signin.status" | "app.state" | "node.status" | "node.forward" | "node.turn" | "node.macos_ask" | "node.transcript" | "node.heartbeat" | "node.tokens" | "node.copy.pull" | "node.build.read" | "node.promote" | "node.handover" | "node.launch" | "node.agent_files" | "traffic.get"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "devices.list": {"resource": "devices", "feed": "devices"},
  "signin.status": {"resource": "signin", "feed": null},
  "app.state": false,
  "node.status": {"resource": "nodes", "feed": "nodes"},
  "node.forward": false,
  "node.turn": false,
  "node.macos_ask": false,
  "node.transcript": false,
  "node.heartbeat": false,
  "node.tokens": false,
  "node.copy.pull": false,
  "node.build.read": false,
  "node.promote": false,
  "node.handover": false,
  "node.launch": false,
  "node.agent_files": false,
  "traffic.get": false,
};

/** x-app-write of each write (x-app in core.json). */
export const DEVICES_APP_WRITES: { [K in "device.pair" | "device.redeem" | "signin.start" | "signin.out" | "device.relay" | "device.revoke" | "device.update" | "devices.update_all" | "device.make_master" | "device.rename" | "device.push_token" | "device.notices"]: { kind: WriteKind; label: string } | false } = {
  "device.pair": {"kind": "decided", "label": "pair"},
  "device.redeem": false,
  "signin.start": {"kind": "decided", "label": "sign in"},
  "signin.out": {"kind": "decided", "label": "sign out"},
  "device.relay": false,
  "device.revoke": {"kind": "decided", "label": "revoke"},
  "device.update": {"kind": "decided", "label": "update"},
  "devices.update_all": {"kind": "decided", "label": "update all"},
  "device.make_master": {"kind": "decided", "label": "make master"},
  "device.rename": {"kind": "authored", "label": "rename"},
  "device.push_token": false,
  "device.notices": {"kind": "authored", "label": "save"},
};
