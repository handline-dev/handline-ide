// A workspace's office: a 3D room as pixel art (room.ts, fit.ts, scene3d.ts, people.ts), the view following the founder (founder.tsx).
// A click on a person or its desk opens its chat; elsewhere it walks there. Standing beside a person, desk or papers opens its chat, tasks or decisions
// in the nearby window; the empty desk hires. Targets.tsx lays the clickables over the picture; Escape never leaves.
import { useEffect, useMemo, useRef, useState, type ReactNode, type UIEvent } from 'react';
import { workspaceOf } from '#src/layout/kinds.tsx';
import { spaceOf, useCluster } from '#src/connection/clusters.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import type { House } from '#src/town/model.ts';
import { Marks } from '#src/town/Marks.tsx';
import { DESK, Targets } from '#src/town/Targets.tsx';
import { SLAB } from '#src/town/room.ts';
import { Lawn } from '#src/town/Lawn.tsx';
import { LAWN } from '#src/town/palette.ts';
import type { Way } from '#src/town/door.tsx';
import { useWalker, type Founder } from '#src/town/founder.tsx';
import type { Spot as FloorSpot } from '#src/town/walk.ts';
import { stopOf, useOffice, type Drawn, type Office } from '#src/town/office.ts';
import { useSteady } from '#src/town/steady.ts';
import { MotionsOf } from '#src/town/monitors.tsx';
import { useCrowd, usePlaced, useToDesks, type Crowd } from '#src/town/crowd.ts';
import { followOf, litFrame, roomFit, useFollow, type Lean } from '#src/town/pan.ts';
import type { Pair, Shape } from '#src/town/zoom.ts';
import { RoomMenu, useDensity } from '#src/town/RoomMenu.tsx';
import { pickLayout } from '#src/town/LayoutPick.tsx';
import type { Density } from '#src/town/fit.ts';
import { InBar } from '#src/town/TownBar.tsx';
import { useCheers } from '#src/town/cheers.ts';
import { Bubbles, JoinOutline, Names, OFFICE_SCALE, People, useSeeThrough, useThroughDoor } from '#src/town/Cast.tsx';
import { NearWindow, type Sought } from '#src/town/NearWindow.tsx';
import { pushesInto, squareOf, thingsOf } from '#src/town/near.ts';
import { figuresOf } from '#src/town/sheet.ts';
import { useLayout } from '#src/town/layout.ts';
import { hasMeeting } from '#src/town/plan.ts';
import { Aimed, FloorCursor, Leaning, useFloorCursor, useOfficeZoom, ZoomButtons } from '#src/town/officeView.tsx';
import { OfficeDoor, OfficePicture } from '#src/town/OfficePicture.tsx';
import { Spotlight, useSpot } from '#src/town/Spotlight.tsx';
import { SPOT_PAD } from '#src/town/lit.ts';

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
};

export function Inside(props: Props) {
  const { house, demo = false, shown } = props;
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
  const desks = useToDesks(crowd);
  const { office, drawn } = useOffice({ house: steady, dark: desks, density, layout, where: room });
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
            fixed={house.hq}
            density={density}
            onDensity={setDensity}
            onPick={() => void pickLayout(density, (d) => <Preview house={house} shown={d} />).then((d) => d && setDensity(d))}
            onReroll={reroll}
          />
        )}
        <HereWord />
      </InBar>
      {/* Until the worker hands over the first drawing, the pane stays empty. */}
      {drawn ? <InRoom {...props} crowd={crowd} office={office} drawn={drawn} /> : <div className="relative flex min-h-0 flex-1" />}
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
}: Props & { crowd: Crowd; office: Office; drawn: Drawn }) {
  const [pane, [pw, ph]] = useSize();
  usePlaced(crowd, drawn.stage);
  const { zoom, step } = useOfficeZoom(pane);
  // An example office's room fills its pane; a team's is drawn at one size whatever the pane.
  const room = demo && pw > 0 && ph > 0 && drawn.w > 0 ? roomFit(drawn.shape, [pw, ph]) : null;
  const fit = room?.scale ?? OFFICE_SCALE;
  const cursor = useFloorCursor(drawn.ground);
  // The door, pushed open into the room as the founder comes in, shuts behind it; walking down into it pushes it open out, toward the
  // viewer, and then goes back out to the city. One of the people (`crowd`) coming or going holds it open while in the doorway.
  const [swing, setSwing] = useState<{ way: Way; from?: FloorSpot; out?: boolean; crowd?: boolean } | null>(
    cameIn ? { way: 'shut' } : null,
  );
  const cluster = useCluster();
  const kept = spaceOf(cluster, house.key);
  const founder = useWalker(drawn.ground, kept, (at, dir, me) => {
    // A key pushing into the founder's own chair sits it down there, in from the square it stands on.
    const { mine } = drawn.cast;
    const tile = drawn.ground.tile;
    if (mine && tile && pushesInto({ tile, at, dir, seat: mine.seat })) return me.sit(mine.seat, at);
    const [[x, z], [, dz]] = [at, dir];
    const entry = drawn.ground.entry;
    if (!swing && dz > 0 && Math.abs(x - entry[0]) < 0.35 && z >= entry[1] - 0.01) setSwing({ way: 'open', from: [x, z], out: true });
  });
  const lit = useSpot({ drawn, founder, spot, walk: !demo });
  // In an example office, what is lit is brought up close, the view kept inside the walls.
  const near = room && lit ? litFrame({ shape: drawn.shape, lit, pane: [pw, ph], fit, pad: SPOT_PAD }) : null;
  // A lit stop is framed as litFrame says, whatever the office zoom: zoomed, the walls and the lit box would not hold.
  const scale = near ? near.scale : fit * zoom;
  const focus: Pair | null = near?.mid ?? room?.mid ?? null;
  // Come in by the door, the founder faces into the room while it swings shut.
  useEffect(() => {
    if (cameIn) founder.turn('up');
  }, [cameIn, founder]);
  // One whose task is finished celebrates a few seconds.
  const cheers = useCheers();
  // The front wall goes see-through while a person reaches into it.
  const seeThrough = useSeeThrough(drawn, founder, crowd);
  // The door opens for whoever comes near it once it is free, and shuts when nobody is near.
  const through = useThroughDoor(crowd, drawn.stage.door);
  // What a click last sent the founder to: on a spot two things share, the nearby window shows that one.
  const [sought, setSought] = useState<Sought | null>(null);
  const seek = (key: string) => setSought((was) => ({ key, click: (was?.click ?? 0) + 1 }));
  // Where the founder stands to go out once the door is free, after a click on it.
  const [leaving, setLeaving] = useState<FloorSpot | null>(null);
  if (leaving && (!swing || (swing.crowd && swing.way === 'shut'))) {
    setLeaving(null);
    setSwing({ way: 'open', from: leaving, out: true });
  } else if (through && (!swing || (swing.crowd && swing.way === 'shut'))) setSwing({ way: 'open', out: through === 'out', crowd: true });
  else if (!through && swing?.crowd && swing.way === 'open') setSwing({ way: 'shut', out: swing.out, crowd: true });
  // How each moves and what its screen shows, from the newest people: the drawing is not made again for it.
  const motions = new Map(house.people.map((p) => [p.key, p.motion ?? null]));

  /** Walks out of the door: up to it, then, once nobody else swings it, it opens and the founder goes back to the city. */
  const goOut = () => {
    const entry = drawn.ground.entry;
    founder.go(entry, () => setLeaving(founder.get()?.at ?? entry));
  };

  const pointAtRoom = (what: 'move' | 'leave' | 'click', at: [number, number]) => {
    if (what === 'move') return cursor.over(...at);
    if (what === 'leave') return cursor.out();
    setSought(null);
    founder.go(drawn.ground.toFloor(...at));
  };
  const shutDoor = () => {
    if (!swing || (swing.crowd && swing.way === 'open')) return; // held open till they are through
    if (swing.way !== 'open') return setSwing(null);
    // Sent somewhere else while it opened: it shuts again.
    const [me, from] = [founder.get()?.at, swing.from];
    if (me && from && Math.hypot(me[0] - from[0], me[1] - from[1]) < 0.05) onBack();
    else setSwing({ way: 'shut', out: true });
  };
  return (
    <div className="relative flex min-h-0 flex-1">
      <Followed
        pane={pane}
        founder={founder}
        room={{ w: drawn.w, h: drawn.h, toPixel: drawn.ground.toPixel, lean: drawn.lean, shape: drawn.shape }}
        size={[pw, ph]}
        scale={scale}
        still={demo}
        focus={focus}
        // The room is drawn from the place nearest where the camera stands.
        onEye={(eye) => office.go(stopOf(drawn, eye))}
      >
        {pw > 0 && (
          <>
            <MotionsOf value={motions}>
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
                    toPixel={drawn.ground.toPixel}
                  />
                </Layer>
                <OfficePicture drawn={drawn} scale={scale} seeThrough={seeThrough} onPoint={pointAtRoom}>
                  <Layer drawn={drawn} scale={scale}>
                    <FloorCursor at={cursor.at} />
                    {drawn.cast.join && <JoinOutline join={drawn.cast.join} />}
                  </Layer>
                  <People drawn={drawn} founder={founder} crowd={crowd} cheers={cheers} />
                  <Layer drawn={drawn} scale={scale}>
                    <Names drawn={drawn} crowd={crowd} scale={scale} />
                  </Layer>
                  {drawn.front.door && <OfficeDoor swing={swing} onDone={shutDoor} />}
                </OfficePicture>
                <Layer drawn={drawn} scale={scale}>
                  <Bubbles drawn={drawn} crowd={crowd} />
                  <Marks drawn={drawn} crowd={crowd} people={house.people} scale={scale} cheers={cheers} />
                  {lit && <Spotlight box={lit} w={drawn.w} h={drawn.h} />}
                </Layer>
              </div>
            </MotionsOf>
            {!demo && <Targets drawn={drawn} scale={scale} house={house} founder={founder} onOut={goOut} onSeek={seek} />}
          </>
        )}
      </Followed>
      {!near && <ZoomButtons zoom={zoom} step={step} />}
      {!demo && (
        <NearWindow
          founder={founder}
          things={thingsOf({ cast: drawn.cast, people: house.people, desk: DESK, onto: squareOf(drawn.ground), team: teamOf(house) })}
          rows={figuresOf(drawn.stage.people)}
          sought={sought}
        />
      )}
    </div>
  );
}

/** `house`'s office drawn `shown`, to look at: under its own key, so walking in it leaves the founder where it stands in the office. */
function Preview({ house, shown }: { house: House; shown: Density }) {
  const [copy] = useState<House>(() => ({ ...house, key: `pick:${house.key}` }));
  return <Inside key={shown} house={copy} cameIn={false} onBack={() => undefined} demo shown={shown} />;
}

/** The picture pixel under the pointer, through the pane's pan and the picture's lean. */
/** One layer of what is drawn over or under the office's pictures, in the pictures' own pixels; it takes no clicks. */
function Layer({ drawn, scale, children }: { drawn: { w: number; h: number }; scale: number; children: ReactNode }) {
  return (
    <svg
      width={drawn.w * scale}
      height={drawn.h * scale}
      viewBox={`0 0 ${drawn.w} ${drawn.h}`}
      className="pointer-events-none absolute top-0 left-0 overflow-visible"
    >
      {children}
    </svg>
  );
}

type Room = { w: number; h: number; toPixel: (x: number, y: number, z: number) => [number, number]; lean: Lean; shape: Shape };

/** The pane, with the room placed where the founder's walk has it; only this draws again at each step. */
function Followed(props: {
  pane: React.RefObject<HTMLDivElement | null>;
  founder: Founder;
  room: Room | null;
  size: [number, number];
  scale: number;
  /** The room held in the pane's middle, the camera not following: an example office, small enough to see whole. */
  still?: boolean;
  /** With `still`, the picture pixel held in the pane's middle instead. */
  focus?: Pair | null;
  /** Where the camera stands across, in metres, as it moves. */
  onEye?: (eye: number) => void;
  children: ReactNode;
}) {
  const { pane, founder, room, size, scale } = props;
  const followed = useFollow({
    founder,
    toPixel: room?.toPixel ?? null,
    size: room ? [room.w, room.h] : [0, 0],
    pane: size,
    scale,
    lean: room?.lean ?? null,
    shape: room?.shape,
  });
  const { at, d } = props.still
    ? { at: followOf({ spot: props.focus ?? null, size: room ? [room.w, room.h] : [0, 0], pane: size, scale }), d: 0 }
    : followed;
  const { onEye, still } = props;
  const eye = followed.eye;
  useEffect(() => {
    if (!still && room && size[0] > 0) onEye?.(eye);
  }, [still, room, size, eye, onEye]);
  // The rows lean across as the camera moves on: a + b y pixels per metre (view.ts), here in screen pixels.
  const [a, b] = room?.lean.side ?? [0, 0];
  const lean = useMemo(() => ({ skew: d * b, shift: d * a * scale }), [a, b, d, scale]);
  const pinScroll = (e: UIEvent<HTMLDivElement>) => {
    e.currentTarget.scrollLeft = 0;
    e.currentTarget.scrollTop = 0;
  };
  return (
    <div
      ref={pane}
      className="relative min-h-0 min-w-0 flex-1 overflow-hidden"
      // The founder held in the middle at a wall sees past the grounds: the lawn goes on there.
      style={props.still ? undefined : { backgroundColor: LAWN }}
      // Focus going to something out of view scrolls even a pane that hides its overflow; only the walk moves the view.
      onScroll={pinScroll}
    >
      {/* Placed only once the pane is measured, so an example office's glide starts from where it belongs. */}
      {room && size[0] > 0 && (
        <div
          className="absolute top-0 left-0 origin-top-left"
          style={{
            width: room.w * scale,
            height: room.h * scale,
            transform: `translate(${at[0]}px, ${at[1]}px) matrix(1, 0, ${lean.skew}, 1, ${lean.shift}, 0)`,
            // An example office glides between what it shows; a walked one follows the founder at once.
            transition: props.still ? 'transform 400ms, width 400ms, height 400ms' : undefined,
          }}
        >
          <Leaning.Provider value={lean}>
            <Aimed value={still ? room.lean.eye : eye}>{props.children}</Aimed>
          </Leaning.Provider>
        </div>
      )}
    </div>
  );
}
