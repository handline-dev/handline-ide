// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, AccountRef, AgentRef, Cluster, LastAction, NodeRef, PersonRef, RequestId, Role, Timestamp, Topic, WorkspaceRef, WriteKind } from './core.ts';

export type DeviceApprovalGrant = {
  accepted: true;
  token: string;
  device: string;
  node: unknown;
  login_owner?: string;
  relay: {
    server: string;
    device: string;
    key?: string;
    owner?: boolean;
    keys: string[];
  };
};

export type DeviceAsk = {
  id: string;
  name: string;
  /** The requesting Mac's Handline account email as listed by the account server. */
  email: string;
  /** Ended covers expiry, the requesting Mac leaving or changing, and an approval that could not complete. */
  state: "waiting" | "approved" | "refused" | "ended";
  /** When the wait ends while waiting, or when the request settled. */
  at: Timestamp;
  /** Present only while waiting. The six digits to compare with the new Mac, including leading zeroes. */
  code?: string;
};

export type Device = {
  /** As node.status's for the machine this device is; absent for a device that is no machine or has none. */
  last_action?: LastAction;
  id: string;
  name: string;
  /** The role of the device's person, which it acts with. */
  role: "owner" | "member";
  person?: PersonRef | null;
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
  /** What was asked and answered of this machine's Share. It takes effect only once approved: until then it takes nobody else's work, and a machine other than the main computer keeps no copy and cannot be made the main one. null when nothing was asked or its Share was turned off. Absent on a device that is no machine or a daemon that does not serve it. */
  share_approval?: {
    state: "waiting" | "approved" | "refused";
    /** Who put it there: the person asking while it waits, else the owner who answered. */
    by: PersonRef;
    at: Timestamp;
  } | null;
  /** In devices.list only: the controls the caller may use on this device. switch is setting the machine's share and limits. A device is its own person's and their agents' (one paired before people had keys is the first owner's); any owner and their agents also update the main computer, and an owner removes any device but the main computer. Absent in events and on a daemon that does not serve it. */
  may?: ("update" | "switch" | "rename" | "make_main" | "remove")[];
  /** The phone's own notice settings (device.notices) and how they stand now; each has a default until the phone sets it. level: which kinds are sent (everything; needs_me, all but done; nothing; custom, the kinds listed). every: minutes a notice is held for one batch notice, 0 for right away. quiet_days and quiet_hours (in tz, the phone's IANA zone) hold notices until they end. next_at: when a notice opening now would be shown (unix seconds), null when it goes at once. held: how many notices are kept for the next batch. Absent on a daemon that does not serve it. The settings after replies are absent on a daemon older than they are. */
  notices?: {
    replies: boolean;
    level?: "everything" | "needs_me" | "nothing" | "custom";
    kinds?: ("allow" | "decide" | "review" | "by_hand" | "done")[];
    every?: 0 | 30 | 45 | 60 | 120 | 180;
    quiet_days?: number[];
    quiet_hours?: {
      on: boolean;
      /** HH:MM */
      from: string;
      /** HH:MM */
      to: string;
    };
    tz?: string;
    next_at?: unknown;
    held?: number;
  };
};

/** A machine of this master: its own, and the ones people lend it. */
export type Node = {
  /** The machine's node id (DaemonStatus.machine.id on that machine). */
  id: NodeRef;
  /** The key of the person whose machine it is. */
  person: PersonRef | null;
  /** The machine's name, as it calls itself. */
  name: string;
  /** Whether this machine can install each vendor's missing CLI. Absent when its runner has not reported the capability. */
  cli_installs?: { [key: string]: boolean };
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
  /** Always true: a machine has no On or Off. Apps from before the switch was removed read it. */
  on: boolean;
  /** What stops agents starting there, by the same check that places them, beyond its link: one row a reason (on an account row, one for each account and cause, and with cause rule for each workspace), with the agents it stops. The one that stops every agent first, then those a person must fix, then those that pass by themselves. An agent with a session open is not counted. Apart from the copy row, which any machine holding work not copied yet has, empty for a machine not heard from and for a machine other than the master with no workspace on it (workspaces 0), where no agent starts. */
  blockers: {
    /** What stops them, which the app pairs with its fix: login, no login of their vendor there, or one it refused; cli, their CLI is not installed there; cli_old, their CLI there is too old for their model and another machine has a newer one that offers it (device.update_cli); version, it runs another Handline version than the master; copy, commits made there are only on that machine until it can be copied from (it is offline, on the relay, or held on cellular data or Low Data Mode); account, none of the accounts they may use can start there; load, it is at its CPU limit or under memory pressure; moving, their workspace is moving to another machine. */
    kind: "login" | "cli" | "version" | "copy" | "account" | "load" | "moving" | "cli_old";
    /** The reason in a few words. */
    text: string;
    /** More of the reason when there is any: when commits held there are copied, the versions of another build, what keeps the agents off `account`, the model a `cli_old` CLI cannot run. */
    detail?: string;
    /** The vendor whose login is missing or refused, or whose CLI is not installed or too old; on a login, cli or cli_old row only. */
    vendor?: string;
    /** For cli_old, whether this machine can update the tool from Handline. Absent when the machine has not reported it. */
    can_update?: boolean;
    /** The latest visible CLI update action for this machine and vendor; absent when there is none. */
    update_action?: LastAction;
    /** The account `detail` is about (accounts.list name): the agents' pinned one, else the one nearest to starting there. On an account or cli_old row only, left out when none of theirs is known there. */
    account?: AccountRef;
    /** What keeps the agents off `account`, which the app picks the row's link by: paused; pinned_paused, the agents are pinned to it and it is paused; other_person, another person's; rule, left out by the accounts rule of `workspace`; no_credits, no usage credits for their model; no_model, the account's model list on that machine lacks their model. On an account or cli_old row only, left out for any other cause. */
    cause?: "paused" | "pinned_paused" | "other_person" | "rule" | "no_credits" | "no_model";
    /** The key of the workspace whose accounts rule leaves `account` out; on an account row with cause rule only. */
    workspace?: WorkspaceRef;
    /** The keys of the agents it stops; empty for copy, which stops none. */
    agents?: AgentRef[];
    /** No agent of the team can start there. At most one row has it, the first. */
    all?: boolean;
  }[];
  /** How many workspaces are on it (workspace.move): agents start only on their workspace's machine, so a machine with none runs no agent. The master's own row also counts those named on no machine. */
  workspaces: number;
  /** The paired device (devices.list id) it is; null before it has one. */
  device?: string | null;
  /** The machine's CPU limit, in percent of the whole machine (the cpu_limit_pct setting): at it no new session starts there; on the master's own row new sessions start to go to other machines with room. A machine its person set no limit for reads 90, the default; null only from an older daemon. */
  cpu_limit_pct?: (25 | 50 | 75 | 90) | null;
  /** Where the device comes for its person's tasks: standby, together (the default), or solo. Absent from an older daemon. */
  own_tasks?: "standby" | "together" | "solo";
  /** Its link to the main computer is the relay now: the board's copy, the commits of tasks and live screens do not cross it, whatever its settings. false for the master's own row and while offline. */
  relayed?: boolean;
  /** The mark on its network now, by the system's own word: cellular (a phone's hotspot or tether) or low_data (Low Data Mode, on a network not marked cellular); null for neither, while offline, and for the master's own row, which nothing limits. */
  metered?: ("cellular" | "low_data") | null;
  /** Whether the limit holds while metered is set (the cellular_limit setting, on by default): the board's copy and the commits of tasks wait. */
  cellular_limit?: boolean;
  /** How busy the machine was over the last hour: the mean of each minute's CPU use of every process, in percent of the whole machine. A minute it was offline counts for nothing. null when nothing was read in the hour. */
  cpu_hour_pct?: number | null;
  /** Its memory in use now, in percent. null while offline or not measured. */
  mem_pct?: number | null;
  /** It runs on its battery now; null before its first heartbeat since the master started. */
  battery?: boolean | null;
  /** Its Handline version: the master's own row the master's, a lent machine's from its newest heartbeat (null before its first since the master started). One not the master row's takes no work until it runs the master's build (by itself once idle and its app allows it, or at its Update, device.update). */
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
    keys: AgentRef[];
  } | null;
  /** The version its Update (device.update) installs: the master's build on another machine that can take it, else the version its Mac app has ready; on the master's own the team's newest (newest). null when it runs the newest it can take. */
  update_to?: string | null;
  /** Its Mac app's update in progress, null when none runs. The app's own report when it gives one (app.state's update on the master's own, node.heartbeat's app.update on another). From the moment device.update is asked the machine is held as updating, phase preparing while the app says nothing, its fraction never below one said before in the hold, until it is heard on another daemon or app version than it ran (one that asked its app for a release: until daemon and app both run that release; an app not heard, as one quitting to install, does not). That hold also ends when the app reports an update in progress and then reports none on the same version, when the Update is refused and no other Update of the machine was accepted, or 20 minutes pass. A report counts only while the machine is online. */
  updating: AppUpdating | null;
  /** The machine's last Update (kind update) or make-main (make_main) that is not dismissed; absent before the first. An update ends done when the machine is heard on another version (one that asked its app for a release: once daemon and app both run it), and failed, with why, when its app stopped updating, or it did not come back in 20 minutes; a make-main ends done on the machine that took over, and failed when it refused or did not take over. */
  last_action?: LastAction;
  /** Its copy of the board: when it last held all of the master's; null for a machine that keeps none (another person's, or one that has not pulled). Not on the master's own row. */
  copy?: {
    matched_at: Timestamp;
    /** Seconds since its copy last held all of the master's. */
    behind_s: number;
  } | null;
  /** Whether its Share is in force: set to share (the share setting) and approved by an owner. Every caller reads it of every machine. Absent on a daemon that does not serve it. */
  shared?: boolean;
  /** Sessions running on this machine whose person it no longer shares with (its Share, read as the launch check reads it). Narrowing the Share stops none of them; node.sessions.stop takes them back. On the master's own machine too: its sessions are stopped as a runner's are. */
  unshared_sessions?: {
    /** The key of the agent whose session it is. */
    agent: AgentRef;
    /** The key of the person it runs for (its owner). */
    person: PersonRef;
    /** The task it works on, null for none. */
    task: number | null;
    /** When its session opened. */
    since: Timestamp;
  }[];
};

/** A Mac app's update in progress: preparing (asked, not yet downloading), downloading, installing (the download being checked) or restarting, in that order; fraction is how far that phase is, 0 to 1, when known. A restarting one says 1, the download behind it. */
export type AppUpdating = {
  phase: "preparing" | "downloading" | "installing" | "restarting";
  fraction?: number;
};

export type DataCopy = {
  /** The machine that holds the copy. */
  node: NodeRef;
  /** It is the master: the copy everything else follows. */
  main: boolean;
  /** live: the master itself, or level with it; behind: following, `behind_s` seconds late; paused: the daemon holds the copy on its own while the link is the relay, or while the limit on cellular data holds the machine (`why` cellular, in Low Data Mode too: Node.metered says which); stopped: it has not followed since `since`. */
  state: "live" | "behind" | "paused" | "stopped";
  /** Seconds late, with state behind. */
  behind_s?: number;
  /** Since when the copy has been stopped or paused, an ISO time. */
  since?: string | null;
  /** Its Handline cannot open the board's format: it does not take over, by itself or by Make main, until it is updated. Absent otherwise. */
  update_needed?: boolean;
  /** What paused it. */
  why?: "relay" | "cellular" | null;
};

export type DataFolder = {
  /** The folder's name. */
  folder: string;
  /** How many places hold its code: its machine, and GitHub when it has a repo. */
  copies: number;
  /** The GitHub repo, owner/name; null when it has none. */
  repo: string | null;
  /** Branches that are on its machine and not on GitHub; 0 with no repo (the whole of it is only here). */
  branches_only_here: number;
};

export type DataWorkspace = {
  workspace: WorkspaceRef;
  /** The machine its folders are on. */
  node: NodeRef;
  /** Each folder of the workspace, as workspaces.list folders. */
  folders: DataFolder[];
};

export interface DevicesMethods {
  "device.ask": { params: {
  /** How this Mac is listed. */
  name: string;
  /** The Mac's node ID. */
  node: string;
  /** The Mac's machine ID, as in device.redeem. */
  machine?: string;
  /** SHA-256 of the new Mac's 32-byte nonce, in unpadded base64url. */
  commitment: string;
  request_id: RequestId;
}; result: {
    ask: string;
    /** The main computer's 32-byte nonce in unpadded base64url. */
    challenge: string;
    expires_at: Timestamp;
    approvers: {
      /** A device's display name. */
      name: string;
      /** The paired device's kind, as in devices.list, or empty when unknown. The app uses it to show devices whose app can present approvals. */
      kind: string;
    }[];
  } };
  "device.ask_reveal": { params: {
  /** The ID device.ask answered on this connection. */
  ask: string;
  /** The exact challenge answered by device.ask. */
  challenge: string;
  /** The new Mac's 32-byte nonce in unpadded base64url. */
  nonce: string;
  request_id: RequestId;
}; result: Accepted };
  "device.ask_wait": { params: {
  /** The ID device.ask answered on this connection. */
  ask: string;
}; result: {
    state: "approved";
    grant: DeviceApprovalGrant;
  } | {
    state: "refused" | "expired" | "ended";
  } };
  "device.asks": { params: { [key: string]: unknown }; result: {
    asks: DeviceAsk[];
  } };
  "device.ask_decide": { params: {
  /** The pending approval's ID from device.asks. */
  ask: string;
  approve: boolean;
  request_id: RequestId;
}; result: Accepted };
  "devices.list": { params: { [key: string]: unknown }; result: {
    devices: Device[];
    /** The last pairing (kind pair) that is not dismissed: a code device.pair made, running while it waits for a device, done when one joined, failed with why when the device or the main computer refused it or the code ran out. device.pairing_changed says it changed. */
    last_pairing?: LastAction;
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
    /** Every door of this machine the link names, host:port each, the one it leads with first: its other Wi-Fi and wired addresses, its name.local and its Tailscale name and IP, each that is served as the first is. web_link carries the others as a= parameters. A joining machine dials them all at once and keeps the one whose certificate is the fingerprint; the order is a hint only. A client may offer the QR whenever one of them is an address it can use. */
    candidates?: string[];
  } };
  "device.redeem": { params: {
  code: string;
  name: string;
  /** What the client is: ios, android, web, desktop, or mac or server for a machine that lends itself, kept as Device.kind. Any other value is kept as null, so a newer client still pairs. */
  kind?: string;
  /** The machine's node id: required with kind mac or server, refused with any other. The device comes with that machine's node row. */
  node?: string;
  /** A one-way fingerprint of the machine's hardware id, the same for every home on it: with node, it finds the machine again when it joins from a new home. Ignored without node, and kept as none when it is not 1 to 64 letters, digits, - or _. */
  machine?: string;
  replaces?: string;
  enc_pub?: string;
  request_id: RequestId;
}; result: Accepted & {
    token: string;
    device: string;
    /** The node the machine is in this team, which it takes as its node id: another than the one it sent when it joined again from a new home. Null for a device that is no machine. */
    node?: unknown;
    /** For a machine, the ownership key of its person's Handline sign-in, or an empty string when unknown. The runner compares it with the Mac's own key to choose which local AI login folders to use. */
    login_owner?: string;
    /** The device's place on the relay, when the master is signed in at the account server; a machine (node) is answered one only when it joins over the relay: server, the account server; device, the device's id there; key, its device key, only when made now, which the device keeps where no agent reads it; owner, whether it is an owner machine; keys, the public keys (base64url X25519) of this master and of the owner machines it paired, any of which the device takes as its master over the relay; an owner registration the account server lists that this master did not pair is left out. */
    relay?: unknown;
  } };
  "device.redeem_failed": { params: {
  code: string;
  /** Why the device could not join, as a person reads it; cut to 300 characters. */
  reason: string;
  request_id: RequestId;
}; result: Accepted };
  "signin.status": { params: {
  wait_s?: number;
}; result: {
    /** state is signed_in or refused, which an app that predates state reads. Read state. */
    signed_in: boolean;
    /** Where the sign-in stands: waiting for the person to approve a device code, refused by the account server for reason, or signing_out while the server has yet to take this machine off. */
    state: "signed_out" | "waiting" | "signed_in" | "refused" | "signing_out";
    /** Why it is refused: ended, the key is gone and only a new sign-in helps; suspended, the server may take the same key again. ended also while waiting to sign in again after that. null otherwise. */
    reason: "ended" | "suspended" | null;
    /** The account's email, on the machine that signed in; kept while waiting, refused and signing_out. */
    email: unknown;
    /** The sign-in it went through; null when the account server did not say. */
    provider: "google" | "github" | null;
    /** Whether this machine is an owner machine of the account's team, which keeps the master on the relay. */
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
    /** state is signed_in or refused, which an app that predates state reads. Read state. */
    signed_in: boolean;
    /** Where the sign-in stands: waiting for the person to approve a device code, refused by the account server for reason, or signing_out while the server has yet to take this machine off. */
    state: "signed_out" | "waiting" | "signed_in" | "refused" | "signing_out";
    /** Why it is refused: ended, the key is gone and only a new sign-in helps; suspended, the server may take the same key again. ended also while waiting to sign in again after that. null otherwise. */
    reason: "ended" | "suspended" | null;
    /** The account's email, on the machine that signed in; kept while waiting, refused and signing_out. */
    email: unknown;
    /** The sign-in it went through; null when the account server did not say. */
    provider: "google" | "github" | null;
    /** Whether this machine is an owner machine of the account's team, which keeps the master on the relay. */
    owner: boolean;
    /** A sign-in waiting for the person: they open verify_url on any screen, check user_code and press Sign in. */
    pending: unknown;
    /** Why the last sign-in did not finish. */
    error: unknown;
  } };
  "signin.cancel": { params: {
  request_id: RequestId;
}; result: {
    /** Whether a pending attempt was cancelled. */
    accepted: boolean;
    /** True when repeating a request_id returns its earlier reply. */
    replayed?: boolean;
  } };
  "signin.out": { params: {
  request_id: RequestId;
}; result: Accepted };
  "device.relay": { params: {
  enc_pub: string;
  renew?: boolean;
  request_id: RequestId;
}; result: {
    /** The device's place on the relay, when the master is signed in at the account server: server, the account server; device, the device's id there; key, its device key, only when made now, which the device keeps where no agent reads it; owner, whether it is an owner machine; keys, the public keys (base64url X25519) of this master and of the owner machines it paired, any of which the device takes as its master over the relay; an owner registration the account server lists that this master did not pair is left out. */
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
  "device.update_cli": { params: {
  /** The device's id, its unique name, or its node id. */
  device: string;
  /** The vendor's name, claude or codex. */
  vendor: string;
  request_id: RequestId;
}; result: {
    accepted: boolean;
    action: LastAction;
  } };
  "device.install_cli": { params: {
  /** The device's id, its unique name, or its node id as LoginNeed.machine names it. */
  device: string;
  /** The vendor's name, claude or codex. */
  vendor: string;
  request_id: RequestId;
}; result: {
    accepted: boolean;
    action: LastAction;
  } };
  "device.cli_update": { params: {
  /** The device's id, its unique name, or its node id. */
  device: string;
  /** The vendor's name, claude or codex. */
  vendor: string;
}; result: {
    action: LastAction | null;
    command: string;
    output: string;
  } };
  "app.state": { params: {
  version: string;
  /** The newer version its update channel has downloaded; '' or absent for none. */
  ready?: string;
  /** The update channel it uses (stable, nightly or canary); '' or absent for a build that reads no updates. */
  channel?: string;
  /** Its build's own update channel, the one it uses with none picked; '' or absent as channel. */
  own?: string;
  /** Its update in progress; absent when none runs. */
  update?: AppUpdating;
}; result: { [key: string]: unknown } };
  "device.share_asks": { params: { [key: string]: unknown }; result: {
    asks: {
      device: string;
      name: string;
      /** Whose device it is: who asked. */
      person: PersonRef;
      at: Timestamp;
    }[];
  } };
  "device.share_decide": { params: {
  device: string;
  approve: boolean;
  request_id: RequestId;
}; result: Accepted };
  "device.make_master": { params: {
  device: string;
  stop_sharing?: boolean;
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
  /** The device's hybrid post-quantum public key (X-Wing: X25519 with ML-KEM-768, base64url, 1216 bytes) that its notices are sealed for. Without it the notices are sealed for its X25519 key; each call replaces what the one before gave. */
  seal_pub?: string;
  request_id: RequestId;
}; result: Accepted };
  "device.notices": { params: {
  level?: "everything" | "needs_me" | "nothing" | "custom";
  kinds?: ("allow" | "decide" | "review" | "by_hand" | "done")[];
  every?: 0 | 30 | 45 | 60 | 120 | 180;
  quiet_days?: number[];
  quiet_hours?: {
    on: boolean;
    /** HH:MM */
    from: string;
    /** HH:MM */
    to: string;
  };
  tz?: string;
  replies?: boolean;
  request_id: RequestId;
}; result: {
    accepted: boolean;
    /** How many notices are kept for the phone's next batch now. */
    held: number;
  } };
  "node.status": { params: { [key: string]: unknown }; result: {
    /** The master's node id and its number. */
    master: {
      id: NodeRef;
      number: number;
    };
    nodes: Node[];
    cluster: Cluster;
    /** The newest Handline release in the team when newer than the master's build, '' otherwise: the one the master's Mac app's channel has (app.state) and the one each lent Mac online runs. The master's own Update installs it, and the master's app installs it by itself once no window is open there. */
    newest: string;
  } };
  "node.sessions.stop": { params: {
  node: NodeRef;
  agents: AgentRef[];
  request_id: RequestId;
}; result: {
    /** The agents whose session was taken back now; one already ended is not listed. */
    taken: AgentRef[];
  } };
  "node.unshared_preview": { params: {
  node: NodeRef;
  /** The Share to read the sessions under: the values of the share setting. */
  share: "off" | "team";
}; result: {
    /** Oldest first; empty when none would be left. */
    sessions: {
      /** The key of the agent whose session it is. */
      agent: AgentRef;
      /** The key of the person it runs for (its owner). */
      person: PersonRef;
      /** The task it works on, null for none. */
      task: number | null;
      /** When its session opened. */
      since: Timestamp;
    }[];
  } };
  "node.own_tasks_preview": { params: {
  node: NodeRef;
  value: "standby" | "together" | "solo";
}; result: {
    moves: {
      agent: AgentRef;
      to: NodeRef | null;
    }[];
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
  /** cores, cpu_pct and agents_cpu_pct (what every process and its sessions' process trees use, in percent of the whole machine), ram_total, ram_free and agents_rss (what its sessions' process trees use), and mem_pressure (macOS's memory pressure level: 1 normal, 2 warning, 4 critical; absent off macOS), as the runner read them. cpu_pct and agents_cpu_pct are absent when the runner has no reading yet. */
  load?: { [key: string]: unknown };
  /** Each session it holds: agent and handle. */
  sessions?: { [key: string]: unknown }[];
  /** Each Claude account folder there logged in to an account: name, email, dir (its config dir, relative to the runner's home), reading (its newest usage reading: age_s, said_age_s (how long ago the vendor gave the figures, for a Codex account, whose CLI keeps them in its own files), windows of minutes, pct and reset, and plan (the plan a Codex account's CLI named with them, absent when none)) and login_failed (its login was refused even after a real turn). */
  accounts?: { [key: string]: unknown }[];
  /** What it has for an agent's work: clis, cli_versions, cli_updates (whether each installed CLI can be updated here), cli_installs (whether each vendor's missing CLI can be installed here; absent on older devices), mcp, xcode, simulators. */
  has?: { [key: string]: unknown };
  /** The machine runs on its battery now. */
  battery?: boolean;
  /** The network is cellular data or in Low Data Mode: unless its person turned the limit off (the cellular_limit setting), the machine is sent no copy. */
  metered?: boolean;
  /** With metered: the only mark is Low Data Mode, not cellular data. */
  low_data?: boolean;
  /** Where it would serve as master: addr (host:port) and fp (its certificate's sha256, "" for a plain door). The master keeps it on the node row; a machine with none is not made the master. */
  door?: { [key: string]: unknown };
  /** The board it set aside when it was master and a newer master outranked it: since (unix seconds) and master (the number that outranked it). */
  set_aside?: { [key: string]: unknown };
  /** A take over of this machine's that did not finish: at (unix seconds) and why. Sent until a heartbeat is answered. */
  take_over_failed?: { [key: string]: unknown };
  /** Why it refused the master's build it was offered (a file whose sha256 is not the one named); its row says so in place of taking work. */
  build_refused?: string;
  /** What each folder the master's last answer listed (folders) is cloned from, by folder: its origin's URL with any password cut and, but over ssh, the user too; '' for none another machine can reach. A folder git could not read is left out. The master keeps them on the workspace, and a move off this machine while it is offline clones from them. */
  origins?: { [key: string]: string };
  /** The Mac app around this runner (a team engine's), as its shell wrote it: version, ready when a newer one is downloaded, channel (the update channel it uses), own (its build's own), update (AppUpdating, absent when no update runs) and may_install (whether an update may start by itself now: its switch is on and no window is open; absent counts as true); channel and own '' for a build that reads no updates or an app that quit. */
  app?: { [key: string]: unknown };
  /** What its agents started that still runs, as its cleaner's last look saw it (running.list). */
  running?: { [key: string]: unknown }[];
  /** Each agent with detached jobs (hl detach) recorded on this machine: the answer names those no longer agents (forget_jobs). */
  jobs?: string[];
}; result: {
    /** The agents of the sessions it holds that the master no longer places there: the runner pushes what each left to a rescue branch and stops it. */
    stop: string[];
    /** To one of the owner's machines only: each of the owner's machines with a door, in the order they joined: {node, addr, fp}. A runner keeps it and, once its master is gone, asks each of them who is master now. */
    doors?: { [key: string]: unknown }[];
    /** The paired owner machines' public relay keys. A runner keeps a non-empty list as the main computers it may reach over the relay; when absent it keeps its previous list. */
    relay_keys?: string[];
    /** To one of the owner's machines only: each of the owner's machines that keeps a copy of the board and holds something of it: {node, relay, upto}, relay its id on the relay and upto the last transaction its copy held. A runner keeps it, to know which machine takes over once the master is gone. */
    copy_holders?: { [key: string]: unknown }[];
    /** The ports of the addresses open in a web tab: the runner keeps a server an agent left running while its port is among them. Absent while no app has told the main computer of its tabs, and then the runner ends no server. */
    shown_ports?: number[];
    /** The ownership key of the runner's person's Handline sign-in, or an empty string when unknown. The runner keeps a known key for its next start. */
    login_owner?: string;
    /** To an owner's machine, each board account folder and the matching config path relative to the runner's AI login home. Used to preserve those paths if the runner becomes the main computer. */
    promotion_logins?: { [key: string]: string };
    /** When the master wants it on its own build: it runs another version on the master's platform, and it is the owner's with no app that installs the master's release, or its Update was asked (device.update). One not asked is taken once no agent turn runs there and its app's may_install is not false. version, and files: each {name, size, sum} (handlined and hl, sum their sha256). The runner reads each with node.build.read, checks it, keeps it under its home (build/, the newest only) and starts again on it; at a later start it runs the kept build while its master is on that version. Sessions there go on through the restart. */
    build?: { [key: string]: unknown };
    /** The folders (main and added) of the workspaces on this machine: the runner's next heartbeats say what each is cloned from (origins). */
    folders?: string[];
    /** Of the agents its heartbeat named with jobs, those that are no longer agents on the board (removed): the runner forgets their jobs, which then stop proving to be them. */
    forget_jobs?: string[];
    /** Whether the limit on cellular data holds on this machine (the cellular_limit setting): false, the runner pulls on cellular data and in Low Data Mode too, never over the relay. */
    cellular_limit?: boolean;
    /** The team's name (SettingsValues.cluster_name), absent before it has one: the runner keeps it with its master, and the mark it leaves once the master no longer knows its device names it. */
    cluster?: string;
    /** To a machine whose Mac app reads updates, while the master runs a release: version, the master's release, which the app runs when it runs an older one (an app ahead of the master stays, and the master goes up to it; never one newer than the master's); install, when the app runs an older one: now (its row's Update, device.update), or idle (by itself once no agent turn runs there and its app allows it: may_install). The runner holds idle back as none while an agent turn runs there. The app starts again on it; sessions there go on. */
    app_update?: { [key: string]: unknown };
  } };
  "node.tokens": { params: {
  /** The account's name on that runner. */
  account: string;
  /** Each call as the token log reads it: session, req, ts, model, cwd, side and tokens {inp, cc, cr, out, thinking, cc1h}. */
  calls: { [key: string]: unknown }[];
}; result: { [key: string]: unknown } };
  "node.copy.pull": { params: {
  /** The person whose store's copy to pull (a key from node.copy.stores); the board's copy when absent. */
  store?: string;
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
  "node.copy.stores": { params: { [key: string]: unknown }; result: {
    /** The people whose store the master holds a copy of and this runner may keep one of, to pull with node.copy.pull's `store`. */
    stores: string[];
  } };
  "node.work.mirror": { params: {
  /** Task ids whose local handoff refs may be removed; the answer names closed tasks and this machine's workspace folders. No commits are sent. */
  handoff_tasks?: number[];
  /** The claim ref to read a piece of; without it the answer lists every claim ref the main computer keeps. A machine that mirrors no commits (gates `owner`, `off`) may read only the ref of a task whose claim is placed on it, to start at the commit that task moved with. */
  ref?: string;
  /** Commits the machine holds, which the bundle leaves out. */
  have?: string[];
  /** Where in the bundle the piece starts. */
  offset?: number;
}; result: {
    /** With handoff_tasks: the ids that are closed or no longer exist. */
    closed?: number[];
    /** With handoff_tasks: this machine's workspace and copy folders. */
    folders?: string[];
    /** Without a ref: each claim ref and the commit the main computer holds under it. */
    refs?: { [key: string]: unknown };
    /** With a ref: the commit the bundle was made of. */
    sha?: string;
    /** With a ref: the whole size of the bundle, 0 when the machine lacks nothing. */
    size?: number;
    /** With a ref: the piece at the offset, at most 512 KiB, base64. */
    data?: string;
  } };
  "node.build.read": { params: {
  name: "handlined" | "hl";
  offset: number;
}; result: {
    /** Up to 512 KiB of the file from offset; empty past its end. */
    data: string;
  } };
  "daemon.login_path": { params: {
  path: string;
}; result: {
    changed: boolean;
  } };
  "node.promote": { params: { [key: string]: unknown }; result: {
    /** The master number this machine takes. */
    number: number;
    /** The master was reached and handed over, so nothing was lost; false: this machine took over from its copy, and what the master wrote after the copy's last pull is lost. */
    handed_over: boolean;
  } };
  "node.handover": { params: {
  confirms?: boolean;
}; result: {
    /** The master number the runner takes. */
    number: number;
    /** Each shared device's approval record by node, as node.heartbeat's answer carries it, read once the writes under way have finished: the runner keeps it before it takes over. */
    share_approvals: { [key: string]: { [key: string]: unknown } };
  } };
  "node.took_over": { params: { [key: string]: unknown }; result: { [key: string]: unknown } };
  "node.handover_failed": { params: {
  reason: string;
  at: number;
}; result: { [key: string]: unknown } };
  "node.launch": { params: {
  /** The agent whose session asks, as the runner proved it. */
  agent: string;
  /** session.launch_prepare's own params, as hl launch sent them on the runner, plus runner_clis from the runner daemon. When present, runner_clis maps installed vendor names to objects with the absolute executable path (path) and, for Codex, its version (version, empty if unreadable). A vendor omitted from a supplied map is not installed. Older runners omit runner_clis. */
  params?: {
    runner_clis?: { [key: string]: {
      path: string;
      version?: string;
    } };
    [key: string]: unknown;
  };
}; result: {
    binary_local?: boolean;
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
  "node.agent_upload": { params: {
  /** The agent whose call names the files, as the runner proved it. */
  agent: string;
  /** Each {path <token>/<name>, data in base64, mode}; a piece of a file too big for one message adds offset and size, the whole file's. */
  files?: { [key: string]: unknown }[];
}; result: Accepted };
  "traffic.get": { params: {
  /** How many days back (7 when absent). */
  days?: number;
}; result: {
    days: number;
    /** The start of the first hour counted in the window; null when nothing was. */
    since: string | null;
    rows: {
      /** The kind of device on the other end: another machine of the team, an app window (desktop or web), a phone, one that named no kind (or a connection before its hello); all is every kind together, its peak the team's own. */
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
  "data.status": { params: { [key: string]: unknown }; result: {
    /** The master first, then each shared machine, which keeps a copy. The master alone: there is no copy. */
    chats: DataCopy[];
    /** Whether the team has a machine besides the master that keeps no copy and would once it is shared. */
    shareable: boolean;
    workspaces: DataWorkspace[];
  } };
}

export const DEVICES_METHODS: { [K in keyof DevicesMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "device.ask": { role: "anonymous", callers: null, write: true, since: 1 },
  "device.ask_reveal": { role: "anonymous", callers: null, write: true, since: 1 },
  "device.ask_wait": { role: "anonymous", callers: null, write: false, since: 1 },
  "device.asks": { role: "member", callers: null, write: false, since: 1 },
  "device.ask_decide": { role: "member", callers: null, write: true, since: 1 },
  "devices.list": { role: "member", callers: null, write: false, since: 1 },
  "device.pair": { role: "member", callers: null, write: true, since: 1 },
  "device.redeem": { role: "anonymous", callers: null, write: true, since: 1 },
  "device.redeem_failed": { role: "anonymous", callers: null, write: true, since: 1 },
  "signin.status": { role: "owner", callers: null, write: false, since: 1 },
  "signin.start": { role: "owner", callers: null, write: true, since: 1 },
  "signin.cancel": { role: "owner", callers: null, write: true, since: 1 },
  "signin.out": { role: "owner", callers: null, write: true, since: 1 },
  "device.relay": { role: "member", callers: null, write: true, since: 1 },
  "device.revoke": { role: "member", callers: null, write: true, since: 1 },
  "device.update": { role: "agent", callers: null, write: true, since: 1 },
  "device.update_cli": { role: "agent", callers: null, write: true, since: 1 },
  "device.install_cli": { role: "agent", callers: null, write: true, since: 1 },
  "device.cli_update": { role: "agent", callers: null, write: false, since: 1 },
  "app.state": { role: "owner", callers: null, write: false, since: 1 },
  "device.share_asks": { role: "owner", callers: null, write: false, since: 1 },
  "device.share_decide": { role: "owner", callers: null, write: true, since: 1 },
  "device.make_master": { role: "owner", callers: null, write: true, since: 1 },
  "device.rename": { role: "owner", callers: null, write: true, since: 1 },
  "device.push_token": { role: "member", callers: null, write: true, since: 1 },
  "device.notices": { role: "member", callers: null, write: true, since: 1 },
  "node.status": { role: "agent", callers: null, write: false, since: 1 },
  "node.sessions.stop": { role: "member", callers: null, write: true, since: 1 },
  "node.unshared_preview": { role: "member", callers: null, write: false, since: 1 },
  "node.own_tasks_preview": { role: "member", callers: null, write: false, since: 1 },
  "node.forward": { role: "member", callers: null, write: false, since: 1 },
  "node.turn": { role: "member", callers: null, write: false, since: 1 },
  "node.macos_ask": { role: "member", callers: null, write: false, since: 1 },
  "node.transcript": { role: "member", callers: null, write: false, since: 1 },
  "node.heartbeat": { role: "member", callers: null, write: false, since: 1 },
  "node.tokens": { role: "member", callers: null, write: false, since: 1 },
  "node.copy.pull": { role: "member", callers: null, write: false, since: 1 },
  "node.copy.stores": { role: "member", callers: null, write: false, since: 1 },
  "node.work.mirror": { role: "member", callers: null, write: false, since: 1 },
  "node.build.read": { role: "member", callers: null, write: false, since: 1 },
  "daemon.login_path": { role: "owner", callers: null, write: false, since: 1 },
  "node.promote": { role: "owner", callers: null, write: false, since: 1 },
  "node.handover": { role: "member", callers: null, write: false, since: 1 },
  "node.took_over": { role: "member", callers: null, write: false, since: 1 },
  "node.handover_failed": { role: "member", callers: null, write: false, since: 1 },
  "node.launch": { role: "member", callers: null, write: false, since: 1 },
  "node.agent_files": { role: "member", callers: null, write: false, since: 1 },
  "node.agent_upload": { role: "member", callers: null, write: false, since: 1 },
  "traffic.get": { role: "agent", callers: null, write: false, since: 1 },
  "data.status": { role: "member", callers: null, write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const DEVICES_APP_CACHE: { [K in "device.ask_wait" | "device.asks" | "devices.list" | "signin.status" | "device.cli_update" | "app.state" | "device.share_asks" | "node.status" | "node.unshared_preview" | "node.own_tasks_preview" | "node.forward" | "node.turn" | "node.macos_ask" | "node.transcript" | "node.heartbeat" | "node.tokens" | "node.copy.pull" | "node.copy.stores" | "node.work.mirror" | "node.build.read" | "daemon.login_path" | "node.promote" | "node.handover" | "node.took_over" | "node.handover_failed" | "node.launch" | "node.agent_files" | "node.agent_upload" | "traffic.get" | "data.status"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "device.ask_wait": false,
  "device.asks": {"resource": "device_asks", "feed": "device_asks"},
  "devices.list": {"resource": "devices", "feed": "devices"},
  "signin.status": {"resource": "signin", "feed": null},
  "device.cli_update": {"resource": "device.cli_update", "feed": "nodes"},
  "app.state": false,
  "device.share_asks": {"resource": "share_asks", "feed": "device_asks"},
  "node.status": {"resource": "nodes", "feed": "nodes"},
  "node.unshared_preview": false,
  "node.own_tasks_preview": false,
  "node.forward": false,
  "node.turn": false,
  "node.macos_ask": false,
  "node.transcript": false,
  "node.heartbeat": false,
  "node.tokens": false,
  "node.copy.pull": false,
  "node.copy.stores": false,
  "node.work.mirror": false,
  "node.build.read": false,
  "daemon.login_path": false,
  "node.promote": false,
  "node.handover": false,
  "node.took_over": false,
  "node.handover_failed": false,
  "node.launch": false,
  "node.agent_files": false,
  "node.agent_upload": false,
  "traffic.get": false,
  "data.status": {"resource": "data", "feed": "nodes"},
};

/** x-app-write of each write (x-app in core.json). */
export const DEVICES_APP_WRITES: { [K in "device.ask" | "device.ask_reveal" | "device.ask_decide" | "device.pair" | "device.redeem" | "device.redeem_failed" | "signin.start" | "signin.cancel" | "signin.out" | "device.relay" | "device.revoke" | "device.update" | "device.update_cli" | "device.install_cli" | "device.share_decide" | "device.make_master" | "device.rename" | "device.push_token" | "device.notices" | "node.sessions.stop"]: { kind: WriteKind; label: string } | false } = {
  "device.ask": false,
  "device.ask_reveal": false,
  "device.ask_decide": {"kind": "decided", "label": "answer device approval"},
  "device.pair": {"kind": "decided", "label": "pair"},
  "device.redeem": false,
  "device.redeem_failed": false,
  "signin.start": {"kind": "decided", "label": "sign in"},
  "signin.cancel": {"kind": "decided", "label": "cancel sign-in"},
  "signin.out": {"kind": "decided", "label": "sign out"},
  "device.relay": false,
  "device.revoke": {"kind": "decided", "label": "revoke"},
  "device.update": {"kind": "decided", "label": "update"},
  "device.update_cli": {"kind": "decided", "label": "update tool"},
  "device.install_cli": {"kind": "decided", "label": "install tool"},
  "device.share_decide": {"kind": "decided", "label": "decide sharing"},
  "device.make_master": {"kind": "decided", "label": "make master"},
  "device.rename": {"kind": "authored", "label": "rename"},
  "device.push_token": false,
  "device.notices": {"kind": "authored", "label": "save notifications"},
  "node.sessions.stop": {"kind": "decided", "label": "take back"},
};
