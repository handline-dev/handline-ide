import type { Session } from '#src/session.ts';
import type { AgentView } from '@handline/contract';

export interface TaskCounter {
  taskCount(agent: string, current: number | null): number;
  deviceHeldTasks(agent: string, current: number, existing: number[]): number[];
  waitsOn(agent: string, current: number | null): AgentView['waits_on'];
  steps(current: number | null): AgentView['steps'];
  deviceMoveRow?(agent: string, current: number | undefined): object;
}

export function deviceStatus(session: Session, tasks: TaskCounter) {
  const status = session.fx.view?.status;
  const current = session.fx.task;
  if (!status || !current || !['devices_busy', 'devices_standby', 'devices_closed'].includes(status.reason)) return {};
  return { status: { ...status, tasks: tasks.deviceHeldTasks(session.fx.name, current.id, status.tasks) } };
}
