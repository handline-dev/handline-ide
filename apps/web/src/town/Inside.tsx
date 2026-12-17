// A workspace's office: a 3D room as pixel art (room.ts, fit.ts, scene3d.ts, people.ts), the view following the founder (founder.tsx).
// A click on a person, a desk or its papers opens its chat or tasks; on the floor it walks there. Standing beside one opens the same in the
// nearby window; the empty desk hires. Targets.tsx lays the clickables over the picture; Escape never leaves.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { workspaceOf } from '#src/layout/kinds.tsx';
import { spaceOf, useCluster } from '#src/connection/clusters.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import type { House } from '#src/town/model.ts';
import { Marks } from '#src/town/Marks.tsx';
import { DESK, Targets } from '#src/town/Targets.tsx';
import { SLAB } from '#src/town/room.ts';
import { Lawn } from '#src/town/Lawn.tsx';
import { EVENING_YARD } from '#src/town/palette.ts';
import type { Way } from '#src/town/door.tsx';
import { useWalker } from '#src/town/founder.tsx';
import type { Spot as FloorSpot } from '#src/town/walk.ts';
import { stopOf, tiltedOf, useOffice, type Drawn, type Office } from '#src/town/office.ts';
import { useSteady } from '#src/town/steady.ts';
import { MotionsOf } from '#src/town/monitors.tsx';
import { stageLooks, useCrowd, usePlaced, useToDesks, type Crowd } from '#src/town/crowd.ts';
import { useErrands } from '#src/town/errands.ts';
import { litFrame, roomFit } from '#src/town/pan.ts';
import { wholePixels } from '#src/town/gl.ts';
import { Followed } from '#src/town/Followed.tsx';
import type { Pair } from '#src/town/zoom.ts';
import { RoomMenu, useDensity } from '#src/town/RoomMenu.tsx';
import { pickLayout } from '#src/town/LayoutPick.tsx';
import type { Density } from '#src/town/fit.ts';
import { InBar } from '#src/town/TownBar.tsx';
import { useCheers } from '#src/town/cheers.ts';
import { Bubbles, JoinOutline, Names, OFFICE_SCALE, People, useSeeThrough, useThroughDoor } from '#src/town/Cast.tsx';
import { NearWindow } from '#src/town/NearWindow.tsx';
import { facingTo, nearOf, pushesInto, squareOf, thingsOf } from '#src/town/near.ts';
import { useLayout } from '#src/town/layout.ts';
import { hasMeeting } from '#src/town/plan.ts';
import { FloorCursor, useFloorCursor, useOfficeZoom, useScreenRatio, ZoomButtons } from '#src/town/officeView.tsx';
import { OfficeDoor, OfficePicture, type Tilt } from '#src/town/OfficePicture.tsx';
import { Spotlight, useSpot } from '#src/town/Spotlight.tsx';
import { SPOT_PAD } from '#src/town/lit.ts';
import { OfficeNow } from '#src/town/spots.ts';
import { useKeptOffice, useOfferOffice } from '#src/town/officeKept.ts';
import { offOf, type Off } from '#src/town/laid.ts';
import { pitchAt, tiltAt, useTilt } from '#src/town/tilt.ts';
import { EDIT_PITCH } from '#src/town/view.ts';
import { ArrangeBar, ArrangeFloor, ArrangeOver } from '#src/town/Arrange.tsx';
import { ArrangeTray, TRAY_H } from '#src/town/ArrangeTray.tsx';
import { Hanging, hangsOn } from '#src/town/Hanging.tsx';
import { HistoryButton, OfficeHistory } from '#src/town/OfficeHistory.tsx';
import { Told } from '#src/town/Told.tsx';
import { VisitBar, type Visits } from '#src/town/Visit.tsx';
import { wayOut } from '#src/town/moves.ts';
import { useNarrow } from '#src/ui/narrow.ts';
import type { Office as KeptOffice } from '@handline/client';
import { pressOf, useArrange, useArrangeKeys, type Held } from '#src/town/useArrange.ts';

/** What a team's board opens: its page. The HQ has none. */
const teamOf = (house: House) => (house.hq ? undefined : { opens: workspaceOf(house.key), title: house.name });

/** The pane's size, kept as it resizes. */
function useSize(): [React.RefObject<HTMLDivElement | null>, [number, number]] {
  const ref = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState<[number, number]>([0, 0]);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const seen = new ResizeObserver(([e]) => setSize([e.contentRect.width, e.contentRect.height]));
    seen.observe(el);
    return () => seen.disconnect();
  }, []);
  return [ref, size];
}

/** No piece off from where it is drawn. */
const NONE_OFF: Off = new Map();
/** How much of the pane's bottom the history keeps clear of: the zoom buttons. */
const HISTORY_CLEAR = 112;

type Props = {
  house: House;
  /** The founder walked in by the door, which then shuts behind it. */
  cameIn: boolean;
  onBack: () => void;
  /** An example office (tour.ts): to look at and walk in, with nothing that reaches a real agent. */
  demo?: boolean;
  /** What is lit, the rest dimmed (Spotlight.tsx). */
  spot?: string | null;
  /** An example office's layout, wide when left out. */
  shown?: Density;
  /** The offices to visit from here; `back` in it: this one is being visited, so it only shows. */
  visits?: Visits;
  /** The room is first drawn. */
  onShown?: () => void;
};

export function Inside(props: Props) {
  const { house, demo = false, shown, visits } = props;
  const visiting = !!visits?.back;
  const crowd = useCrowd();
  // One size whatever the room or the pane: a room smaller than the pane sits in its middle, a bigger one follows the founder. One walking
  // to its desk sits before its screen lights.
  // What is kept of a room is kept by its cluster too: two clusters may each have a team of one key.
  const cluster = useCluster();
  const room = spaceOf(cluster, house.key);
  const [chosen, setDensity] = useDensity(room);
  const density = demo ? (shown ?? 'wide') : chosen;
  const [layout, reroll] = useLayout(room, density === 'roomy' && hasMeeting(house.people.length));
  // Where each sits holds steady through a moment's state, so nobody gets up and sits back down for it.
  const steady = useSteady(house);
  const desks = useToDesks(crowd, steady);
  // The HQ and an example office are drawn as the town fits them; a team's office as the daemon keeps it.
  const kept = !demo && !house.hq;
  const { arranged, held } = useKeptOffice(house.key, kept);
  // Arranged, the office is drawn from the layout the daemon holds, so its pieces are the ones a change names.
  const [arranging, setArranging] = useState(false);
  const editing: Held | null = arranging && held?.layout ? { version: held.version, layout: held.layout } : null;
  const t = useTilt(!!editing);
  const vacant = tiltAt(t).people === 0;
  const given = useErrands(crowd, steady);
  const { office, drawn } = useOffice({ house: given, dark: desks, density, layout, arranged: editing ?? arranged, vacant, where: room });
  // Visited, it only shows, whatever the founder may do in it.
  const seen = visiting && held ? { ...held, may: { arrange: false, hang: false } } : held;
  useOfferOffice({ workspace: house.key, held, drawn: kept && !visiting ? drawn?.plan.offer : null });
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
          <RoomMenu
            team={house.key}
            name={house.name}
            fixed={house.hq || visiting}
            density={density}
            arranged={!!arranged}
            onDensity={setDensity}
            onPick={() => void pickLayout(density, (d) => <Preview house={house} shown={d} />).then((d) => d && setDensity(d))}
            onReroll={reroll}
            visits={visits}
            onArrange={held?.may.arrange && held.layout && !arranging ? () => setArranging(true) : undefined}
          />
        )}
        <HereWord />
      </InBar>
      {visits?.back && <VisitBar onBack={visits.back} />}
      {/* Until the worker hands over the first drawing, the pane stays empty. */}
      {drawn ? (
        <InRoom
          {...props}
          crowd={crowd}
          office={office}
          drawn={drawn}
          held={seen}
          editing={editing}
          t={t}
          onDone={() => setArranging(false)}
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
  spot,
  crowd,
  office,
  drawn,
  held,
  editing,
  visits,
  t,
  onDone,
  onShown,
}: Props & { crowd: Crowd; office: Office; drawn: Drawn; held: KeptOffice | null; editing: Held | null; t: number; onDone: () => void }) {
  const [pane, [pw, ph]] = useSize();
  // Arranged, the people fade and the camera tilts down to the floor's squares at the room's middle (tilt.ts); `seen` is the room as
  // that camera has it.
  const { people: shown, k } = tiltAt(t);
  const tilt: Tilt = { pitch: k > 0 ? pitchAt(k) : null, grid: k, people: shown };
  const seen = tilt.pitch === null ? drawn : tiltedOf(drawn, tilt.pitch);
  // Arranged, a piece stands where it was put before the picture is laid out again; otherwise it moves with the people at it.
  const off = t > 0 && held?.layout ? offOf(drawn.plan.stood, held.layout) : NONE_OFF;
  const arranging = useArrange({ workspace: house.key, held: editing });
  const a = editing ? arranging : null;
  const [history, setHistory] = useState(false);
  const narrow = useNarrow();
  // After a reset nothing of a change is left to take back.
  const undoes = !!held?.may.arrange && held.arranged && !narrow;
  const historyButton = <HistoryButton open={history} onFlip={() => setHistory((h) => !h)} />;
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
  const { zoom, step, can } = useOfficeZoom(pane, shownAt);
  const cursor = useFloorCursor(() => office.shown()?.ground ?? drawn.ground);
  // The door, pushed open into the room as the founder comes in, shuts behind it; walking down into it pushes it open out, toward the
  // viewer, and then goes back out to the city. One of the people (`crowd`) coming or going holds it open while in the doorway.
  const [swing, setSwing] = useState<{ way: Way; from?: FloorSpot; out?: boolean; crowd?: boolean } | null>(
    cameIn ? { way: 'shut' } : null,
  );
  const cluster = useCluster();
  const kept = spaceOf(cluster, house.key);
  const walk = useMemo(() => ({ ...drawn.ground, seat: drawn.cast.mine?.seat }), [drawn]);
  const founder = useWalker(walk, kept, (at, dir, me) => {
    // A key pushing into the founder's own chair sits it down there, in from the square it stands on.
    const { mine } = drawn.cast;
    const tile = drawn.ground.tile;
    if (mine && tile && pushesInto({ tile, at, dir, seat: mine.seat })) return me.sit(mine.seat, at);
    const [[x, z], [, dz]] = [at, dir];
    const entry = drawn.ground.entry;
    if (!swing && dz > 0 && Math.abs(x - entry[0]) < 0.35 && z >= entry[1] - 0.01) setSwing({ way: 'open', from: [x, z], out: true });
  });
  const lit = useSpot({ drawn, spot });
  // Where the founder stood as arranging began, kept: the founder does not walk while it is arranged.
  const [here, setHere] = useState<Pair | null>(null);
  if (editing && !here) setHere(founder.get()?.at ?? drawn.ground.entry);
  else if (!editing && k === 0 && here) setHere(null);
  const middle: Pair = [drawn.plan.frame.w / 2, drawn.plan.frame.d / 2];
  // In an example office, what is lit is brought up close, the view kept inside the walls.
  const near = room && lit ? litFrame({ shape: drawn.shape, lit, pane: [pw, ph], fit, pad: SPOT_PAD, shown: within }) : null;
  // A lit stop is framed as litFrame says, whatever the office zoom: zoomed, the walls and the lit box would not hold.
  // Arranged, the view goes out as it tilts till the whole room is in it, over the tray.
  const own = shownAt(zoom);
  const whole = pw > 0 ? Math.min(own, within(roomFit(tiltedOf(drawn, EDIT_PITCH).shape, [pw, Math.max(ph - TRAY_H, ph / 2)]).scale)) : own;
  const scale = near ? near.scale : own + (whole - own) * k;
  let hold: Pair | null = null;
  if (k > 0 && here) {
    const [x, y] = seen.ground.toPixel(here[0] + (middle[0] - here[0]) * k, 0, here[1] + (middle[1] - here[1]) * k);
    // In the middle of what the tray leaves of the pane.
    hold = seen.ground.toFloor(x, y + (TRAY_H * k) / 2 / scale);
  }
  const focus: Pair | null = near?.mid ?? room?.mid ?? null;
  // Come in by the door, the founder faces into the room while it swings shut, the view on the founder from the start (Followed).
  useEffect(() => {
    if (cameIn) founder.turn('up');
  }, [cameIn, founder]);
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
  const motions = new Map(house.people.map((p) => [p.key, p.motion ?? null]));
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
    if (!swing || (swing.crowd && swing.way === 'open')) return; // held open till they are through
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
          room={roomOf(seen)}
          newest={hold ? undefined : { room: () => roomOf(office.shown() ?? drawn), follow: office.subscribe }}
          hold={hold}
          size={[pw, ph]}
          scale={scale}
          still={demo}
          focus={focus}
          onEye={(eye) => office.go(stopOf(drawn, eye))}
        >
          {pw > 0 && (
            <>
              <MotionsOf value={motions}>
                <div
                  className="relative"
                  style={{ width: seen.w * scale, height: seen.h * scale }}
                  role="img"
                  aria-label={`${house.name}'s office`}
                >
                  <Layer drawn={seen} scale={scale}>
                    <Lawn
                      w={drawn.stage.floor.cols * drawn.stage.floor.cell}
                      d={drawn.stage.floor.rows * drawn.stage.floor.cell}
                      y={-SLAB}
                      dusk={EVENING_YARD}
                      toPixel={tilt.pitch === null ? undefined : seen.ground.toPixel}
                    />
                  </Layer>
                  <OfficePicture
                    drawn={seen}
                    scale={scale}
                    seeThrough={seeThrough}
                    tilt={tilt}
                    off={off}
                    onPoint={t === 0 ? pointAtRoom : undefined}
                    onPress={a && tilt.pitch !== null ? pressOf(a, seen.ground.toFloor) : undefined}
                    onShown={onShown}
                  >
                    <Layer drawn={seen} scale={scale} shown={shown}>
                      <FloorCursor at={cursor.at} />
                      {drawn.cast.join && <JoinOutline join={drawn.cast.join} />}
                    </Layer>
                    <People founder={founder} crowd={crowd} cheers={cheers} />
                    <Layer drawn={seen} scale={scale} shown={shown}>
                      <Names drawn={drawn} crowd={crowd} scale={scale} hires={!visits?.back} />
                    </Layer>
                    {drawn.front.door && <OfficeDoor swing={swing} onDone={shutDoor} />}
                  </OfficePicture>
                  <Layer drawn={seen} scale={scale} shown={shown}>
                    <Bubbles drawn={drawn} crowd={crowd} />
                    <Marks drawn={drawn} crowd={crowd} people={house.people} scale={scale} cheers={cheers} />
                    {lit && spot && <Spotlight spot={spot} w={drawn.w} h={drawn.h} />}
                  </Layer>
                  {a && editing && k === 1 && (
                    <>
                      <Layer drawn={seen} scale={scale}>
                        <ArrangeFloor a={a} layout={editing.layout} drawn={drawn.plan.stood} toPixel={seen.ground.toPixel} />
                      </Layer>
                      <ArrangeOver a={a} layout={editing.layout} toPixel={seen.ground.toPixel} scale={scale} />
                    </>
                  )}
                </div>
              </MotionsOf>
              {!demo && t === 0 && (
                <Targets drawn={drawn} scale={scale} house={house} hires={!visits?.back} founder={founder} onOut={goOut} />
              )}
              {held?.arranged && t === 0 && <Told held={held} scale={scale} undoes={undoes} />}
              {held && pinned && t === 0 && (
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
            </>
          )}
        </Followed>
        {!near && <ZoomButtons can={can} step={step} />}
        {!demo && t === 0 && <NearWindow founder={founder} things={things} looks={stageLooks(drawn.stage)} />}
        {held && !visits?.back && !editing && <InBar side="right">{historyButton}</InBar>}
        {held && history && !visits?.back && (
          <OfficeHistory
            workspace={house.key}
            undoes={undoes}
            bottom={editing ? TRAY_H : HISTORY_CLEAR}
            onUndone={arranging.undone}
            onClose={() => setHistory(false)}
          />
        )}
        {a && editing && (
          <>
            <ArrangeBar
              a={a}
              workspace={house.key}
              layout={editing.layout}
              people={house.people.length}
              history={historyButton}
              onDone={done}
            />
            {k === 1 && <ArrangeTray a={a} />}
          </>
        )}
      </div>
    </OfficeNow>
  );
}

/** What of `drawn` places the room in the pane (Followed.tsx). */
const roomOf = (drawn: Drawn) => ({ w: drawn.w, h: drawn.h, toPixel: drawn.ground.toPixel, lean: drawn.lean, shape: drawn.shape });

/** `house`'s office drawn `shown`, to look at: under its own key, so walking in it leaves the founder where it stands in the office. */
function Preview({ house, shown }: { house: House; shown: Density }) {
  const [copy] = useState<House>(() => ({ ...house, key: `pick:${house.key}` }));
  return <Inside key={shown} house={copy} cameIn={false} onBack={() => undefined} demo shown={shown} />;
}

/** One layer of what is drawn over or under the office's pictures, in the pictures' own pixels; it takes no clicks. `shown`: how much it
 *  shows, fading out with the people as the office is arranged; gone at 0. */
function Layer({
  drawn,
  scale,
  shown = 1,
  children,
}: {
  drawn: { w: number; h: number };
  scale: number;
  shown?: number;
  children: ReactNode;
}) {
  if (shown <= 0) return null;
  return (
    <svg
      width={drawn.w * scale}
      height={drawn.h * scale}
      viewBox={`0 0 ${drawn.w} ${drawn.h}`}
      className="pointer-events-none absolute top-0 left-0 overflow-visible"
      style={shown < 1 ? { opacity: shown } : undefined}
    >
      {children}
    </svg>
  );
}
