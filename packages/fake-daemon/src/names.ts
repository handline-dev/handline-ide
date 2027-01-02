// The fake's agents keep their dotted names as their keys. The words the app writes them out by come from the dotted name:
// the first segment is the workspace, the rest the agent's name,
// and the agent named just the segment is its lead.
import type { Person, Workspace, WorkspaceGroup } from '@handline/contract';
import { SELF_NODE } from '#src/usage.ts';

/** The one person: personal mode, whom the daemon keys as the first person, p1. */
export const OWNER = 'p1';
export const PEOPLE: Person[] = [
  {
    key: OWNER,
    display_name: 'Founder',
    handle: null,
    role: 'owner',
    removed: false,
    invited_until: null,
    invited_at: null,
    here: true,
    office: null,
    look: { head: 'hood', top: 'teal', bottom: 'navy', kind: 'jacket' },
  },
];

export const segment = (key: string) => key.split('.')[0];

/** The names a new agent gets when none is typed, as the daemon's names.Plain. */
export const PLAIN_NAMES = [
  'ada',
  'bea',
  'cal',
  'dot',
  'eli',
  'fay',
  'gus',
  'ivy',
  'jo',
  'kit',
  'lou',
  'mia',
  'ned',
  'ola',
  'pip',
  'quin',
  'rex',
  'sam',
  'tess',
  'uma',
  'val',
  'wes',
  'xia',
  'yan',
  'zoe',
];

/** Workspace keys by segment, given out in the order the segments are first seen, so a key never changes within a run. */
const workspaceKeys = new Map<string, string>();
export const workspaceKey = (seg: string) => {
  let k = workspaceKeys.get(seg);
  if (!k) workspaceKeys.set(seg, (k = `w${workspaceKeys.size + 1}`));
  return k;
};

/** The workspaces made in this run, whose first agent is a coordinator; a seeded team keeps its lead. */
export const madeHere = new Set<string>();

/** An agent's identity fields of AgentView; a temp is in the workspace of the agent it was hired from, as the daemon copies it. */
export function identOf(key: string, hiredFrom = ''): { key: string; name: string; workspace: string; owner: string } {
  const seg = segment(key);
  return {
    key,
    name: key !== seg ? key.slice(seg.length + 1) : madeHere.has(seg) ? 'coordinator' : 'lead',
    workspace: workspaceKey(segment(hiredFrom || key)),
    owner: OWNER,
  };
}

/** workspaces.list over the agents' keys, oldest first; a workspace renamed or made at a folder has its name, folder or added folders
 * by segment; a seat (hirers: seat to the agent it was hired from) is in its hirer's. Its lead is the agent named by the segment; once that one is retired, its oldest other agent that is not a seat leads it,
 * as the daemon hands a retired lead's workspace to next_lead. Its session_mode is chat unless set; icon, tint and groups are listed only while set. */
export function workspacesOf({
  agents,
  hirers = new Map(),
  names = new Map(),
  folders = new Map(),
  added = new Map(),
  plain = () => false,
  modes = new Map(),
  icons = new Map(),
  tints = new Map(),
  machines = new Map(),
  groups = () => [],
}: {
  agents: readonly string[];
  hirers?: ReadonlyMap<string, string>;
  names?: ReadonlyMap<string, string>;
  folders?: ReadonlyMap<string, string>;
  added?: ReadonlyMap<string, readonly string[]>;
  plain?: (path: string) => boolean;
  modes?: ReadonlyMap<string, Workspace['session_mode']>;
  icons?: ReadonlyMap<string, string>;
  tints?: ReadonlyMap<string, number>;
  machines?: ReadonlyMap<string, string>;
  groups?: (key: string) => WorkspaceGroup[];
}): Workspace[] {
  const segOf = (a: string) => segment(hirers.get(a) ?? a);
  const segs = [...new Set(agents.map(segOf))];
  return segs
    .map((seg) => {
      const leads = agents.filter((a) => segOf(a) === seg && !hirers.has(a));
      const lead = leads.includes(seg) ? seg : (leads[0] ?? null);
      const folder = folders.get(seg) ?? `/fake/${seg}`;
      const more = [...(added.get(seg) ?? [])];
      const inIt = groups(workspaceKey(seg));
      const all = [folder, ...more].filter((f) => f !== '');
      return {
        key: workspaceKey(seg),
        name: names.get(seg) ?? seg,
        folder,
        added_folders: more,
        folders: all.map((path, i) => ({ path, name: path.split('/').pop()!, git: !plain(path), default: i === 0 })),
        lead,
        next_lead: leads.find((a) => a !== lead) ?? null,
        session_mode: modes.get(seg) ?? 'chat',
        machine: machines.get(seg) ?? SELF_NODE,
        ...(icons.get(seg) ? { icon: icons.get(seg) } : {}),
        ...(tints.has(seg) ? { tint: tints.get(seg) } : {}),
        ...(inIt.length ? { groups: inIt } : {}),
      };
    })
    .sort((a, b) => Number(a.key.slice(1)) - Number(b.key.slice(1)));
}
