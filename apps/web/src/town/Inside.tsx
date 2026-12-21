// A workspace's office: a 3D room as pixel art (room.ts, fit.ts, scene3d.ts, people.ts), the view following the founder (founder.tsx).
// A click on a person, a desk or its papers opens its chat or tasks; on the floor it walks there. Standing beside one opens the same in the
// nearby window; the empty desk hires. Targets.tsx lays the clickables over the picture; Escape never leaves.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { workspaceOf } from '#src/layout/kinds.tsx';
import { spaceOf, useCluster } from '#src/connection/clusters.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import { Layer } from '#src/town/Layer.tsx';
import type { House } from '#src/town/model.ts';
import { Marks } from '#src/town/Marks.tsx';
import { DESK, Targets } from '#src/town/Targets.tsx';
import { SLAB, SQUARE } from '#src/town/room.ts';
import { Lawn } from '#src/town/Lawn.tsx';
import { EVENING_YARD } from '#src/town/palette.ts';
import type { Way } from '#src/town/door.tsx';
import { useFounder, useWalker } from '#src/town/founder.tsx';
import type { Spot as FloorSpot } from '#src/town/walk.ts';
import { stopOf, useOffice, type Drawn, type Office } from '#src/town/office.ts';
import { useSteady } from '#src/town/steady.ts';
import { KindsOf, screenKind } from '#src/town/monitors.tsx';
import { Globes } from '#src/town/Globes.tsx';
import { stageLooks, useCrowd, usePlaced, useToDesks, type Crowd } from '#src/town/crowd.ts';
import { useErrands } from '#src/town/errands.ts';
import { useWithOthers } from '#src/town/others.ts';
import { fitAround, litFrame, roomFit } from '#src/town/pan.ts';
import { wholePixels } from '#src/town/gl.ts';
import { Followed } from '#src/town/Followed.tsx';
import { useTownKeys } from '#src/town/camera.tsx';
import { openPalette } from '#src/palette/store.ts';
import type { Pair } from '#src/town/zoom.ts';
import { OfficeItems, RoomMenu, useDensity, type OfficeActions, type Offices } from '#src/town/RoomMenu.tsx';
import type { Density } from '#src/town/fit.ts';
import { InBar } from '#src/town/TownBar.tsx';
import { useCheers } from '#src/town/cheers.ts';
import { Bubbles, JoinOutline, Names, OFFICE_SCALE, People, useSeeThrough, useThroughDoor } from '#src/town/Cast.tsx';
import { NearWindow } from '#src/town/NearWindow.tsx';
import { facingTo, nearOf, pushesInto, squareOf, thingsOf } from '#src/town/near.ts';
import { useLayout } from '#src/town/layout.ts';
import { hasMeeting } from '#src/town/plan.ts';
import { FloorCursor, useFloorCursor, useOfficeZoom, useScreenRatio, ZoomPill } from '#src/town/officeView.tsx';
import { OfficeDoor, OfficePicture } from '#src/town/OfficePicture.tsx';
import { Spotlight, useSpot } from '#src/town/Spotlight.tsx';
import { SPOT_PAD, type SpotKeys } from '#src/town/lit.ts';
import { OfficeNow } from '#src/town/spots.ts';
import { holdsDrawn, useArrangeAsked, useKeptOffice, useOfferOffice } from '#src/town/officeKept.ts';
import { offOf, type Off } from '#src/town/laid.ts';
import { ArrangeLayers } from '#src/town/Arrange.tsx';
import { ArrangePanel, type OfficeShape } from '#src/town/ArrangePanel.tsx';
import { Hanging, hangsOn } from '#src/town/Hanging.tsx';
import { OfficeHistory } from '#src/town/OfficeHistory.tsx';
import { Told } from '#src/town/Told.tsx';
import { wayOut } from '#src/town/moves.ts';
import { useNarrow } from '#src/ui/narrow.ts';
import { ContextMenu } from '#src/ui/Menu.tsx';
import type { Office as KeptOffice } from '@handline/client';
import { useHello } from '@handline/app-react';
import { pressOf, useArrange, useArrangeKeys, type Held } from '#src/town/useArrange.ts';
import { usePan } from '#src/town/arrangePan.ts';
import { useLookAround } from '#src/town/lookAround.ts';
import { useSize } from '#src/ui/useSize.ts';

/** What a team's board opens: its page. The HQ has none. */
const teamOf = (house: House) => (house.hq ? undefined : { opens: workspaceOf(house.key), title: house.name });

/** No piece off from where it is drawn. */
const NONE_OFF: Off = new Map();
/** How much of the pane's bottom a phone's history keeps clear of: the zoom. */
const HISTORY_CLEAR = 56;

type Props = {
  house: House;
  /** The founder walked in by the door, which then shuts behind it. */
  cameIn: boolean;
  onBack: () => void;
  /** An example office (tour.ts): to look at and walk in, with nothing that reaches a real agent. */
  demo?: boolean;
  /** What is lit, the rest dimmed (Spotlight.tsx). */
  spot?: SpotKeys | null;
  /** An example office's layout, wide when left out. Given, the office is a preview of it: its people go without names, which would cover the
   *  signs of its rooms as small as it is. */
  shown?: Density;
  /** The offices to go to from here. */
  offices?: Offices;
  /** The room is first drawn. */
  onShown?: () => void;
  /** Gone in to arrange it: arranging opens once the office is read, for one its rules let; `onArranging` hears that it was settled. */
  arrange?: boolean;
  onArranging?: () => void;
  /** Arranges the city's buildings. */
  onArrangeCity?: () => void;
};

export function Inside(props: Props) {
  const { house, demo = false, shown, offices } = props;
  const crowd = useCrowd();
  // One size whatever the room or the pane: a room smaller than the pane sits in its middle, a bigger one follows the founder. One walking
  // to its desk sits before its screen lights.
  // What is kept of a room is kept by its cluster too: two clusters may each have a team of one key.
  const cluster = useCluster();
  const room = spaceOf(cluster, house.key);
  const [chosen, setDensity] = useDensity(room);
  const density = demo ? (shown ?? 'wide') : chosen;
  const [layout, reroll] = useLayout(room, density === 'roomy' && hasMeeting(house));
  const [history, setHistory] = useState(false);
  // The HQ and an example office are drawn as the town fits them; a team's office as the daemon keeps it, with the people who have it open.
  const kept = !demo && !house.hq;
  const peopled = useWithOthers(house, kept);
  // Where each sits holds steady through a moment's state, so nobody gets up and sits back down for it.
  const steady = useSteady(peopled);
  const desks = useToDesks(crowd, steady);
  const { arranged, held } = useKeptOffice(house.key, kept);
  // Arranged, the office is drawn from the layout the daemon holds, so its pieces are the ones a change names.
  const [arranging, setArranging] = useState(false);
  // A layout picked while arranging is drawn as the town fits it until the daemon holds that drawing, and arranged from there.
  const [picked, setPicked] = useState(false);
  const editing: Held | null = arranging && !picked && held?.layout ? { version: held.version, layout: held.layout } : null;
  const given = useErrands(crowd, steady);
  const { office, drawn } = useOffice({ house: given, dark: desks, density, layout, arranged: editing ?? arranged, where: room });
  const offer = kept ? (drawn?.plan.offer ?? null) : null;
  const sent = useOfferOffice({ workspace: house.key, held, drawn: offer });
  const owner = useHello()?.role === 'owner';
  if (picked && (!arranging || holdsDrawn({ held, offer, sent, owner }))) setPicked(false);
  const actions: OfficeActions = {
    onArrange: held?.may.arrange && held.layout ? () => setArranging(true) : undefined,
    onHistory: held ? () => setHistory(true) : undefined,
    onArrangeCity: props.onArrangeCity,
  };
  useArrangeAsked({ asked: !!props.arrange, held, open: actions.onArrange, onSettled: props.onArranging });
  const fit = () => arranging && setPicked(true);
  const shape: OfficeShape = {
    density,
    onDensity: (d: Density) => {
      setDensity(d);
      fit();
    },
    onReroll: () => {
      reroll();
      fit();
    },
    onKept: () => setPicked(false),
    arranged: !!arranged,
    aside: !!held?.aside,
  };
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <InBar side="left">
        <button type="button" onClick={props.onBack} className="rounded-md px-1 text-muted hover:bg-hover hover:text-fg">
          Town
        </button>
        <span className="text-muted">›</span>
        {demo ? (
          <span className="px-1 font-medium">{house.name}</span>
        ) : (
          <RoomMenu team={house.key} name={house.name} fixed={house.hq} offices={offices} {...actions} />
        )}
        <HereWord />
      </InBar>
      {/* Until the worker hands over the first drawing, the pane stays empty. */}
      {drawn ? (
        <InRoom
          {...props}
          crowd={crowd}
          office={office}
          drawn={drawn}
          held={held}
          editing={editing}
          open={arranging}
          shape={shape}
          history={history}
          onHistory={setHistory}
          onDone={() => setArranging(false)}
          menu={!demo && !house.hq && <OfficeItems team={house.key} {...actions} />}
        />
      ) : (
        <div className="relative flex min-h-0 flex-1" />
      )}
    </div>
  );
}

/** The office's pane, once it has a drawing: the room, the people, the front wall and what is clickable over them. */
function InRoom({
  house,
  cameIn,
  onBack,
  demo = false,
  shown: previewed,
  spot,
  crowd,
  office,
  drawn,
  held,
  editing,
  open,
  shape,
  history,
  onHistory,
  onDone,
  onShown,
  menu,
}: Props & {
  crowd: Crowd;
  office: Office;
  drawn: Drawn;
  held: KeptOffice | null;
  editing: Held | null;
  /** Arranging: its panel is open, the founder does not walk and what is clicked in the office waits. */
  open: boolean;
  shape: OfficeShape;
  history: boolean;
  onHistory: (open: boolean) => void;
  onDone: () => void;
  /** What a right-click on its floor opens. */
  menu: ReactNode;
}) {
  const pane = useRef<HTMLDivElement>(null);
  const [pw, ph] = useSize(pane, (el) => [el.clientWidth, el.clientHeight] as const, [0, 0] as const);
  // Arranged, a piece stands where it was put before the picture is laid out again; otherwise it moves with the people at it.
  const off = editing && held?.layout ? offOf(drawn.plan.stood, held.layout) : NONE_OFF;
  const arranging = useArrange({ workspace: house.key, held: editing });
  const a = editing ? arranging : null;
  const narrow = useNarrow();
  // After a reset nothing of a change is left to take back.
  const undoes = !!held?.may.arrange && held.arranged && !narrow;
  useArrangeKeys(a);
  const done = () => {
    arranging.cancel();
    arranging.pick(null);
    arranging.forget();
    onDone();
  };
  usePlaced(crowd, drawn.stage);
  // An example office's room fills its pane; a team's is drawn at one size whatever the pane.
  const room = demo && pw > 0 && ph > 0 && drawn.w > 0 ? roomFit(drawn.shape, [pw, ph]) : null;
  const fit = room?.scale ?? OFFICE_SCALE;
  // Each picture pixel is a whole number of screen pixels, so no line of the pixel art doubles where another does not; what must fit the
  // pane stays in it.
  const screen = useScreenRatio();
  const within = (s: number) => wholePixels(s, screen, 'within');
  const shownAt = (z: number) => (room ? within(fit * z) : wholePixels(fit * z, screen, 'nearest'));
  const { zoom, step, to, toggle, can } = useOfficeZoom(pane, shownAt);
  const cursor = useFloorCursor(() => office.shown()?.ground ?? drawn.ground);
  // The door, open into the room as the founder comes in, shuts once it is through; walking down into it pushes it open out, toward the
  // viewer, and then goes back out to the city. One of the people (`crowd`) coming or going holds it open while in the doorway.
  const [swing, setSwing] = useState<{ way: Way; from?: FloorSpot; out?: boolean; crowd?: boolean } | null>(
    cameIn ? { way: 'held' } : null,
  );
  const cluster = useCluster();
  const kept = spaceOf(cluster, house.key);
  const door = drawn.stage.door;
  // Come in by the door, the founder starts outside it, where going out ends.
  const walk = useMemo(
    () => ({ ...drawn.ground, seat: drawn.cast.mine?.seat, outOf: cameIn && door ? wayOut(door)[1] : undefined }),
    [drawn, cameIn, door],
  );
  const founder = useWalker(walk, kept, (at, dir, me) => {
    // A key pushing into the founder's own chair sits it down there, in from the square it stands on.
    const { mine } = drawn.cast;
    const tile = drawn.ground.tile;
    if (mine && tile && pushesInto({ tile, at, dir, seat: mine.seat })) return me.sit(mine.seat, at, mine.down ? 'down' : 'up');
    const [[x, z], [, dz]] = [at, dir];
    const entry = drawn.ground.entry;
    if (!swing && dz > 0 && Math.abs(x - entry[0]) < 0.35 && z >= entry[1] - 0.01) setSwing({ way: 'open', from: [x, z], out: true });
  });
  const lit = useSpot({ drawn, spot });
  // In an example office, what is lit is brought up close, the view kept inside the walls.
  const near = room && lit ? litFrame({ shape: drawn.shape, lit, pane: [pw, ph], fit, pad: SPOT_PAD, shown: within }) : null;
  // No zoom by a key while a lit stop is framed, as its ZoomPill is away.
  useTownKeys(null, { find: openPalette, toggle: () => !near && toggle(), step: (dir) => !near && step(dir) });
  // A lit stop is framed as litFrame says, whatever the office zoom: zoomed, the walls and the lit box would not hold.
  const scale = near ? near.scale : shownAt(zoom);
  // Arranged, the founder does not walk: a drag on the bare floor moves the view.
  const { hold, press } = usePan({
    pane,
    on: open,
    start: () => founder.get()?.at ?? drawn.ground.entry,
    ground: drawn.ground,
    size: [drawn.plan.frame.w, drawn.plan.frame.d],
    scale,
    free: () => !arranging.carried,
  });
  // Outside Arrange, a drag looks round the office till the founder moves.
  const look = useLookAround({
    pane,
    founder,
    on: !editing && !demo,
    view: () => ({ ground: drawn.ground, scale, size: [drawn.plan.frame.w, drawn.plan.frame.d] }),
  });
  // Fit: the whole room in the pane round what the view holds, the founder or, arranged, the floor point it was moved to.
  const fitAll = () => {
    const at = hold ?? look.hold() ?? founder.get()?.at ?? drawn.ground.entry;
    const all = fitAround(drawn.shape, drawn.ground.toPixel(at[0], 0, at[1]), [pw, ph]);
    if (pw > 0) to(within(all) / fit);
  };
  const focus: Pair | null = near?.mid ?? room?.mid ?? null;
  // Come in by the door, the founder faces into the room, the view on the founder from the start (Followed); once the room is on screen it
  // walks in through the doorway and the door shuts behind it.
  useEffect(() => {
    if (cameIn) founder.turn('up');
  }, [cameIn, founder]);
  const stepIn = useRef(cameIn && !!door);
  const shownFirst = () => {
    onShown?.();
    if (!stepIn.current) return;
    stepIn.current = false;
    // A square past the door, clear of it once shut.
    const [x, z] = drawn.ground.entry;
    // With no way in it stands there at once (rush), so the door still shuts.
    founder.rush([x, z - SQUARE], () => setSwing((s) => (s?.way === 'held' && !s.crowd ? { way: 'shut' } : s)));
  };
  // Past the front of the room, however it got there, the door it came in by shuts.
  const inside = useFounder(founder, (me) => !!me && me.at[1] <= drawn.ground.entry[1] + 0.01);
  if (swing?.way === 'held' && !swing.crowd && inside) setSwing({ way: 'shut' });
  // One whose task is finished celebrates a few seconds.
  const cheers = useCheers();
  // The front wall goes see-through while a person reaches into it.
  const seeThrough = useSeeThrough(office, founder, crowd);
  // The door opens for whoever comes near it once it is free, and shuts when nobody is near.
  const through = useThroughDoor(crowd, drawn.stage.door);
  // Where the founder stands to go out once the door is free, after a click on it.
  const [leaving, setLeaving] = useState<FloorSpot | null>(null);
  if (leaving && (!swing || (swing.crowd && swing.way === 'shut'))) {
    setLeaving(null);
    setSwing({ way: 'open', from: leaving, out: true });
  } else if (through && (!swing || (swing.crowd && swing.way === 'shut'))) setSwing({ way: 'open', out: through === 'out', crowd: true });
  else if (!through && swing?.crowd && swing.way === 'open') setSwing({ way: 'shut', out: swing.out, crowd: true });
  // How each moves and what its screen shows, from the newest people: the drawing is not made again for it.
  // Those standing in line by the door carry a mark too.
  const marked = [...house.people, ...(house.visitors ?? [])];
  const kinds = new Map(house.people.map((p) => [p.key, screenKind(p.motion, { page: !!p.pages?.length })]));
  const things = thingsOf({ cast: drawn.cast, people: house.people, desk: DESK, onto: squareOf(drawn.ground), team: teamOf(house) });
  // As they stand when a walk ends, not when it was clicked.
  const thingsNow = useRef(things);
  useEffect(() => {
    thingsNow.current = things;
  });

  /** Walks out of the door: up to it, facing it, then, once nobody else swings it, it opens and the founder goes back to the city. */
  const goOut = () => {
    const entry = drawn.ground.entry;
    founder.go(entry, () => {
      founder.turn('down');
      setLeaving(founder.get()?.at ?? entry);
    });
  };

  // The board, easel or screen whose pins are open (Hanging.tsx).
  const [pinned, setPinned] = useState<string | null>(null);
  const pointAtRoom = (what: 'move' | 'leave' | 'click', at?: [number, number], piece?: string | null) => {
    if (what === 'leave' || !at) return cursor.out();
    if (what === 'move') return cursor.over(...at);
    if (piece && hangsOn(held, piece, drawn.plan.offer)) return setPinned(piece);
    setPinned(null);
    // Stopped beside someone, the founder turns to them.
    founder.go((office.shown() ?? drawn).ground.toFloor(...at), () => {
      const me = founder.get();
      const to = me && nearOf({ me: { at: me.at, moving: false }, things: thingsNow.current, was: null })?.where;
      if (me && to) founder.turn(facingTo(me.at, to));
    });
  };
  const shutDoor = () => {
    if (!swing || swing.way === 'held' || (swing.crowd && swing.way === 'open')) return; // held open till they are through
    if (swing.way !== 'open') return setSwing(null);
    // Sent somewhere else while it opened: it shuts again.
    const [me, from] = [founder.get()?.at, swing.from];
    if (me && from && Math.hypot(me[0] - from[0], me[1] - from[1]) < 0.05) founder.through(wayOut(drawn.stage.door), onBack);
    else setSwing({ way: 'shut', out: true });
  };
  return (
    <OfficeNow value={office}>
      <div className="relative flex min-h-0 flex-1">
        <Followed
          pane={pane}
          founder={founder}
          room={roomOf(drawn)}
          newest={{ room: () => roomOf(office.shown() ?? drawn), follow: office.subscribe }}
          hold={hold}
          look={look}
          size={[pw, ph]}
          scale={scale}
          still={demo}
          focus={focus}
          onEye={(eye) => office.go(stopOf(drawn, eye))}
        >
          {pw > 0 && (
            <ContextMenu items={menu} disabled={!menu || open || narrow}>
              <KindsOf value={kinds}>
                <div
                  className="relative"
                  style={{ width: drawn.w * scale, height: drawn.h * scale }}
                  role="img"
                  aria-label={`${house.name}'s office`}
                >
                  <Layer drawn={drawn} scale={scale}>
                    <Lawn
                      w={drawn.stage.floor.cols * drawn.stage.floor.cell}
                      d={drawn.stage.floor.rows * drawn.stage.floor.cell}
                      y={-SLAB}
                      dusk={EVENING_YARD}
                    />
                  </Layer>
                  <OfficePicture
                    drawn={drawn}
                    scale={scale}
                    seeThrough={seeThrough}
                    off={off}
                    onPoint={open ? undefined : pointAtRoom}
                    onPress={a ? press(pressOf(a, drawn.ground.toFloor)) : undefined}
                    onShown={shownFirst}
                  >
                    <Layer drawn={drawn} scale={scale}>
                      <FloorCursor at={cursor.at} />
                      {drawn.cast.join && <JoinOutline join={drawn.cast.join} />}
                    </Layer>
                    <People founder={founder} crowd={crowd} cheers={cheers} />
                    <Layer drawn={drawn} scale={scale}>
                      {!previewed && <Names drawn={drawn} crowd={crowd} scale={scale} />}
                    </Layer>
                    {drawn.front.door && <OfficeDoor swing={swing} onDone={shutDoor} />}
                  </OfficePicture>
                  <Layer drawn={drawn} scale={scale}>
                    <Bubbles drawn={drawn} crowd={crowd} />
                    <Marks drawn={drawn} crowd={crowd} people={marked} scale={scale} cheers={cheers} />
                    {lit && spot && <Spotlight spot={spot} w={drawn.w} h={drawn.h} />}
                  </Layer>
                  {a && editing && <ArrangeLayers a={a} layout={editing.layout} drawn={drawn} scale={scale} />}
                </div>
              </KindsOf>
              {!demo && !open && <Targets drawn={drawn} scale={scale} house={house} founder={founder} onOut={goOut} />}
              {!demo && !open && !previewed && <Globes house={house} crowd={crowd} scale={scale} />}
              {held?.arranged && !open && <Told held={held} scale={scale} undoes={undoes} />}
              {held && pinned && !open && (
                <Hanging
                  key={pinned}
                  held={held}
                  piece={pinned}
                  people={house.people}
                  toPixel={drawn.ground.toPixel}
                  scale={scale}
                  onClose={() => setPinned(null)}
                />
              )}
            </ContextMenu>
          )}
        </Followed>
        {!near && <ZoomPill can={can} step={step} percent={(scale / shownAt(1)) * 100} onFit={fitAll} />}
        {!demo && !open && <NearWindow founder={founder} things={things} looks={stageLooks(drawn.stage)} />}
        {held && history && (
          <OfficeHistory
            workspace={house.key}
            undoes={undoes}
            bottom={narrow ? HISTORY_CLEAR : 12}
            onUndone={arranging.undone}
            onClose={() => onHistory(false)}
          />
        )}
        {open && <ArrangePanel a={arranging} workspace={house.key} shape={shape} onClose={done} />}
      </div>
    </OfficeNow>
  );
}

/** What of `drawn` places the room in the pane (Followed.tsx). */
const roomOf = (drawn: Drawn) => ({ w: drawn.w, h: drawn.h, toPixel: drawn.ground.toPixel, lean: drawn.lean, shape: drawn.shape });
