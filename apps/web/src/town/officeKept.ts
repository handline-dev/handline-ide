// An office as the daemon keeps it (office.get), with the changes made here that are on their way (laid.ts): the layout the founder arranged, which the town draws instead of fitting one, and,
// while nobody has arranged it, the town's own drawing offered for the daemon to keep, so the first change has a layout to start from.
import { useEffect, useEffectEvent, useMemo, useRef } from 'react';
import { saidNo, useFeed, useOfficeChanges, useRead, useWrite } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
import { laidOver } from '#src/town/laid.ts';
import type { Input } from '#src/town/officeWork.ts';
import { sameLayout, type OfficeLayout } from '#src/town/offer.ts';

/** `workspace`'s office as kept, when `on`: `arranged` its layout and version, null when not arranged or not read (`on` off, or a
 *  refusal); undefined until read, so the town does not draw a fitted office it would draw again. */
export function useKeptOffice(workspace: string, on: boolean) {
  useFeed('office', on);
  const read = useRead('office.get', { workspace }, { enabled: on });
  const me = useMe();
  const made = useOfficeChanges(workspace, read.data?.version ?? 0);
  const office = useMemo(() => read.data && laidOver(read.data, made, me), [read.data, made, me]);
  const version = office?.arranged && office.layout ? office.version : null;
  const layout = office?.layout ?? null;
  // One object per version (a read again keeps its layout's identity), so it lays nothing out again.
  const arranged = useMemo<Input['arranged']>(() => (version !== null && layout ? { version, layout } : null), [version, layout]);
  const settled = !on || saidNo(read) || office !== undefined;
  return { arranged: settled ? arranged : undefined, held: on ? (office ?? null) : null };
}

/** Offers `drawn`, the town's drawing of an office nobody arranged, when it differs from what the daemon holds (`held`); the founder's
 *  alone, as the daemon takes it from nobody else. Each drawing is offered once. Returns the last one offered, unless it was refused. */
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
  const { mutate, variables, isError } = offer;
  useEffect(() => {
    const unarranged = owner && held !== null && !held.arranged;
    const fresh = drawn && sent.current !== drawn && !sameLayout(drawn, held?.layout ?? null);
    if (!unarranged || !fresh) return;
    sent.current = drawn;
    mutate({ workspace, layout: drawn });
  }, [owner, held, drawn, workspace, mutate]);
  return isError ? null : (variables?.layout ?? null);
}

/** Whether the daemon holds `offer`, the town's drawing of an office nobody arranged, and no drawing `sent` before it is still on its way,
 *  so arranging goes on from it. One not its owner offers nothing and goes on from what the daemon holds. */
export function holdsDrawn({
  held,
  offer,
  sent,
  owner,
}: {
  held: { arranged: boolean; layout: OfficeLayout | null } | null;
  offer: OfficeLayout | null;
  sent: OfficeLayout | null;
  owner: boolean;
}) {
  if (!offer || !held || held.arranged) return false;
  return !owner || (sameLayout(offer, held.layout) && (!sent || sameLayout(sent, held.layout)));
}

/** An office gone into to arrange it, from its building's menu in the city (CityMenu.tsx): arranging opens once the office is read and has
 *  a layout, for one its rules let arrange it. `asked`: it was gone into to arrange; `held`: the office as read, null till then; `open`
 *  opens arranging, given once it can. `onSettled` hears that the asking is answered, opened or not. */
export function useArrangeAsked({
  asked,
  held,
  open,
  onSettled,
}: {
  asked: boolean;
  held: { may: { arrange: boolean } } | null;
  open: (() => void) | undefined;
  onSettled?: () => void;
}) {
  const settled = asked && !!held && (!!open || !held.may.arrange);
  const answer = useEffectEvent(() => {
    onSettled?.();
    open?.();
  });
  useEffect(() => {
    if (settled) answer();
  }, [settled]);
}
