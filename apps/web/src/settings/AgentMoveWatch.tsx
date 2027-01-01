import { useData, useDeviceAgentPlaces } from '@handline/app-data';
import { useEffect, useRef } from 'react';
import {
  clearAgentMoveBatch,
  clearAgentMoveBatches,
  finishAgentMove,
  moveBatchFailureText,
  useAgentMoveBatches,
} from '#src/settings/data/agentMoveBatches.ts';
import { toast } from '#src/ui/toast.tsx';

/** Watches moves started on a device page even after that page closes. */
export function useAgentMoveWatch() {
  const { daemon } = useData();
  const batches = useAgentMoveBatches().filter((batch) => batch.daemon === daemon);
  const keys = [...new Set(batches.flatMap((batch) => Object.keys(batch.actions)))];
  const { places } = useDeviceAgentPlaces(keys);
  const shown = useRef(new Map<number, { count: number; dismiss: () => void }>());
  const lastDaemon = useRef(daemon);
  useEffect(() => {
    if (lastDaemon.current === daemon) return;
    lastDaemon.current = daemon;
    clearAgentMoveBatches();
    shown.current.clear();
  }, [daemon]);
  useEffect(() => {
    for (const batch of batches) {
      for (const [agent, action] of Object.entries(batch.actions)) {
        const last = places.get(agent)?.last_action;
        if (!last || last.id < action.id || (last.id === action.id && last.state === 'running')) continue;
        finishAgentMove(
          batch.id,
          agent,
          last.id === action.id && last.state === 'failed' ? { name: action.name, reason: last.said } : undefined,
        );
      }
      const failures = Object.values(batch.failures);
      const previous = shown.current.get(batch.id);
      if (failures.length && previous?.count !== failures.length) {
        previous?.dismiss();
        const dismiss = toast(moveBatchFailureText(batch), { tone: 'warning', ms: null });
        shown.current.set(batch.id, { count: failures.length, dismiss });
      }
      if (!batch.pending && !Object.keys(batch.actions).length) {
        shown.current.delete(batch.id);
        clearAgentMoveBatch(batch.id);
      }
    }
  }, [batches, places]);
}
