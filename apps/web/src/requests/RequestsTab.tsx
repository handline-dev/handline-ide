import { chorded, letterOf } from '@handline/app-core/shared';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { useSize } from '#src/ui/useSize.ts';
// Requests: what waits on the founder (their turn, rows put off) and what they decided, newest first. Their requests in progress and
// finished are in Tasks (Asked by me). The bell's popover previews the turn and the finished.
import { ListLoading } from '#src/ui/Loading.tsx';
import { useContext, useEffect, useRef } from 'react';
import { useInTown } from '#src/layout/appMode.ts';
import type { PendingRequest } from '@handline/client';
import { ProposalView } from '#src/requests/ProposalView.tsx';
import { ReviewOfferView } from '#src/requests/ReviewOfferView.tsx';
import { TaskTab } from '#src/tools/TaskTab.tsx';
import { isPainted, laterWords, requestClick, turnKey, turnRow, type RowAim } from '@handline/app-core/requests';
import { goToTurn, openAtAsk, showComment } from '#src/tools/TaskTurn.ts';
import type { useRequests } from '#src/requests/data.ts';
import { InCluster } from '#src/connection/clusters.tsx';
import { DetailOpens, PaneFocused } from '#src/layout/openTab.tsx';
import { useAllRequests, useTurnCount, type AllRequests } from '#src/requests/shared.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import { BulkButtons, NoPick, PickProvider, usePick } from '#src/requests/RowMenu.tsx';
import { TurnLine } from '#src/requests/rows.tsx';
import { foldTurn, GroupRow } from '#src/requests/GroupRow.tsx';
import { useChosen, type Chosen } from '#src/requests/chosen.ts';
import { Decided } from '#src/requests/Decided.tsx';
import { Section } from '#src/requests/Sections.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { Splitter } from '#src/ui/Splitter.tsx';
import { useTabState } from '#src/persist/tabState.ts';
import { YOUR_TURN } from '#src/requests/words.ts';
import { selectionRoom, WithSelectionBar } from '#src/ui/SelectionBar.tsx';
/** An HR proposal waiting on the founder: the split view shows its detail, as it shows a task. */
const isProposal = (p: PendingRequest) => p.source === 'proposal' && !!p.id;
/** A step-down offer: the split view shows it as it shows a proposal. */
const offerAt = (p: PendingRequest) => {
  const w = p.warning;
  return w?.kind === 'review' && w.agent && w.work ? { agent: w.agent, work: w.work } : undefined;
};

/** `chosen`: the row key in the tab's address, or null. */
export function RequestsTab({ chosen }: { chosen: string | null }) {
  return (
    <PickProvider>
      <Requests all={useAllRequests() ?? []} routed={chosen} />
    </PickProvider>
  );
}

/** A row and the cluster it is from ('' for this Mac's). */
type At = { p: PendingRequest; cluster: string };
const keyOf = (x: At) => (x.cluster ? `${x.cluster}/${turnKey(x.p)}` : turnKey(x.p));

/** The list keeps at least 320px, and leaves the task at least 360px. */
const fitList = (px: number, size: number) => Math.max(320, Math.min(px, size - 360));

/** Every cluster's requests in one list: with several, newest first, each joined one's row with its name; only this Mac's are picked. */
function Requests({ all, routed }: { all: AllRequests; routed: string | null }) {
  const turnCount = useTurnCount();
  // In Town the list opens at what waits, its top, each time: it is opened from the desk to answer it.
  const town = useInTown();
  const own = all.find((a) => a.cluster === '')?.data;
  const several = all.length > 1;
  const merged = (of: (d: ReturnType<typeof useRequests>) => PendingRequest[]): At[] => {
    const xs = all.flatMap((a) => of(a.data).map((p) => ({ p, cluster: a.cluster })));
    return several ? xs.sort((a, b) => b.p.last_at.localeCompare(a.p.last_at)) : xs;
  };
  const r = {
    loaded: !!own?.loaded,
    failed: !!own?.failed,
    retry: () => own?.retry(),
    turn: merged((d) => d.turn),
    later: all.flatMap((a) => a.data.later.map((x) => ({ x: { p: x.p, cluster: a.cluster }, at: x.at }))),
  };
  // The task view shows beside the list only from 48rem (@3xl); narrower, a row opens its task the standard way.
  const box = useRef<HTMLDivElement>(null);
  // The list's width beside the task, dragged on the handle between them; kept with the tab.
  const [listWidth, setListWidth] = useTabState('list-width', 416);
  const boxWidth = useSize(box, (el) => el.clientWidth, Infinity);
  const split = boxWidth >= 48 * parseFloat(getComputedStyle(document.documentElement).fontSize);
  const pick = usePick();
  const mine = (xs: At[]) => xs.filter((x) => !x.cluster).map((x) => turnRow(x.p));
  const rows = { turn: mine(r.turn), later: mine(r.later.map((l) => l.x)) };
  // A picked row that leaves the list (answered, or done elsewhere) is not picked any more.
  const listed = Object.values(rows)
    .flat()
    .map((x) => x.key)
    .join('|');
  useEffect(() => pick?.keep(new Set(listed.split('|'))), [listed]); // eslint-disable-line react-hooks/exhaustive-deps
  const n = pick?.picked.size ?? 0;
  // The rows the split view shows (a task's, or a proposal), in list order: it steps through them.
  const showable = [...r.turn, ...r.later.map((l) => l.x)].filter((x) => x.p.task !== null || isProposal(x.p) || !!offerAt(x.p));
  const { chosen: held, choose: chooseRow, showFirst } = useChosen(routed);
  const {
    key: chosenKey = null,
    at: lastAt = 0,
    task: chosenTask = null,
    proposal: chosenProposal,
    offer: chosenOffer,
    answered,
  } = held ?? {};
  const chosenCluster = held?.cluster ?? '';
  const rowOf = (x: At, i: number): Chosen => ({
    key: keyOf(x),
    at: i,
    task: x.p.task,
    proposal: isProposal(x.p) ? Number(x.p.id) : undefined,
    offer: offerAt(x.p),
    cluster: x.cluster,
  });
  const choose = (x: At, i: number) => chooseRow(rowOf(x, i));
  // A click: a row of the task already beside the list brings its own content into view there, not the task again (requestClick).
  const click = (aim: RowAim, pick: () => void) => {
    const { scroll } = requestClick(shown, aim);
    if (scroll === null && aim.task !== null) openAtAsk(aim.task, aim.comment);
    pick();
    if (scroll === 'turn') goToTurn(aim.task!, 'instant');
    else if (scroll) showComment(scroll.comment, 'instant');
  };
  const found = showable.findIndex((x) => keyOf(x) === chosenKey);
  // A shown row that left the list (answered, put off) stays shown; until one is chosen, the first.
  const left = found < 0 && (chosenTask !== null || chosenProposal !== undefined || chosenOffer !== undefined);
  const at = found >= 0 ? found : Math.min(lastAt, Math.max(0, showable.length - 1));
  const otherChosen = chosenProposal !== undefined || !!chosenOffer;
  const shown = !left ? (showable[at]?.p.task ?? null) : otherChosen ? null : chosenTask;
  const chosen: At | undefined = left ? undefined : showable[at];
  const shownIn = left ? chosenCluster : (chosen?.cluster ?? '');
  // The row shown first counts as chosen, so it too stays when answered (set while rendering: it adjusts state, no effect).
  const first = showable[0];
  if (chosenKey === null && first) showFirst(rowOf(first, 0));
  // From a row that left, Next is the row now in its place and Previous the one above it.
  const step = (d: number) => {
    const i = left ? lastAt + (d > 0 ? 0 : -1) : at + d;
    const next = showable[i];
    if (next) choose(next, i);
  };
  const stepRef = useRef(step);
  useEffect(() => {
    stepRef.current = step;
  });
  // Only while its pane has the keys: not behind the town, nor from a pane beside the one in use.
  const keys = useContext(PaneFocused);
  useEffect(() => {
    if (!keys) return;
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      const typing = t?.closest('input, textarea, select') || t?.isContentEditable;
      if (typing || chorded(e) || e.shiftKey) return;
      if (letterOf(e) === 'j') stepRef.current(1);
      else if (letterOf(e) === 'k') stepRef.current(-1);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [keys]);
  // Another cluster's row is drawn in it, so its answers and menu go there; it is not picked with this Mac's.
  const line = (x: At, until?: string) => (
    <InCluster key={keyOf(x)} id={x.cluster} dim>
      <NoPick off={!x.cluster}>
        <TurnLine
          p={x.p}
          until={until}
          full
          word={several && <HereWord />}
          chosen={!!chosen && isPainted(keyOf(chosen), keyOf(x))}
          onPick={
            !split
              ? undefined
              : x.p.task !== null
                ? () =>
                    click({ key: keyOf(x), task: x.p.task, comment: x.p.source === 'comment' && x.p.id ? Number(x.p.id) : undefined }, () =>
                      choose(x, showable.indexOf(x)),
                    )
                : isProposal(x.p) || offerAt(x.p)
                  ? () => choose(x, showable.indexOf(x))
                  : undefined
          }
        />
      </NoPick>
    </InCluster>
  );
  return (
    // A pane too narrow for both keeps the list alone.
    <div ref={box} className="@container flex min-h-0 flex-1">
      <WithSelectionBar
        count={n}
        onClear={() => pick?.clear()}
        actions={<BulkButtons />}
        className="w-full shrink-0"
        style={split ? { width: fitList(listWidth, boxWidth) } : undefined}
      >
        <ScrollFade keep={town ? undefined : 'requests'} fadeTop={false} className={`min-h-0 flex-1 ${selectionRoom(n)}`}>
          <div className="flex flex-col gap-6 pb-4 text-sm">
            {r.failed && <LoadFailed what="Requests" retry={r.retry} className="px-2" />}
            {!r.loaded && !r.failed && <ListLoading label="Loading requests" />}
            {r.loaded && (
              <Section title={YOUR_TURN} rows={rows.turn} count={turnCount} empty="Nothing waits on you.">
                {foldTurn(r.turn).map((f) =>
                  'one' in f ? (
                    line(f.one)
                  ) : (
                    <GroupRow key={`group:${f.kind}`} kind={f.kind} rows={f.rows.map((y) => y.p)}>
                      {f.rows.map((y) => line(y))}
                    </GroupRow>
                  ),
                )}
              </Section>
            )}
            {r.loaded && (
              <>
                {r.later.length > 0 && (
                  <Section title="Later" rows={rows.later} count={r.later.length} empty="">
                    {r.later.map(({ x, at: back }) => line(x, laterWords(back)))}
                  </Section>
                )}
                {all.map((a) => (
                  <InCluster key={a.cluster} id={a.cluster}>
                    <Decided
                      items={a.data.decided}
                      more={a.data.decidedMore}
                      painted={(id) => isPainted(chosenKey, `${a.cluster}/decided:${id}`)}
                      word={several && <HereWord />}
                      onPick={
                        split
                          ? (id) =>
                              click({ key: `${a.cluster}/decided:${id}`, task: id }, () =>
                                chooseRow({ key: `${a.cluster}/decided:${id}`, at: lastAt, task: id, cluster: a.cluster }),
                              )
                          : undefined
                      }
                      onPickProposal={
                        split
                          ? (id) => chooseRow({ key: `${a.cluster}/hr:${id}`, at: lastAt, task: null, proposal: id, cluster: a.cluster })
                          : undefined
                      }
                      paintedProposal={(id) => isPainted(chosenKey, `${a.cluster}/hr:${id}`)}
                      onPickWarning={
                        split
                          ? (w) =>
                              chooseRow({
                                key: `${a.cluster}/wa:${w.id}@${w.at}`,
                                at: lastAt,
                                task: null,
                                offer: { agent: w.review!.agent, work: w.review!.work },
                                answered: w,
                                cluster: a.cluster,
                              })
                          : undefined
                      }
                      paintedWarning={(w) => isPainted(chosenKey, `${a.cluster}/wa:${w.id}@${w.at}`)}
                    />
                  </InCluster>
                ))}
              </>
            )}
          </div>
        </ScrollFade>
      </WithSelectionBar>
      {/* The same handle as between panes and beside the sidebar. */}
      {split && (
        <Splitter
          axis="x"
          container={box}
          percent={(listWidth / boxWidth) * 100}
          onMove={(at, size) => setListWidth(fitList(at, size))}
          onStep={(d) => setListWidth((w) => fitList(w + d * 16, boxWidth))}
          label="Resize the list"
        />
      )}
      <div className="hidden min-w-0 flex-1 flex-col @3xl:flex">
        <InCluster id={shownIn}>
          <DetailOpens>
            {left && chosenProposal !== undefined ? (
              <ProposalView key={chosenProposal} id={chosenProposal} />
            ) : left && chosenOffer ? (
              <ReviewOfferView
                key={`${chosenOffer.agent}/${chosenOffer.work}/${answered?.at ?? ''}`}
                {...chosenOffer}
                answered={answered}
              />
            ) : chosen && offerAt(chosen.p) ? (
              <ReviewOfferView key={keyOf(chosen)} {...offerAt(chosen.p)!} />
            ) : chosen && isProposal(chosen.p) ? (
              <ProposalView key={chosen.p.id} id={Number(chosen.p.id)} />
            ) : shown !== null ? (
              <TaskTab key={`${shownIn}/${shown}`} id={shown} request={{ ask: chosen?.p.ask ?? null }} />
            ) : (
              r.loaded && <p className="m-auto text-sm text-muted">No task to show.</p>
            )}
          </DetailOpens>
        </InCluster>
      </div>
    </div>
  );
}
