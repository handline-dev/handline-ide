// What takes a click or hover in an office's picture, as page elements over it (so a card and the app's menu can hang on them). What is
// clicked opens at once, with no walk. Cmd-click docks what it opens on the right, a drag opens it where let go; clicks between targets
// fall through to the floor.
import { PreviewCard as P } from '@base-ui/react/preview-card';
import { useAgents, useNav, useRead, type Dropped } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { AgentLook, AgentView } from '@handline/client';
import { Plus } from 'lucide-react';
import { useState, type DragEvent, useRef, type MouseEvent } from 'react';
import { AgentMenu } from '#src/AgentMenu.tsx';
import { newAgent } from '#src/NewAgent.tsx';
import { askFocus } from '#src/chat/focusAsked.ts';
import { chatOf, withAgent, workspaceOf } from '#src/layout/kinds.tsx';
import { SetGoingButton, useSetGoing } from '#src/chat/agent/SetGoing.tsx';
import { dragsOpen } from '#src/ui/dnd.tsx';
import { NamePicker } from '#src/ui/NamePicker.tsx';
import { closesOnLeave } from '#src/ui/leave.ts';
import { floatingSurface } from '#src/ui/Popover.tsx';
import { useFounder, type Founder } from '#src/town/founder.tsx';
import { escapeWalksNext } from '#src/town/nearKeys.ts';
import { asksOf, tipOf } from '#src/town/marks.ts';
import { newestOf, type House, type Person } from '#src/town/model.ts';
import type { Drawn } from '#src/town/office.ts';
import { type Box, type Cast } from '#src/town/people.ts';
import { nameSize } from '#src/town/Cast.tsx';
import { stageLooks } from '#src/town/crowd.ts';
import { PersonCard, useChanged } from '#src/town/PersonCard.tsx';
import { useWithSeats } from '#src/sidebar/Beside.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import { MyLook } from '#src/town/MyLook.tsx';
import { PapersCard } from '#src/town/PapersCard.tsx';
import { OtherTarget } from '#src/town/OtherPeople.tsx';
import { useOfficeNow, useSpots, type Spot } from '#src/town/spots.ts';
import { useRefs } from '#src/ui/refs.tsx';
import { useDropOn, useDrops } from '#src/town/dropOn.tsx';

/** Cmd-click (Ctrl-click off a Mac): open in a tab bar docked on the right. */
export const pinChord = (e: MouseEvent) => e.metaKey || e.ctrlKey;

/** What the founder's own desk opens: the decisions waiting for them. */
export const DESK = { opens: 'requests', title: 'Requests' };
/** What a team's board opens: its page. The HQ has none. */
export const teamOf = (house: House) => (house.hq ? undefined : { opens: workspaceOf(house.key), title: house.name });

/** A target's look: outlined under the pointer or the keyboard's focus, and all the time while a tab bar shows what it opens. */
export const look = (on: boolean) =>
  `pointer-events-auto absolute cursor-pointer rounded-sm outline-accent ${on ? 'outline' : 'hover:outline focus-visible:outline'}`;

/** A person or its desk: its card while the pointer rests on it, `onShow` on a click (`pin` with Cmd, or from the menu), the agent menu
 *  on a right-click. `agent` is missing only until the list is read. */
function PersonTarget({
  person,
  agent,
  face,
  at,
  shown,
  quiet,
  onShow,
  onTerminal,
  onFiles,
  beside,
}: {
  person: Person;
  agent: AgentView | undefined;
  /** What it is drawn as, for its card's face. */
  face: AgentLook | undefined;
  /** Its key among the targets placed (spotsOf). */
  at: string;
  shown: boolean;
  /** No card opens: the founder is walking. */
  quiet: boolean;
  onShow: (pin: boolean) => void;
  /** Opens its terminal in the town's windows. */
  onTerminal: () => void;
  /** Files were let go on it. */
  onFiles: (dropped: Dropped[]) => void;
  /** Its card lists tasks run beside its own, each a button. */
  beside: boolean;
}) {
  const refs = useRefs();
  // The pointer has rested on it; and, clicked or right-clicked, its card stays shut until the pointer has left. Both end the moment the
  // pointer leaves, so a card never opens late, under the next click; a card with a button keeps open while the pointer crosses to it.
  const [resting, setResting] = useState(false);
  const [used, setUsed] = useState(false);
  // No Wake here: an agent with no session starts on its next task.
  const set = useSetGoing(person.key);
  const going = set?.go === 'wake' ? null : set;
  const changed = useChanged(person.key, resting);
  const me = useMe();
  // A card with a button or a task to open takes the pointer, so the pointer can cross to it.
  const tasks = asksOf(person, agent?.waits_on?.tasks, me).length > 0 || /\bT\d{2,}\b/.test(`${person.why ?? ''} ${person.doing ?? ''}`);
  const takes = !!going || !!changed || beside || tasks;
  const open = resting && !quiet && !used;
  const endRest = () => {
    // A card that shows with a button is closed by its own leave, so the pointer can cross to it; any other rest ends here.
    if (!takes || !open) setResting(false);
    setUsed(false);
  };
  const click = (e: MouseEvent) => {
    setUsed(true);
    onShow(pinChord(e));
  };
  const { onDragStart } = dragsOpen(chatOf(person.key), person.name);
  // Files held on it open its chat; let go on it, they go with its next message.
  const filesOn = useDropOn(() => onShow(false), onFiles);
  const drag = (e: DragEvent) => {
    setUsed(true);
    onDragStart(e);
  };
  const target = (
    <button
      type="button"
      aria-label={refs(tipOf(person))}
      data-at={at}
      className={look(shown)}
      onClick={click}
      draggable
      onDragStart={drag}
      onContextMenu={() => setUsed(true)}
      onPointerLeave={endRest}
      {...filesOn}
    />
  );
  // The app's hover card (ui/HoverCard.tsx) on the same parts, but for one thing: its panel takes no pointer unless it has a button or a task link. In a
  // row of desks a panel that held the pointer would lie over the neighbours and keep them from being hovered or clicked.
  const card = (
    // Only the pointer opens it: the keys' focus comes back here by itself when the menu or a dialog closes.
    <P.Root open={open} onOpenChange={(open, e) => setResting(open && e.reason === 'trigger-hover')}>
      <P.Trigger render={target} delay={300} closeDelay={0} />
      <P.Portal>
        <P.Positioner
          side="right"
          align="start"
          sideOffset={6}
          collisionPadding={8}
          className={`z-50 ${takes ? 'pointer-events-auto' : 'pointer-events-none'}`}
        >
          <P.Popup className={`${floatingSurface} p-1 ${used ? 'transition-none' : ''}`} {...closesOnLeave(() => setResting(false))}>
            <PersonCard
              person={person}
              look={face}
              agent={agent}
              changed={changed}
              action={going && <SetGoingButton agent={person.key} going={going} terminal={{ onClick: onTerminal }} />}
            />
          </P.Popup>
        </P.Positioner>
      </P.Portal>
    </P.Root>
  );
  if (!agent) return card;
  return (
    <AgentMenu agent={agent} opens={chatOf(person.key)} onShow={() => onShow(true)} inTown>
      {card}
    </AgentMenu>
  );
}

export function Targets({
  drawn,
  scale,
  house,
  founder,
  hires = true,
  onOut,
}: {
  drawn: Drawn;
  scale: number;
  /** The newest of its people: the drawing keeps them as they were when it was last drawn. */
  house: House;
  founder: Founder;
  /** The empty desk hires. */
  hires?: boolean;
  /** The door was clicked. */
  onOut: () => void;
}) {
  const { show, pin: keep, shows } = useTownShown();
  const lookOf = (opens: string) => look(shows(opens));
  // While the founder walks, by the keys or to where a click sent it, the pointer is not looking at anyone.
  const walking = useFounder(founder, (me) => !!me?.moving);
  const agents = useAgents().data?.agents;
  // Who has tasks beside its own, as its card draws them: once for the office, not per person.
  const merged = useWithSeats(agents ?? []);
  const besides = new Set(merged.filter((a) => a.beside?.length).map((a) => a.key));
  const workspaces = useRead('workspaces.list', {}).data?.workspaces ?? [];
  const workspace = workspaces.find((w) => w.key === house.key);
  const { nav, addPin } = useNav();
  // Who the HQ's dotted person can bring in: every agent not pinned yet and not sitting there already, the last to change first.
  const unpinned = (agents ?? [])
    .filter((a) => !nav.pins.includes(a.key) && !house.people.some((p) => p.key === a.key))
    .sort((a, b) => Date.parse(b.state_since) - Date.parse(a.state_since));
  const teamOf = (key: string) => {
    const ws = unpinned.find((a) => a.key === key)?.workspace;
    return workspaces.find((w) => w.key === ws)?.name ?? '';
  };
  const nameOf = (key: string) => unpinned.find((a) => a.key === key)?.name ?? key;
  const looks = stageLooks(drawn.stage);
  const { mine, hire, join, desks, papers, spots, others, board } = drawn.cast;
  const door = drawn.front.door;
  const decisions = house.turn;
  const root = useRef<HTMLDivElement>(null);
  const office = useOfficeNow();
  const drops = useDrops();
  useSpots(root, (d) => spotsOf(d, nameSize(scale)), scale);
  const personAt = (s: Box & { person: Person }, id: string) => {
    const found = newestOf(house, s.person);
    // Its card names its team only in an office not its own (the HQ).
    const person = found.team === workspace?.name ? { ...found, team: undefined } : found;
    const opens = chatOf(person.key);
    // Its chat comes up where it is; nobody walks.
    const showPerson = (pin: boolean) => {
      if (pin) return keep(opens, person.name);
      // Opened by a click, it is ready to type in.
      escapeWalksNext(person.key);
      askFocus(person.key);
      show(opens, person.name);
    };
    return (
      <PersonTarget
        key={id}
        person={person}
        agent={agents?.find((a) => a.key === person.key)}
        face={looks.get(person.key)}
        at={id}
        shown={shows(opens)}
        quiet={walking}
        onShow={showPerson}
        onTerminal={() => show(withAgent('shell', person.key), `Terminal · ${person.name}`)}
        onFiles={drops.take(person.key)}
        beside={besides.has(person.key)}
      />
    );
  };
  // Its decisions come up where the founder is; nobody walks.
  const openDesk = (e: MouseEvent<HTMLButtonElement>) => (pinChord(e) ? keep : show)(DESK.opens, DESK.title);
  const hireAgent = () => {
    if (!hire || !workspace) return;
    // Made, its chat comes up ready to type in, as the sidebar's add does.
    void newAgent(workspace).then((key) => {
      if (!key) return;
      askFocus(key);
      show(chatOf(key), 'Chat');
    });
  };
  return (
    <div ref={root} className="pointer-events-none absolute inset-0">
      {/* First, so a person, desk or papers the founder stands over still take the click. */}
      <MyLook founder={founder} ground={() => office?.shown()?.ground ?? null} follow={office?.subscribe} scale={scale} />
      {mine && (
        <button
          type="button"
          title={`Your desk · ${decisions} ${decisions === 1 ? 'decision' : 'decisions'}`}
          data-at="mine"
          className={look(shows(DESK.opens))}
          onClick={openDesk}
          {...dragsOpen(DESK.opens, DESK.title)}
        />
      )}
      {desks.filter(deskTarget).map((d) => personAt(d, `desk-${d.person.key}`))}
      {papers.map((p) => {
        const [opens, title] = [`tasks|${p.person.key}`, `Tasks · ${p.person.name}`];
        const openTasks = (e: MouseEvent) => (pinChord(e) ? keep : show)(opens, title);
        return (
          <PapersCard
            key={`papers-${p.person.key}`}
            person={house.people.find((q) => q.key === p.person.key) ?? p.person}
            list={opens}
            title={title}
            trigger={
              <button
                type="button"
                aria-label={title}
                data-at={`papers-${p.person.key}`}
                className={lookOf(opens)}
                onClick={openTasks}
                {...dragsOpen(opens, title)}
              />
            }
          />
        );
      })}
      {spots.map((s) => personAt(s, `at-${s.person.key}`))}
      {board && workspace && (
        <button
          type="button"
          title={workspace.name}
          data-at="board"
          className={lookOf(workspaceOf(workspace.key))}
          onClick={(e) => (pinChord(e) ? keep : show)(workspaceOf(workspace.key), workspace.name)}
          {...dragsOpen(workspaceOf(workspace.key), workspace.name)}
        />
      )}
      {/* Over the board, which they may stand before. */}
      {others.map(({ person }) => (
        <OtherTarget key={person.key} person={person} data-at={`other-${person.key}`} />
      ))}
      {hire && hires && workspace && (
        <button type="button" title={`Hire an agent for ${workspace.name}`} data-at="hire" className={look(false)} onClick={hireAgent} />
      )}
      {/* The HQ's dotted person: an agent picked here is pinned, so it sits in the HQ. */}
      {join && unpinned.length > 0 && (
        <NamePicker
          everyone={unpinned.map((a) => a.key)}
          likely={unpinned.slice(0, 6).map((a) => a.key)}
          label={nameOf}
          words={(key) => `${nameOf(key)} ${teamOf(key)}`}
          note={teamOf}
          placeholder="Pin an agent"
          onPick={addPin}
          trigger={
            <button
              type="button"
              title="Pin an agent"
              data-at="join"
              className="group pointer-events-auto absolute grid cursor-pointer place-items-center rounded-sm outline-accent focus-visible:outline"
            >
              <Plus size={20} strokeWidth={3} className="text-accent opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100" />
            </button>
          }
        />
      )}
      {drops.takers}
      {door && (
        <button
          type="button"
          title="Go out"
          data-at="door"
          className="pointer-events-auto absolute cursor-pointer rounded-sm outline-accent focus-visible:outline"
          onClick={onOut}
        />
      )}
    </div>
  );
}

/** A box of the picture on the page, a picture pixel wider all round. */
export const padded = (b: Box, pad = 1): Box => ({ x: b.x - pad, y: b.y - pad, w: b.w + 2 * pad, h: b.h + 2 * pad });

/** What of a desk takes the click: the desk while nobody sits there, else the one sitting, never the desk; one sitting facing us is its
 *  own target (at-), which leaves the desk none. */
const deskTarget = (d: Cast['desks'][number]): Box | null => (d.where ? (d.sitter ?? null) : d);

/** How wide "+ Hire" is drawn, in its letters' heights. */
const HIRE_W = 3.4;

/** The empty desk to hire at and its "+ Hire" label under it (`font` picture pixels tall), as one box: either takes the click. */
function hireBox(hire: Box & { name: readonly [number, number] }, font: number): Box {
  const [mid, top] = hire.name;
  const [x0, x1] = [Math.min(hire.x, mid - (font * HIRE_W) / 2), Math.max(hire.x + hire.w, mid + (font * HIRE_W) / 2)];
  return { x: x0, y: hire.y, w: x1 - x0, h: Math.max(hire.y + hire.h, top + font) - hire.y };
}

/** Where each target falls in `drawn`, by its key; `font`, how tall a name is drawn, in picture pixels. */
function spotsOf({ cast, front }: Drawn, font: number): Map<string, Spot> {
  const { mine, hire, join, desks, papers, spots, others, board } = cast;
  return new Map<string, Spot>([
    ...(mine ? [['mine', padded(mine)] as const] : []),
    ...desks.flatMap((d) => {
      const box = deskTarget(d);
      return box ? [[`desk-${d.person.key}`, padded(box)] as const] : [];
    }),
    ...papers.map((p) => [`papers-${p.person.key}`, padded(p)] as const),
    ...spots.map((s) => [`at-${s.person.key}`, padded(s)] as const),
    ...others.map((o) => [`other-${o.person.key}`, padded(o)] as const),
    ...(board ? [['board', padded(board)] as const] : []),
    ...(hire ? [['hire', padded(hireBox(hire, font))] as const] : []),
    ...(join ? [['join', padded(join)] as const] : []),
    ...(front.door ? [['door', padded(front.door, 0)] as const] : []),
  ]);
}
