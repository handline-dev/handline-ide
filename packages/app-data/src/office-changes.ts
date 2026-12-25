// Changing an office: the changes and undos of one office go one after another in the order they were made, each on the version the one
// before it answered with (office-version.ts), and those an office as read does not hold yet are what it is shown with.
import { useCallback, useMemo, useSyncExternalStore } from 'react';
import { replaceEqualDeep, useQueryClient, type QueryClient } from '@tanstack/react-query';
import type { CallParams, Methods } from '@handline/client';
import { officeVersionAhead } from '#src/office-version.ts';
import { useData } from '#src/data-context.ts';
import { writeKey } from '#src/write-spec.ts';
import { useWrite } from '#src/write.ts';

type Params = CallParams<'office.change'>;
type Result = Methods['office.change']['result'];

/** What one office's changes, undos and reset queue under. */
const queueOf = (workspace: string) => `office:${workspace}`;

/** Changes `workspace`'s office by `ops`, after the changes already on their way. */
export function useOfficeChange(workspace: string): (ops: Params['ops']) => Promise<Result> {
  const qc = useQueryClient();
  const { daemon } = useData();
  const { mutateAsync } = useWrite('office.change', queueOf(workspace));
  return useCallback(
    (ops) => mutateAsync({ workspace, base: officeVersionAhead(qc, daemon, workspace), ops }),
    [qc, daemon, workspace, mutateAsync],
  );
}

/** Takes back a change of `workspace`'s office, after the changes on their way. */
export const useOfficeUndo = (workspace: string) => useWrite('office.undo', queueOf(workspace));

/** Resets `workspace`'s office, after the changes on their way. */
export const useOfficeReset = (workspace: string) => useWrite('office.reset', queueOf(workspace));

/** Brings back the arrangement a reset of `workspace`'s office set aside, after the changes on their way. */
export const useOfficeRestore = (workspace: string) => useWrite('office.restore', queueOf(workspace));

/** A change made here: its ops, the version it makes (until it is answered, the one it will if all before it are taken) and when it was
 *  made, in ms. */
export type OfficeMade = { ops: Params['ops']; version: number; at: number };

/** The changes of `workspace`'s office made here that it does not hold at `version`, on their way or taken but not read yet, in order. */
export function useOfficeChanges(workspace: string, version: number): OfficeMade[] {
  const qc = useQueryClient();
  const { daemon } = useData();
  const watch = useMemo(() => watchOf({ qc, daemon, workspace, version }), [qc, daemon, workspace, version]);
  return useSyncExternalStore(watch.subscribe, watch.made);
}

/** The changes as a store, not useMutationState: that tells of one a moment after its press, when the screen has already drawn the piece
 *  let go of at its old place. */
function watchOf({ qc, daemon, workspace, version }: { qc: QueryClient; daemon: string; workspace: string; version: number }) {
  const cache = qc.getMutationCache();
  const mutationKey = writeKey(daemon, 'office.change');
  let held: OfficeMade[] = [];
  const read = () =>
    cache.findAll({ mutationKey }).flatMap(({ state }): OfficeMade[] => {
      const p = state.variables as Params | undefined;
      const on = state.status === 'pending' || state.status === 'success';
      if (!p || !on || p.workspace !== workspace || p.dry_run) return [];
      const makes = (state.data as Result | undefined)?.version ?? p.base + 1;
      return makes > version ? [{ ops: p.ops, version: makes, at: state.submittedAt }] : [];
    });
  return {
    subscribe: (heard: () => void) => cache.subscribe(heard),
    made: () => (held = replaceEqualDeep(held, read())),
  };
}
