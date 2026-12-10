// An office as the daemon keeps it (office.get): the layout the founder arranged, which the town draws instead of fitting one, and,
// while nobody has arranged it, the town's own drawing offered for the daemon to keep, so the first change has a layout to start from.
import { useEffect, useMemo, useRef } from 'react';
import { useFeed, useRead, useWrite } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import type { Input } from '#src/town/officeWork.ts';
import { sameLayout, type OfficeLayout } from '#src/town/offer.ts';

/** `workspace`'s office as kept, when `on`: `arranged` its layout and version, null when not arranged or not read (`on` off, or a
 *  refusal); undefined until read, so the town does not draw a fitted office it would draw again. */
export function useKeptOffice(workspace: string, on: boolean) {
  useFeed('office', on);
  const read = useRead('office.get', { workspace }, { enabled: on });
  const office = read.data;
  const version = office?.arranged && office.layout ? office.version : null;
  const layout = office?.layout ?? null;
  // One object per version (a read again keeps its layout's identity), so it lays nothing out again.
  const arranged = useMemo<Input['arranged']>(() => (version !== null && layout ? { version, layout } : null), [version, layout]);
  const settled = !on || read.isError || office !== undefined;
  return { arranged: settled ? arranged : undefined, held: on ? (office ?? null) : null };
}

/** Offers `drawn`, the town's drawing of an office nobody arranged, when it differs from what the daemon holds (`held`); the founder's
 *  alone, as the daemon takes it from nobody else. Each drawing is offered once. */
export function useOfferOffice({
  workspace,
  held,
  drawn,
}: {
  workspace: string;
  held: { arranged: boolean; layout: OfficeLayout | null } | null;
  drawn: OfficeLayout | null | undefined;
}) {
  const owner = useHello()?.role === 'owner';
  const offer = useWrite('office.offer');
  const sent = useRef<OfficeLayout | null>(null);
  const { mutate } = offer;
  useEffect(() => {
    const unarranged = owner && held !== null && !held.arranged;
    const fresh = drawn && sent.current !== drawn && !sameLayout(drawn, held?.layout ?? null);
    if (!unarranged || !fresh) return;
    sent.current = drawn;
    mutate({ workspace, layout: drawn });
  }, [owner, held, drawn, workspace, mutate]);
}
