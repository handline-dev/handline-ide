import { laterWhen, YOUR_TURN } from '@handline/app-core/shared';
import { useShortcut } from '#src/ui/shortcut.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { useSize } from '#src/ui/useSize.ts';
// Requests: what waits on the founder (their turn, rows put off) and what they decided, newest first. Their requests in progress and
// finished are in Tasks (Asked by me). The bell's popover previews the turn and the finished.
import { ListLoading } from '#src/ui/Loading.tsx';
import { useEffect, useRef } from 'react';
import { Hand } from 'lucide-react';
import { useInTown } from '#src/layout/appMode.ts';
import { useNow } from '@handline/app-react';
import type { PendingRequest } from '@handline/client';
import { ProposalView } from '#src/requests/ProposalView.tsx';
import { PromptView } from '#src/requests/PromptView.tsx';
import { TaskTab } from '#src/tools/TaskTab.tsx';
import { foldTurn, isPainted, requestClick, turnKey, turnRow, waitingOrder, laterNext, type RowAim } from '@handline/app-core/requests';
import { goToTurn, openAtAsk, showComment } from '#src/tools/TaskTurn.ts';
import { InCluster } from '#src/connection/clusters.tsx';
import { DetailOpens } from '#src/layout/openTab.tsx';
import { useAllRequests, useTurnCount, type AllRequests } from '#src/requests/shared.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import { BulkButtons, NoPick, PickProvider, usePick } from '#src/requests/RowMenu.tsx';
import { TurnLine } from '#src/requests/rows.tsx';
import { GroupRow } from '#src/requests/GroupRow.tsx';
import { useChosen, type AskedPrompt, type Chosen } from '#src/requests/chosen.ts';
import { Decided } from '#src/requests/Decided.tsx';
import { Done, type EndedAt } from '#src/requests/Done.tsx';
import { BackToList } from '#src/requests/BackToList.tsx';
import { Section } from '#src/requests/Sections.tsx';
import { InProgress, useOpenRequests } from '#src/requests/OpenRequests.tsx';
import { ListPlace } from '#src/requests/listPlace.tsx';
import { TopRow, useWorkspaceFilter } from '#src/requests/TopRow.tsx';
import { ShareAskRows, useShareAsks } from '#src/requests/ShareAskRows.tsx';
import { ShareAskView } from '#src/requests/ShareAskView.tsx';
import { shareKey } from '#src/requests/shareAsk.ts';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { Splitter } from '#src/ui/Splitter.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { useKept } from '@handline/app-react';
import { selectionRoom, WithSelectionBar } from '#src/ui/SelectionBar.tsx';
/** An HR proposal waiting on the founder: the split view shows its detail, as it shows a task. */
const isProposal = (p: PendingRequest) => p.source === 'proposal' && !!p.id && p.task === null; // a run on a task shows its task
/** An agent's permission ask or question with no task: the split view shows its card, answered there. */
const promptOf = (p: PendingRequest): AskedPrompt | undefined =>
  p.source === 'prompt' && p.task === null && p.agent && p.id
    ? { agent: p.agent, id: p.id, at: p.last_at, title: p.title, ask: p.ask }
    : undefined;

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

type TurnFold = ReturnType<typeof foldTurn<At>>[number];
const foldedAt = (f: TurnFold) => ('one' in f ? f.one.p.last_at : (f.rows[0]?.p.last_at ?? ''));

/** Your turn's rows in the daemon's order (newest first), a run that is running standing where its time puts it: a request that
 *  starts running keeps its place instead of dropping to the foot. */
function inTurnOrder(folded: TurnFold[], running: At[]): TurnFold[] {
  const runs: TurnFold[] = running.map((x) => ({ one: x }));
  return [...folded, ...runs].sort((a, b) => foldedAt(b).localeCompare(foldedAt(a)));
}

/** The list keeps at least 320px, and leaves the task at least 360px. */
const fitList = (px: number, size: number) => Math.max(320, Math.min(px, size - 360));

const SHUT_AT_FIRST = false;

/** Every cluster's requests in one list: with several, newest first, each joined one's row with its name; only this Mac's are picked. */
function Requests({ all, routed }: { all: AllRequests; routed: string | null }) {
  const turnCount = useTurnCount();
  // In Town the list opens at what waits, its top, each time: it is opened from the desk to answer it.
  const town = useInTown();
  const own = all.find((a) => a.cluster === '')?.data;
  const several = all.length > 1;
  const r = {
    loaded: !!own?.loaded,
    failed: !!own?.failed,
    retry: () => own?.retry(),
    turn: waitingOrder(all.map((a) => a.data.turn.map((p): At => ({ p, cluster: a.cluster })))),
    // A run the founder allowed stays under Your turn while it runs, with its Stop, in no count.
    running: all.flatMap((a) => a.data.running.map((p): At => ({ p, cluster: a.cluster }))),
    later: all.flatMap((a) => a.data.later.map((x) => ({ x: { p: x.p, cluster: a.cluster }, at: x.at }))),
  };
  // The task view shows beside the list only from 48rem; narrower, a chosen row takes the list's place, with a way back. This one
  // measure decides both columns: a CSS container query beside it reads the unrounded width and could hide the detail it makes room for.
  const box = useRef<HTMLDivElement>(null);
  const shareAsks = useShareAsks();
  // The list's width beside the task, dragged on the handle between them; kept with the tab.
  const [listWidth, setListWidth] = useKept('list-width', 416);
  const boxWidth = useSize(box, (el) => el.clientWidth, Infinity);
  const split = boxWidth >= 48 * parseFloat(getComputedStyle(document.documentElement).fontSize);
  const pick = usePick();
  const requested = useOpenRequests(new Set(r.turn.flatMap((x) => (x.p.task === null ? [] : [x.p.task]))));
  const { workspace, setWorkspace, inWorkspace, inWorkspaceRow, inWorkspaceTask } = useWorkspaceFilter();
  const turn = r.turn.filter((x) => inWorkspaceRow(x.p));
  const running = r.running.filter((x) => inWorkspaceRow(x.p));
  const progress = requested.items.filter(inWorkspaceTask);
  const ended: EndedAt[] = all.flatMap((a) => a.data.ended.map((e) => ({ r: e, cluster: a.cluster })));
  // Folded at start, as Decided is: what is put off is out of the way until it is back, the choice kept.
  const [laterOpen, setLaterOpen] = usePersisted('requests/later-open', SHUT_AT_FIRST);
  const laterShown = r.later.filter((l) => inWorkspaceRow(l.x.p));
  const putOff = laterShown.map((l) => l.x);
  const next = laterNext(laterShown.map((l) => l.at));
  const now = useNow();
  const mine = (xs: At[]) => xs.filter((x) => !x.cluster).map((x) => turnRow(x.p));
  const rows = { turn: mine(turn), later: laterOpen ? mine(putOff) : [] };
  // A picked row that leaves the list (answered, done elsewhere, or folded away) is not picked any more.
  const listed = Object.values(rows)
    .flat()
    .map((x) => x.key)
    .join('|');
  useEffect(() => pick?.keep(new Set(listed.split('|'))), [listed]); // eslint-disable-line react-hooks/exhaustive-deps
  const n = pick?.picked.size ?? 0;
  // The rows the split view shows (a task's, or a proposal), in list order: it steps through them.
  const showable = [...turn, ...running, ...(laterOpen ? putOff : [])].filter(
    (x) => x.p.task !== null || isProposal(x.p) || !!promptOf(x.p),
  );
  const { chosen: held, choose: chooseRow, showFirst, adopt, unknown, open, close } = useChosen(routed);
  const alone = !split && open;
  const { key: chosenKey = null, at: lastAt = 0, task: chosenTask = null, proposal: chosenProposal, prompt: chosenPrompt } = held ?? {};
  const chosenCluster = held?.cluster ?? '';
  const rowOf = (x: At, i: number): Chosen => ({
    key: keyOf(x),
    at: i,
    task: x.p.task,
    proposal: isProposal(x.p) ? Number(x.p.id) : undefined,
    prompt: promptOf(x.p),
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
  const left = found < 0 && (chosenTask !== null || chosenProposal !== undefined || chosenPrompt !== undefined);
  const at = found >= 0 ? found : Math.min(lastAt, Math.max(0, showable.length - 1));
  // Put off, it is still a row, behind the folded Later.
  const folded = found < 0 ? putOff.find((x) => keyOf(x) === chosenKey) : undefined;
  const chosen: At | undefined = folded ?? (left ? undefined : showable[at]);
  const shown = chosen ? chosen.p.task : chosenProposal !== undefined ? null : chosenTask;
  const shownPrompt = chosen ? promptOf(chosen.p) : chosenPrompt && { ...chosenPrompt, gone: true };
  const shownIn = chosen?.cluster ?? chosenCluster;
  // An ask to share a device is no request row of the daemon's: its key names it, and with nothing else to show it shows first.
  const shareRow = [routed, chosenKey].find((k) => k?.startsWith('share:'));
  const sharing = shareRow?.slice('share:'.length) ?? (showable.length === 0 ? shareAsks[0]?.device : undefined);
  const pickShare = (device: string) => chooseRow({ key: shareKey(device), at: lastAt, task: null, cluster: '' });
  // The row shown first counts as chosen, so it too stays when answered (set while rendering: it adjusts state, no effect).
  const first = showable[0];
  if (chosenKey === null && first) showFirst(rowOf(first, 0));
  const ask = shareAsks[0]?.device;
  if (chosenKey === null && !first && ask) showFirst({ key: shareKey(ask), at: 0, task: null, cluster: '' });
  // A row the address named without a choice in this tab (a link, the Town's board) is kept as the list has it, so it too stays.
  const named = unknown ? showable.findIndex((x) => keyOf(x) === routed) : -1;
  if (named >= 0) adopt(rowOf(showable[named], named));
  // From a row that left, Next is the row now in its place and Previous the one above it; past the end, as after a fold, the last.
  const step = (d: number) => {
    const i = left ? Math.min(lastAt, showable.length) + (d > 0 ? 0 : -1) : at + d;
    const next = showable[i];
    if (next) choose(next, i);
  };
  const stepRef = useRef(step);
  useEffect(() => {
    stepRef.current = step;
  });
  // Only while its pane has the keys: not behind the town, nor from a pane beside the one in use.
  useShortcut('requests.next', () => stepRef.current(1));
  useShortcut('requests.prev', () => stepRef.current(-1));
  // Another cluster's row is drawn in it, so its answers and menu go there; it is not picked with this Mac's.
  const line = (x: At, until?: string) => (
    <InCluster key={keyOf(x)} id={x.cluster} dim>
      <NoPick off={!x.cluster}>
        <TurnLine
          p={x.p}
          until={until}
          full
          word={several && <HereWord />}
          chosen={!sharing && !!chosen && isPainted(keyOf(chosen), keyOf(x))}
          onPick={
            x.p.task !== null
              ? () =>
                  click({ key: keyOf(x), task: x.p.task, comment: x.p.source === 'comment' && x.p.id ? Number(x.p.id) : undefined }, () =>
                    choose(x, showable.indexOf(x)),
                  )
              : isProposal(x.p) || promptOf(x.p)
                ? () => choose(x, showable.indexOf(x))
                : undefined
          }
        />
      </NoPick>
    </InCluster>
  );
  const asked = (id: number) => chooseRow({ key: `requested:${id}`, at: lastAt, task: id, cluster: '' });
  const pickDecided = (cluster: string) => (id: number) =>
    click({ key: `${cluster}/decided:${id}`, task: id }, () =>
      chooseRow({ key: `${cluster}/decided:${id}`, at: lastAt, task: id, cluster }),
    );
  return (
    // A pane too narrow for both shows the list, or the chosen row in its place.
    <div ref={box} className="@container flex min-h-0 flex-1">
      <WithSelectionBar
        count={n}
        onClear={() => pick?.clear()}
        onDone={() => pick?.setSelecting(false)}
        actions={<BulkButtons />}
        className={`w-full shrink-0 ${alone ? 'hidden' : ''}`}
        style={split ? { width: fitList(listWidth, boxWidth) } : undefined}
      >
        <TopRow workspace={workspace} setWorkspace={setWorkspace} />
        <ScrollFade keep={town ? undefined : 'requests'} fadeTop={false} className={`min-h-0 flex-1 ${selectionRoom(n)}`}>
          <ListPlace always={town}>
            {r.loaded && (
              <InProgress
                requested={requested}
                items={progress}
                painted={(id) => isPainted(chosenKey, `requested:${id}`)}
                onPick={(id) => click({ key: `requested:${id}`, task: id }, () => asked(id))}
              />
            )}
            {r.failed && <LoadFailed what="Requests" retry={r.retry} className="px-2" />}
            {!r.loaded && !r.failed && <ListLoading label="Loading requests" />}
            {r.loaded && (
              <Section
                title={YOUR_TURN}
                pin="turn"
                icon={<Hand size={14} aria-hidden className="shrink-0 text-waiting" />}
                rows={rows.turn}
                count={workspace ? turn.length + shareAsks.length : turnCount}
                empty={running.length || shareAsks.length ? '' : 'Nothing'}
              >
                <ShareAskRows chosen={sharing ?? null} pick={pickShare} />
                {inTurnOrder(foldTurn(turn), running).map((f) =>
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
              <Done
                items={ended}
                shows={(x) => inWorkspace(x.r.by)}
                painted={(cluster, id) => isPainted(chosenKey, `${cluster}/decided:${id}`)}
                onPick={(cluster, id) => pickDecided(cluster)(id)}
              />
            )}
            {r.loaded && (
              <>
                {laterShown.length > 0 && (
                  <Section
                    title="Later"
                    rows={rows.later}
                    count={laterShown.length}
                    empty=""
                    fold={{
                      open: laterOpen,
                      setOpen: setLaterOpen,
                      end: next && `next ${laterWhen(next, now)}`,
                      fresh: laterShown.some(({ x }) => x.p.new),
                    }}
                  >
                    {laterShown.map(({ x, at: back }) => line(x, 'until' in back ? `until ${laterWhen(back, now)}` : laterWhen(back, now)))}
                  </Section>
                )}
                {all.map((a) => (
                  <InCluster key={a.cluster} id={a.cluster}>
                    <Decided
                      items={a.data.decided}
                      more={a.data.decidedMore}
                      painted={(id) => isPainted(chosenKey, `${a.cluster}/decided:${id}`)}
                      word={several && <HereWord />}
                      onPick={pickDecided(a.cluster)}
                      onPickProposal={(id) =>
                        chooseRow({ key: `${a.cluster}/hr:${id}`, at: lastAt, task: null, proposal: id, cluster: a.cluster })
                      }
                      paintedProposal={(id) => isPainted(chosenKey, `${a.cluster}/hr:${id}`)}
                    />
                  </InCluster>
                ))}
              </>
            )}
          </ListPlace>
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
      <div className={`min-w-0 flex-1 flex-col ${split || alone ? 'flex' : 'hidden'}`}>
        {alone && (shown === null || !!sharing) && <BackToList onBack={close} />}
        <InCluster id={shownIn}>
          <DetailOpens>
            {sharing ? (
              <ShareAskView key={sharing} device={sharing} />
            ) : left && chosenProposal !== undefined ? (
              <ProposalView key={chosenProposal} id={chosenProposal} />
            ) : chosen && isProposal(chosen.p) ? (
              <ProposalView key={chosen.p.id} id={Number(chosen.p.id)} />
            ) : shownPrompt ? (
              <PromptView key={`${shownIn}/${shownPrompt.id}`} {...shownPrompt} />
            ) : shown !== null ? (
              <TaskTab
                key={`${shownIn}/${shown}`}
                id={shown}
                request={{ ask: chosen?.p.ask ?? null }}
                back={alone ? <BackToList onBack={close} inline /> : undefined}
              />
            ) : (
              r.loaded && <p className="m-auto text-sm text-muted">No tasks</p>
            )}
          </DetailOpens>
        </InCluster>
      </div>
    </div>
  );
}
