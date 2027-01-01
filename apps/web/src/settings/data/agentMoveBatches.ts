import { createStore } from '#src/persist/store.ts';

export type MoveBatch = {
  id: number;
  daemon: string;
  total: number;
  pending: number;
  actions: Record<string, { id: number; name: string }>;
  failures: Record<string, { name: string; reason: string }>;
};

export function moveBatchFailureText(batch: MoveBatch): string {
  const failures = Object.values(batch.failures);
  return `${failures.length} of ${batch.total} did not move: ${failures.map(({ name, reason }) => `${name}: ${reason}`).join('\n')}`; // copy-ok: batch failure and its details
}

const batches = createStore<MoveBatch[]>([]);
let nextId = 0;
export const useAgentMoveBatches = batches.useValue;

export function beginAgentMoveBatch(daemon: string, total: number): number {
  const id = ++nextId;
  batches.set([
    ...batches.get().filter((batch) => batch.daemon === daemon),
    { id, daemon, total, pending: total, actions: {}, failures: {} },
  ]);
  return id;
}

function update(id: number, change: (batch: MoveBatch) => MoveBatch) {
  batches.set(batches.get().map((batch) => (batch.id === id ? change(batch) : batch)));
}

export function trackAgentMove(batch: number, agent: string, action: { id: number; name: string }) {
  update(batch, (old) => ({ ...old, actions: { ...old.actions, [agent]: action } }));
}

export function finishAgentMove(batch: number, agent: string, failure?: { name: string; reason: string }) {
  update(batch, (old) => finishMoveInBatch(old, agent, failure));
}

export function settleAgentSend(batch: number) {
  update(batch, (old) => ({ ...old, pending: old.pending - 1 }));
}

export function clearAgentMoveBatch(id: number) {
  batches.set(batches.get().filter((batch) => batch.id !== id));
}

export function clearAgentMoveBatches() {
  batches.set([]);
}

export function finishMoveInBatch(old: MoveBatch, agent: string, failure?: { name: string; reason: string }): MoveBatch {
  const actions = { ...old.actions };
  delete actions[agent];
  return { ...old, actions, failures: failure ? { ...old.failures, [agent]: failure } : old.failures };
}
