import { chorded, letterOf } from '@handline/app-core';
import { useSize } from '#src/ui/useSize.ts';
// Requests: what waits on the founder (their turn, rows put off) and what they decided, newest first. Their requests in progress and
// finished are in Tasks (My requests). The bell's popover previews the turn and the finished.
import { ListLoading } from '#src/ui/Loading.tsx';
import { AnimatePresence, motion } from 'framer-motion';
import { Children, isValidElement, useContext, useEffect, useRef, type ReactNode } from 'react';
import { spring } from '#src/motion.ts';
import type { PendingRequest, RequestsDecision } from '@handline/client';
import { ProposalView } from '#src/requests/ProposalView.tsx';
import { ReviewOfferView } from '#src/requests/ReviewOfferView.tsx';
import { TaskTab } from '#src/tools/TaskTab.tsx';
import { Button } from '#src/ui/Button.tsx';
import { useNameOf } from '@handline/app-data';
import {
  isPainted,
  laterWords,
  pickAllState,
  pickGroup,
  requestClick,
  turnKey,
  turnRow,
  type Picked,
  type RowAim,
} from '@handline/app-core';
import { goToTurn, openAtAsk, showComment } from '#src/tools/TaskTurn.ts';
import { isAlert } from '#src/requests/warnings.ts';
import { showMoreDecided, type useRequests } from '#src/requests/data.ts';
import { InCluster } from '#src/connection/clusters.tsx';
import { PaneFocused } from '#src/layout/openTab.tsx';
import { useAllRequests, useTurnCount, type AllRequests } from '#src/requests/shared.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import { BulkButtons, NoPick, PickProvider, usePick } from '#src/requests/RowMenu.tsx';
import { TurnLine } from '#src/requests/rows.tsx';
import { DecidedLine, DecidedProposal } from '#src/requests/DecidedRows.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { Splitter } from '#src/ui/Splitter.tsx';
import { useTabState } from '#src/persist/tabState.ts';
import { selectionRoom, WithSelectionBar } from '#src/ui/SelectionBar.tsx';

/** A section's rows: one that comes or goes opens or closes its height, and the rest move to their new places (a row whose time
 *  changed moves to its new place in the order). */
function Rows({ children }: { children?: ReactNode }) {
  return (
    <div className="flex flex-col">
      <AnimatePresence initial={false}>
        {Children.map(children, (c) =>
          isValidElement(c) ? (
            <motion.div
              key={c.key}
              layout="position"
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: 'auto', opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={spring}
              className="overflow-hidden"
            >
              {c}
            </motion.div>
          ) : null,
        )}
      </AnimatePresence>
    </div>
  );
}

/** A section of the list. Its title holds a box that picks every row of it, beside picks in other sections. */
function Section({
  title,
  rows,
  count = rows.length,
  empty,
  action,
  children,
}: {
  title: string;
  /** The rows it picks from; `count`, every row it shows (another cluster's too). */
  rows: Picked[];
  count?: number;
  empty: string;
  action?: ReactNode;
  children?: ReactNode;
}) {
  const pick = usePick();
  // The box stands for one kind: the kind picked, else the top row's.
  const kind = pick?.picked.values().next().value ?? rows[0];
  const ofKind = kind ? rows.filter((r) => pickGroup(r) === pickGroup(kind)) : rows;
  const all = pick ? pickAllState(ofKind, pick.picked) : 'none';
  return (
    <section className="flex flex-col">
      {/* The section's name stays under the tab bar while its rows pass below it. */}
      <h2 className="sticky top-0 z-20 flex min-h-9 items-center gap-2.5 border-b border-border bg-bg px-2 text-sm font-medium text-fg">
        {pick && rows.length > 0 && (
          <input
            type="checkbox"
            aria-label={`Pick every row of ${title}`}
            title={`Pick every row of ${title}`}
            checked={all === 'all'}
            ref={(box) => {
              if (box) box.indeterminate = all === 'some';
            }}
            onChange={() => pick.pickAll(ofKind, all !== 'all')}
            className="size-4 accent-accent"
          />
        )}
        <span>{title}</span>
        <span className="flex-1 text-muted tabular-nums">{count > 0 ? count : ''}</span>
        {action}
      </h2>
      <Rows>{children}</Rows>
      {count === 0 && <p className="px-2 py-3 text-muted">{empty}</p>}
    </section>
  );
}

/** An HR proposal waiting on the founder: the split view shows its detail, as it shows a task. */
const isProposal = (p: PendingRequest) => p.source === 'proposal' && !!p.id;
/** A step-down offer: the split view shows it as it shows a proposal. */
const offerAt = (p: PendingRequest) => {
  const w = p.warning;
  return w?.kind === 'review' && w.agent && w.work ? { agent: w.agent, work: w.work } : undefined;
};

export function RequestsTab() {
  return (
    <PickProvider>
      <Requests all={useAllRequests() ?? []} />
    </PickProvider>
  );
}

/** A row and the cluster it is from ('' for this Mac's). */
type At = { p: PendingRequest; cluster: string };
const keyOf = (x: At) => (x.cluster ? `${x.cluster}/${turnKey(x.p)}` : turnKey(x.p));

/** The list keeps at least 320px, and leaves the task at least 360px. */
const fitList = (px: number, size: number) => Math.max(320, Math.min(px, size - 360));

/** Every cluster's requests in one list: with several, newest first, each joined one's row with its name; only this Mac's are picked. */
function Requests({ all }: { all: AllRequests }) {
  const turnCount = useTurnCount();
  const own = all.find((a) => a.cluster === '')?.data;
  const several = all.length > 1;
  const merged = (of: (d: ReturnType<typeof useRequests>) => PendingRequest[]): At[] => {
    const xs = all.flatMap((a) => of(a.data).map((p) => ({ p, cluster: a.cluster })));
    return several ? xs.sort((a, b) => b.p.last_at.localeCompare(a.p.last_at)) : xs;
  };
  const r = {
    loaded: !!own?.loaded,
    failed: !!own?.failed,
    turn: merged((d) => d.turn.filter((p) => !isAlert(p))),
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
  type Chosen = {
    key: string | null;
    at: number;
    task: number | null;
    proposal?: number;
    offer?: { agent: string; work: string };
    cluster: string;
  };
  // Kept with the tab, so leaving Requests and coming back shows the same row.
  const [
    { key: chosenKey, at: lastAt, task: chosenTask, proposal: chosenProposal, offer: chosenOffer, cluster: chosenCluster },
    setChosen,
  ] = useTabState<Chosen>('chosen', {
    key: null,
    at: 0,
    task: null,
    cluster: '',
  });
  const choose = (x: At, i: number) =>
    setChosen({
      key: keyOf(x),
      at: i,
      task: x.p.task,
      proposal: isProposal(x.p) ? Number(x.p.id) : undefined,
      offer: offerAt(x.p),
      cluster: x.cluster,
    });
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
  if (chosenKey === null && first) choose(first, 0);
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
        <ScrollFade keep="requests" fadeTop={false} className={`min-h-0 flex-1 ${selectionRoom(n)}`}>
          <div className="flex flex-col gap-6 pb-4 text-sm">
            {r.failed && <p className="px-2 text-danger">Requests did not load.</p>}
            {!r.loaded && !r.failed && <ListLoading label="Loading requests" />}
            {r.loaded && (
              <Section title="Your turn" rows={rows.turn} count={turnCount} empty="Nothing waits on you.">
                {r.turn.map((p) => line(p))}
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
                                setChosen({ key: `${a.cluster}/decided:${id}`, at: lastAt, task: id, cluster: a.cluster }),
                              )
                          : undefined
                      }
                      onPickProposal={
                        split
                          ? (id) => setChosen({ key: `${a.cluster}/hr:${id}`, at: lastAt, task: null, proposal: id, cluster: a.cluster })
                          : undefined
                      }
                      paintedProposal={(id) => isPainted(chosenKey, `${a.cluster}/hr:${id}`)}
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
          {left && chosenProposal !== undefined ? (
            <ProposalView key={chosenProposal} id={chosenProposal} />
          ) : left && chosenOffer ? (
            <ReviewOfferView key={`${chosenOffer.agent}/${chosenOffer.work}`} {...chosenOffer} />
          ) : chosen && offerAt(chosen.p) ? (
            <ReviewOfferView key={keyOf(chosen)} {...offerAt(chosen.p)!} />
          ) : chosen && isProposal(chosen.p) ? (
            <ProposalView key={chosen.p.id} id={Number(chosen.p.id)} />
          ) : shown !== null ? (
            <TaskTab key={`${shownIn}/${shown}`} id={shown} />
          ) : (
            r.loaded && <p className="m-auto text-sm text-muted">No task to show.</p>
          )}
        </InCluster>
      </div>
    </div>
  );
}

/** What the founder decided, newest first, as requests.view lays it out: a task's question, their answer and what came of it, or a
 *  proposal they settled. Show more asks for ten more. */
function Decided({
  items,
  more,
  painted,
  onPick,
  onPickProposal,
  paintedProposal,
  word,
}: {
  items: RequestsDecision[];
  more: boolean;
  painted: (task: number) => boolean;
  onPick?: (task: number) => void;
  onPickProposal?: (id: number) => void;
  paintedProposal: (id: number) => boolean;
  word?: ReactNode;
}) {
  const nameOf = useNameOf();
  // Another cluster's decisions show only when there are some, under a heading with its name.
  if (!items.length) return word ? null : <Section title="Decided" rows={[]} empty="Nothing decided yet." />;
  return (
    <section className="flex flex-col">
      <h2 className="sticky top-0 z-20 flex min-h-9 items-center justify-between gap-2 border-b border-border bg-bg px-2 text-sm font-medium text-fg">
        Decided
        {word}
      </h2>
      <Rows>
        {items.map((d) =>
          d.task ? (
            <DecidedLine
              key={`task:${d.task.id}`}
              t={d.task}
              who={nameOf(d.task.to)}
              chosen={painted(d.task.id)}
              fresh={d.new}
              onPick={onPick && (() => onPick(d.task!.id))}
            />
          ) : d.proposal ? (
            <DecidedProposal
              key={`hr:${d.proposal.id}`}
              x={d.proposal}
              chosen={paintedProposal(d.proposal.id)}
              onPick={onPickProposal && (() => onPickProposal(d.proposal!.id))}
            />
          ) : null,
        )}
      </Rows>
      {more && (
        <Button variant="ghost" className="mt-2 self-center" onClick={showMoreDecided}>
          Show more
        </Button>
      )}
    </section>
  );
}
