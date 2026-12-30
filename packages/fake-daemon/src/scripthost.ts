// What the scripted sessions reach of the daemon that hosts them: its clock, its events and the connections watching a terminal.
import type { Actor, Proposal, Timestamp, Topic } from '@handline/contract';
import type { FakeAdmin } from '#src/admin.ts';
import type { FakeChat } from '#src/chat.ts';
import type { Conn } from '#src/conn.ts';
import type { Host } from '#src/scriptcore.ts';
import { startNode, type Places } from '#src/agentnode.ts';
import { identOf } from '#src/names.ts';
import { tid, type Session } from '#src/session.ts';
import { hiredFrom } from '#src/tempview.ts';
import { watcherNotice } from '#src/watchers.ts';

type SandboxKind = NonNullable<Proposal['sandbox']>['kind'];

interface Hub {
  readonly sessions: Map<string, Session>;
  readonly conns: Set<Conn>;
  readonly chat: FakeChat;
  readonly tasks: Host['tasks'] & Places['tasks'];
  readonly context: Host['context'];
  readonly sandboxAlways: { keep(workspace: string, kind: SandboxKind, value: string): void };
  readonly offices: { hangAllowed: Host['hang']; hangPreview: Host['previewHang'] };
  readonly admin: Pick<FakeAdmin, 'settings'>;
  readonly spaces: Places['spaces'];
  iso(): Timestamp;
  emit(topic: Topic, type: string, f?: { agent?: string; actor?: Actor; title?: string; data?: Record<string, unknown> }): void;
  notify(c: Conn, method: string, params: unknown): void;
}

export const scriptHost = (d: Hub): Host => ({
  boardSay: (agent, body) => d.chat.seed(agent, { from: 'sys', to: agent, body }),
  iso: () => d.iso(),
  tasks: d.tasks,
  context: d.context,
  hang: (p, place) => d.offices.hangAllowed(p, place),
  previewHang: (p) => d.offices.hangPreview(p),
  keepSandboxAlways: (agent, { kind, value }) => d.sandboxAlways.keep(identOf(agent, hiredFrom(d.sessions, agent)).workspace, kind, value),
  emit: (topic, type, f) => d.emit(topic, type, f),
  sessions: () => d.sessions,
  startNode: (s) => startNode(s, d),
  moved: (s, from) => d.chat.stateMoved(s.fx.name, from, s.state),
  broadcast: (s, method, params) => {
    for (const c of d.conns) {
      const a = c.attached.get(tid(s));
      const n = watcherNotice({ a, method, params, cols: s.cols });
      if (n) d.notify(c, method, n);
    }
  },
  broadcastBytes: (s, method, build) => {
    for (const c of d.conns) {
      const a = c.attached.get(tid(s));
      if (a?.format === 'bytes') d.notify(c, method, { ...build(), seq: ++a.seq });
    }
  },
  watched: (s) => [...d.conns].some((c) => c.attached.has(tid(s))),
});
