// Generated from contract/spec/ by contract/generate.py; do not edit.
/* eslint-disable */
import type { Accepted, AgentRef, PersonRef, RequestId, Role, Timestamp, Topic, WorkspaceRef, WriteKind } from './core.ts';

/** A footprint on the floor in metres. */
export type OfficeRect = {
  x0: number;
  z0: number;
  x1: number;
  z1: number;
};

export type OfficePin = {
  id: string;
  /** file: an attachment id; picture: an attachment id the app shows as a picture; link: an http(s) URL; page: a path of the app, such as /tasks/12. */
  kind: "file" | "picture" | "link" | "page";
  ref: string;
  title?: string;
  /** Who hung it: a person or agent key. */
  by: AgentRef | PersonRef;
  at: Timestamp;
};

/** One piece of an office. args are what the app draws it with; shift the squares it was moved along x and z, in the office before any mirroring; solid and bounds its footprints at shift 0. turn: quarter turns clockwise seen from above (x right, z toward the front) about pivot, the [x, z] centre of the floor square under its bounds' centre at shift 0, kept from the first turn on; both left out while it has not turned. Its footprints now are solid and bounds turned turn times about pivot, then shifted. lock: only the founder moves it. shared: a board whose pins the team reads. stand: a hang that named no piece placed it, so the last thing taken off it takes it away too, unless it is locked. */
export type OfficePiece = {
  id: string;
  kind: string;
  args: { [key: string]: unknown };
  shift: number[];
  solid: OfficeRect[];
  bounds: OfficeRect;
  turn?: number;
  pivot?: number[];
  lock?: boolean;
  shared?: boolean;
  stand?: boolean;
  pins?: OfficePin[];
};

/** An office as kept, before any mirroring (flip: the app shows it mirrored along x): its size in metres, where the founder comes in, the floor pieces may stand on, the blocks no piece drew with their solid footprints, its pieces in drawing order, and the number of the next piece. */
export type OfficeLayout = {
  v: number;
  w: number;
  d: number;
  wallH: number;
  entry: number[];
  flip: boolean;
  floor: OfficeRect;
  fixed: { [key: string]: unknown }[];
  fixed_solid: OfficeRect[];
  pieces: OfficePiece[];
  next: number;
  /** The number of the last thing hung (h<n>): a thing hung next is one more, so no id is used twice. */
  next_pin?: number;
};

/** One change to an office. Squares are counted as the office shows them (mirrored when it is), from its left back corner. move: piece by [columns, rows]; place: a catalog kind with its footprint's left back square at at; remove: piece; turn: piece a quarter clockwise as shown, a desk half round; hang: pin on piece, or with no piece on a stand placed for it in the same op (a link or page on a screen, a picture on an easel, another file on a board), at the free place nearest at, or nearest the door without at; unhang: pin_id off piece, and with the last one a stand placed so; lock, unlock and share (on) are the founder's. */
export type OfficeOp = {
  op: "move" | "place" | "remove" | "turn" | "hang" | "unhang" | "lock" | "unlock" | "share";
  piece?: string;
  by?: number[];
  kind?: string;
  at?: number[];
  pin?: {
    /** file: an attachment id; picture: an attachment id the app shows as a picture; link: an http(s) URL; page: a path of the app, such as /tasks/12. */
    kind: "file" | "picture" | "link" | "page";
    /** As kind says; of a file or picture also the absolute path of a local file, which the daemon keeps as an attachment first (title: its name, when none is given; at most 20 in one change). An agent's comes from its worktree, its folder or the scratch folder. */
    ref: string;
    title?: string;
  };
  pin_id?: string;
  on?: boolean;
};

/** Who may change an office, from the workspace rules office_arrange and office_hang: me (the founder), lead (and the workspace lead) or team (and every agent of the workspace) arrange it; hang, whether the team may hang things. */
export type OfficeSettings = {
  arrange: "me" | "lead" | "team";
  hang: boolean;
};

/** An office: its layout as arranged, or, while nobody has arranged it, as the app last drew it (arranged false; null when it never did); version counts its changes, offers and resets; aside, whether an arrangement was set aside by office.reset and office.restore brings it back; may, what the caller may do. */
export type Office = {
  workspace: WorkspaceRef;
  version: number;
  arranged: boolean;
  layout: OfficeLayout | null;
  aside: boolean;
  settings: OfficeSettings;
  may: {
    arrange: boolean;
    hang: boolean;
  };
};

/** One change to an office: the version it made, who made it and when, its ops, what its maker said, the pieces it touched, the change it undid (undoes) and the one that undid it (undone_by). An arranged office with fewer desks than its team has agents (temps not counted) gets one for each where there is room: a change by the person who added the agent. One undone is not made again until another agent joins. */
export type OfficeChange = {
  id: number;
  version: number;
  by: AgentRef | PersonRef;
  at: Timestamp;
  ops: OfficeOp[];
  said: string;
  /** The pieces it touched, each with the kind it is or was, one taken away since included; absent from older daemons. */
  pieces?: {
    id: string;
    kind: string;
  }[];
  undoes: unknown;
  undone_by: unknown;
};

/** An office changed: its new version, the change (null for a reset, a restore or a new drawing the app offered), who and what they said, and aside as office.get has it. */
export type OfficeChanged = {
  workspace: WorkspaceRef;
  version: number;
  change: unknown;
  by: AgentRef | PersonRef;
  said: string;
  aside: boolean;
};

export interface OfficeMethods {
  "office.get": { params: {
  /** The workspace key (w<id>) whose office it is. */
  workspace: string;
}; result: Office };
  "office.offer": { params: {
  /** The workspace key (w<id>) whose office it is. */
  workspace: string;
  layout: OfficeLayout;
  request_id: RequestId;
}; result: Accepted };
  "office.change": { params: {
  /** The workspace key (w<id>) whose office it is. */
  workspace: string;
  /** The version the change was made on. */
  base: number;
  ops: OfficeOp[];
  /** One line the office shows its maker saying. */
  said?: string;
  dry_run?: boolean;
  request_id: RequestId;
}; result: {
    version: number;
    change: unknown;
    /** The ids of the pieces placed, in op order. */
    placed: string[];
    said?: string;
    /** The agent's rules do not let it hang things, so the owner is asked: the hang proposal raised (Proposal.hang). change is then null and the office as it was. */
    proposal?: number;
  } };
  "office.undo": { params: {
  /** The workspace key (w<id>) whose office it is. */
  workspace: string;
  change: number;
  request_id: RequestId;
}; result: {
    version: number;
    change: number;
  } };
  "office.reset": { params: {
  /** The workspace key (w<id>) whose office it is. */
  workspace: string;
  request_id: RequestId;
}; result: Accepted };
  "office.restore": { params: {
  /** The workspace key (w<id>) whose office it is. */
  workspace: string;
  request_id: RequestId;
}; result: Accepted };
  "office.changes": { params: {
  /** The workspace key (w<id>) whose office it is. */
  workspace: string;
  limit?: number;
}; result: {
    changes: OfficeChange[];
  } };
}

export const OFFICE_METHODS: { [K in keyof OfficeMethods]: { role: Role; callers: Role[] | null; write: boolean; since: number } } = {
  "office.get": { role: "agent", callers: null, write: false, since: 1 },
  "office.offer": { role: "owner", callers: null, write: true, since: 1 },
  "office.change": { role: "agent", callers: null, write: true, since: 1 },
  "office.undo": { role: "agent", callers: null, write: true, since: 1 },
  "office.reset": { role: "owner", callers: null, write: true, since: 1 },
  "office.restore": { role: "owner", callers: null, write: true, since: 1 },
  "office.changes": { role: "agent", callers: null, write: false, since: 1 },
};

/** x-app-cache of each read (x-app in core.json). */
export const OFFICE_APP_CACHE: { [K in "office.get" | "office.changes"]: { resource: string; id?: string; feed: Topic | null } | false } = {
  "office.get": {"resource": "office", "id": "workspace", "feed": "office"},
  "office.changes": {"resource": "office-changes", "id": "workspace", "feed": "office"},
};

/** x-app-write of each write (x-app in core.json). */
export const OFFICE_APP_WRITES: { [K in "office.offer" | "office.change" | "office.undo" | "office.reset" | "office.restore"]: { kind: WriteKind; label: string } | false } = {
  "office.offer": {"kind": "decided", "label": "keep the office as drawn"},
  "office.change": {"kind": "decided", "label": "change the office"},
  "office.undo": {"kind": "decided", "label": "undo an office change"},
  "office.reset": {"kind": "decided", "label": "reset the office"},
  "office.restore": {"kind": "decided", "label": "bring back the office's arrangement"},
};

/** What can be put in an office (the town map editor): each kind the piece the app draws (apps/web/src/town/pieces.ts) with these arguments, and its footprints there, solid what one walks round and bounds all of it. A placed piece keeps the arguments and stands where its shift of whole squares moves it. seat: a desk, numbered after the others. holds: what can hang on it. turns: a turn op turns it a quarter on its own square. */
export const OFFICE_SQUARE = 0.367;
export const OFFICE_CATALOG = [
  {"id": "desk", "piece": "desk", "label": "Desk", "group": "Desks", "args": {"x": 0, "z": 0.73, "seat": 0}, "solid": [{"x0": 0, "z0": 0.34, "x1": 0.734, "z1": 0.73}, {"x0": 0.225, "z0": 0.76, "x1": 0.51, "z1": 1.01}], "bounds": {"x0": 0, "z0": 0.34, "x1": 0.734, "z1": 1.04}, "seat": true},
  {"id": "sofa", "piece": "sofa", "label": "Sofa", "group": "Lounge", "args": {"x": 0, "z": 0.8}, "solid": [{"x0": 0, "z0": 0.39, "x1": 0.98, "z1": 0.8}], "bounds": {"x0": 0, "z0": 0.39, "x1": 0.98, "z1": 0.8}, "turns": true},
  {"id": "armchair", "piece": "armchair", "label": "Armchair", "group": "Lounge", "args": {"x": 0, "z": 0.8, "colour": [104, 160, 150]}, "solid": [{"x0": 0, "z0": 0.38, "x1": 0.5, "z1": 0.8}], "bounds": {"x0": 0, "z0": 0.38, "x1": 0.5, "z1": 0.8}, "turns": true},
  {"id": "coffeeTable", "piece": "coffeeTable", "label": "Coffee table", "group": "Lounge", "args": {"x": 0, "z": 0.6}, "solid": [{"x0": 0, "z0": 0.2, "x1": 0.66, "z1": 0.6}], "bounds": {"x0": 0, "z0": 0.2, "x1": 0.66, "z1": 0.6}, "turns": true},
  {"id": "rug", "piece": "rug", "label": "Rug", "group": "Lounge", "args": {"x": 0, "z": 1}, "solid": [], "bounds": {"x0": 0, "z0": 0.08, "x1": 1.57, "z1": 1}, "turns": true},
  {"id": "lamp", "piece": "kit", "label": "Floor lamp", "group": "Lounge", "args": {"name": "lampRoundFloor", "x": 0, "z": 0, "size": [1, 1], "tall": 1.1}, "solid": [{"x0": 0.0863, "z0": 0.0709, "x1": 0.2807, "z1": 0.2961}, {"x0": 0.0863, "z0": 0.0709, "x1": 0.2807, "z1": 0.2961}], "bounds": {"x0": 0.0863, "z0": 0.0709, "x1": 0.2807, "z1": 0.2961}},
  {"id": "television", "piece": "kitTable", "label": "Television", "group": "Lounge", "args": {"name": "televisionModern", "x": 0, "z": 0, "size": [2, 1], "tall": 0.5, "back": true}, "solid": [{"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}, {"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}], "bounds": {"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}, "turns": true},
  {"id": "table", "piece": "table", "label": "Table", "group": "Lounge", "args": {"x": 0, "z": 0.6, "len": 1.468, "deep": 0.55, "per": 2}, "solid": [{"x0": 0.237, "z0": -0.13, "x1": 0.497, "z1": 0.11}, {"x0": 0.971, "z0": -0.13, "x1": 1.231, "z1": 0.11}, {"x0": 0, "z0": 0.05, "x1": 1.468, "z1": 0.6}, {"x0": 0.237, "z0": 0.56, "x1": 0.497, "z1": 0.8}, {"x0": 0.971, "z0": 0.56, "x1": 1.231, "z1": 0.8}], "bounds": {"x0": 0, "z0": -0.13, "x1": 1.468, "z1": 0.8}},
  {"id": "bookcase", "piece": "bookcase", "label": "Bookcase", "group": "Storage", "args": {"x": 0.05, "z": 0.32}, "solid": [{"x0": 0.05, "z0": 0.07, "x1": 0.45, "z1": 0.32}], "bounds": {"x0": 0.05, "z0": 0.07, "x1": 0.45, "z1": 0.32}, "turns": true},
  {"id": "cabinet", "piece": "cabinet", "label": "Cabinet", "group": "Storage", "args": {"x": 0, "z": 0.47}, "solid": [{"x0": 0, "z0": 0.02, "x1": 0.43, "z1": 0.45}], "bounds": {"x0": -0.01, "z0": 0.01, "x1": 0.44, "z1": 0.485}, "turns": true},
  {"id": "lowShelf", "piece": "lowShelf", "label": "Low shelf", "group": "Storage", "args": {"x": 0, "z": 0.27}, "solid": [{"x0": 0, "z0": 0.01, "x1": 0.7, "z1": 0.27}], "bounds": {"x0": 0, "z0": 0.01, "x1": 0.7, "z1": 0.27}, "turns": true},
  {"id": "sideTable", "piece": "kit", "label": "Side table", "group": "Storage", "args": {"name": "sideTable", "x": 0, "z": 0, "size": [2, 1], "tall": 0.4, "back": true}, "solid": [{"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}, {"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}], "bounds": {"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}, "turns": true},
  {"id": "lowBookcase", "piece": "kitBookcase", "label": "Low bookcase", "group": "Storage", "args": {"name": "bookcaseOpenLow", "x": 0, "z": 0, "size": [2, 1], "tall": 0.55, "back": true}, "solid": [{"x0": 0.1694, "z0": 0.06, "x1": 0.5646, "z1": 0.307}], "bounds": {"x0": 0.1694, "z0": 0.06, "x1": 0.5646, "z1": 0.307}, "turns": true},
  {"id": "fridge", "piece": "fridge", "label": "Fridge", "group": "Kitchen", "args": {"x": 0, "z": 0.6}, "solid": [{"x0": 0, "z0": 0.2, "x1": 0.42, "z1": 0.6}], "bounds": {"x0": 0, "z0": 0.2, "x1": 0.42, "z1": 0.62}, "turns": true},
  {"id": "cooler", "piece": "cooler", "label": "Water cooler", "group": "Kitchen", "args": {"x": 0.08, "z": 0.3}, "solid": [{"x0": 0.08, "z0": 0.1, "x1": 0.28, "z1": 0.3}], "bounds": {"x0": 0.08, "z0": 0.1, "x1": 0.28, "z1": 0.3}},
  {"id": "coffeeMachine", "piece": "kitTable", "label": "Coffee machine", "group": "Kitchen", "args": {"name": "kitchenCoffeeMachine", "x": 0, "z": 0, "size": [2, 1], "tall": 0.3, "back": true}, "solid": [{"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}, {"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}], "bounds": {"x0": 0.0889, "z0": 0.06, "x1": 0.6451, "z1": 0.2892}, "turns": true},
  {"id": "printer", "piece": "printer", "label": "Printer", "group": "Kitchen", "args": {"x": 0, "z": 0.5}, "solid": [{"x0": 0, "z0": 0.2, "x1": 0.45, "z1": 0.5}], "bounds": {"x0": 0, "z0": 0.2, "x1": 0.45, "z1": 0.54}, "turns": true},
  {"id": "plant", "piece": "kit", "label": "Plant", "group": "Plants", "args": {"name": "pottedPlant", "x": 0, "z": 0, "size": [1, 1], "tall": 0.9}, "solid": [{"x0": 0.0753, "z0": 0.06, "x1": 0.2917, "z1": 0.307}, {"x0": 0.0753, "z0": 0.06, "x1": 0.2917, "z1": 0.307}, {"x0": 0.0753, "z0": 0.06, "x1": 0.2917, "z1": 0.307}], "bounds": {"x0": 0.0753, "z0": 0.06, "x1": 0.2917, "z1": 0.307}},
  {"id": "smallPlant", "piece": "kit", "label": "Small plant", "group": "Plants", "args": {"name": "plantSmall2", "x": 0, "z": 0, "size": [1, 1], "tall": 0.55}, "solid": [{"x0": 0.06, "z0": 0.06, "x1": 0.307, "z1": 0.307}, {"x0": 0.06, "z0": 0.06, "x1": 0.307, "z1": 0.307}], "bounds": {"x0": 0.06, "z0": 0.06, "x1": 0.307, "z1": 0.307}},
  {"id": "coatRack", "piece": "kit", "label": "Coat rack", "group": "Plants", "args": {"name": "coatRackStanding", "x": 0, "z": 0, "size": [1, 1], "tall": 1.1}, "solid": [{"x0": 0.06, "z0": 0.06, "x1": 0.307, "z1": 0.307}], "bounds": {"x0": 0.06, "z0": 0.06, "x1": 0.307, "z1": 0.307}},
  {"id": "bin", "piece": "kit", "label": "Bin", "group": "Plants", "args": {"name": "trashcan", "x": 0, "z": 0, "size": [1, 1], "tall": 0.3}, "solid": [{"x0": 0.1106, "z0": 0.1015, "x1": 0.2564, "z1": 0.2655}, {"x0": 0.1106, "z0": 0.1015, "x1": 0.2564, "z1": 0.2655}], "bounds": {"x0": 0.1106, "z0": 0.1015, "x1": 0.2564, "z1": 0.2655}},
  {"id": "board", "piece": "board", "label": "Board", "group": "Hang things", "args": {"x": 0.05, "z": 0.2}, "solid": [{"x0": 0.05, "z0": 0.17, "x1": 0.09, "z1": 0.23}, {"x0": 0.51, "z0": 0.17, "x1": 0.55, "z1": 0.23}], "bounds": {"x0": 0.05, "z0": 0.17, "x1": 0.55, "z1": 0.24}, "holds": ["file", "picture", "link", "page"]},
  {"id": "easel", "piece": "easel", "label": "Easel", "group": "Hang things", "args": {"x": 0.05, "z": 0.25}, "solid": [{"x0": 0.07, "z0": 0.23, "x1": 0.1, "z1": 0.26}, {"x0": 0.35, "z0": 0.23, "x1": 0.38, "z1": 0.26}, {"x0": 0.21, "z0": 0.05, "x1": 0.24, "z1": 0.08}], "bounds": {"x0": 0.05, "z0": 0.05, "x1": 0.41, "z1": 0.31}, "holds": ["picture"]},
  {"id": "screen", "piece": "screen", "label": "Screen", "group": "Hang things", "args": {"x": 0.05, "z": 0.2}, "solid": [{"x0": 0.2, "z0": 0.05, "x1": 0.5, "z1": 0.25}], "bounds": {"x0": 0.05, "z0": 0.05, "x1": 0.65, "z1": 0.25}, "holds": ["page", "link"]},
] as const;
