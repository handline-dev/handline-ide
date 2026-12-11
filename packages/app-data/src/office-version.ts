// Which version of an office (office.get) a change is made on: the newest read, or one a change or an undo sent from here answered with
// that is not read yet.
import type { QueryClient } from '@tanstack/react-query';
import type { Methods } from '@handline/client';
import { keyOf } from '#src/reads.ts';
import { writeKey } from '#src/write-spec.ts';

type Sent = { workspace?: string; dry_run?: boolean; base?: number };

/** The changes and undos of `workspace`'s office sent from here and not let go of yet, the dry runs left out. */
const sentTo = (qc: QueryClient, d: string, workspace: string) =>
  (['office.change', 'office.undo'] as const)
    .flatMap((method) => qc.getMutationCache().findAll({ mutationKey: writeKey(d, method) }))
    .filter(({ state }) => {
      const p = state.variables as Sent | undefined;
      return p?.workspace === workspace && !p.dry_run;
    });

/** The newest version of `workspace`'s office known here. */
export function officeVersion(qc: QueryClient, d: string, workspace: string): number {
  const read = qc.getQueryData<Methods['office.get']['result']>(keyOf(d, 'office.get', { workspace }))?.version ?? 0;
  const answered = sentTo(qc, d, workspace).map(({ state }) => (state.data as { version: number } | undefined)?.version ?? 0);
  return Math.max(read, ...answered);
}

/** The version `workspace`'s office will be at once all that is on its way is taken; past what any of it was made on, so no two changes on
 *  their way are one and the same call (useWrite joins those). */
export function officeVersionAhead(qc: QueryClient, d: string, workspace: string): number {
  const onWay = sentTo(qc, d, workspace).filter(({ state }) => state.status === 'pending');
  const past = onWay.map(({ state }) => ((state.variables as Sent).base ?? 0) + 1);
  return Math.max(officeVersion(qc, d, workspace) + onWay.length, ...past);
}
