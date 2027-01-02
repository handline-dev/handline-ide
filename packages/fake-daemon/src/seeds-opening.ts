// Seeds for the empty chats of an agent hired from a team template: an agent with no message yet, whose AgentView.template carries the job
// and its suggested schedules (schedule.adopt turns one on), and a workspace with only its lead. Each starts from a fresh Mac.
import type { AgentView } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { newSession } from '#src/session.ts';
import { empty } from '#src/seeds-first-run.ts';

type Seed = (d: FakeDaemon) => void;
type Template = NonNullable<AgentView['template']>;

const LEAD = 'myapp';
const BUILDER = 'myapp.builder';

const LEAD_TEMPLATE: Template = {
  team: 'solo-app',
  job: 'lead',
  title: 'Coordinator',
  does: 'Takes every request, splits it into tasks and hands each to whoever it fits.',
  work_from: 'person',
  suggestions: [],
};
const BUILDER_TEMPLATE: Template = {
  team: 'solo-app',
  job: 'builder',
  title: 'Builder',
  does: 'Fixes and features in its part of the code, each one tested and reviewed before it lands.',
  work_from: 'lead',
  suggestions: [
    {
      id: '9756e76d02',
      cron: '0 9 * * 1-5',
      sentence: 'Every weekday at 09:00',
      message: "Check last night's failed tests on main.",
      on: false,
    },
    {
      id: '3c41b0e8a7',
      cron: '0 17 * * 5',
      sentence: 'Every Friday at 17:00',
      message: 'List the branches nobody has touched this week.',
      on: false,
    },
  ],
};

/** A quiet idle agent with no message in its chat, hired from the template. */
function hire(d: FakeDaemon, { name, role, template }: { name: string; role: string; template: Template }) {
  const base = AGENTS.find((a) => a.name.endsWith('.auditor'))!;
  d.sessions.set(name, newSession({ ...base, name, role, state: 'idle', wall: false, task: null, view: { template } }, d.iso()));
  d.structure(name);
}

export const OPENING_SEEDS: Record<string, Seed> = {
  /** A workspace with only its lead, which has no message yet. */
  'opening-lead-only': (d) => {
    empty(d);
    hire(d, { name: LEAD, role: 'lead', template: LEAD_TEMPLATE });
  },
  /** A lead and a builder hired from the template, neither with a message yet; the builder suggests two schedules, both off. */
  'opening-builder': (d) => {
    empty(d);
    hire(d, { name: LEAD, role: 'lead', template: LEAD_TEMPLATE });
    hire(d, { name: BUILDER, role: 'builder', template: BUILDER_TEMPLATE });
  },
};

export const OPENING_BY_NAME = Object.keys(OPENING_SEEDS);
