// A workspace's office, shown when its building is clicked: a 3D room drawn as pixel art (room.ts, fit.ts, scene3d.ts, people.ts), drawn
// at one size filling the pane, the view following the founder. The founder walks in it (founder.tsx): a click on the floor walks there,
// on a person, desk, its papers or the founder's desk walks there, and standing beside it opens its chat, its tasks or the decisions in
// the nearby window (NearWindow.tsx); on the empty desk hires; on the floor plan picks compact or roomy (PlanBoard.tsx); the dice in the
// bar rolls another arrangement (layout.ts). Targets.tsx lays these over the picture; Marks.tsx, monitors.tsx. The door opens when walked
// into or clicked; Escape never leaves. A person whose place changes walks to the new one (crowd.ts, Cast.tsx).
import { Dices } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { House } from '#src/town/model.ts';
import { Marks } from '#src/town/Marks.tsx';
import { DESK, Targets } from '#src/town/Targets.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import { THROUGH } from '#src/town/palette.ts';
import { DoorSwing, type Way } from '#src/town/door.tsx';
import { useWalker, type Founder } from '#src/town/founder.tsx';
import type { Spot as FloorSpot } from '#src/town/walk.ts';
import { useDrawn } from '#src/town/office.ts';
import { useSteady } from '#src/town/steady.ts';
import { Monitors, MotionsOf } from '#src/town/monitors.tsx';
import { useCrowd, usePlaced, useToDesks } from '#src/town/crowd.ts';
import { useFollow } from '#src/town/pan.ts';
import { TeamName } from '#src/town/TeamName.tsx';
import { useCheers } from '#src/town/cheers.ts';
import { Bubbles, JoinOutline, OFFICE_SCALE, People, useSeeThrough, useThroughDoor } from '#src/town/Cast.tsx';
import { NearWindow, type Sought } from '#src/town/NearWindow.tsx';
import { thingsOf } from '#src/town/near.ts';
import { figuresOf } from '#src/town/sheet.ts';
import { PlanBoard, useDensity } from '#src/town/PlanBoard.tsx';
import { useLayout } from '#src/town/layout.ts';
import { hasMeeting } from '#src/town/plan.ts';
import { IconButton } from '#src/ui/IconButton.tsx';

const PIXEL = { imageRendering: 'pixelated' } as const;
/** How much of the front wall shows while a person reaches into it. */
const SEE_THROUGH = 0.4;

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

export function Inside({
  house,
  cameIn,
  onBack,
}: {
  house: House;
  /** The founder walked in by the door, which then shuts behind it. */
  cameIn: boolean;
  onBack: () => void;
}) {
  const { show } = useTownShown();
  const [pane, [pw, ph]] = useSize();
  const crowd = useCrowd();
  // One size whatever the room, grown only so the room covers the pane edge to edge; a room bigger than the pane follows the founder. One
  // walking to its desk sits before its screen lights.
  const [density, setDensity] = useDensity(house.key);
  const [layout, reroll] = useLayout(house.key, density === 'roomy' && hasMeeting(house.people.length));
  // Where each sits holds steady through a moment's state, so nobody gets up and sits back down for it.
  const drawn = useDrawn(useSteady(house), useToDesks(crowd), density, layout);
  usePlaced(crowd, drawn?.stage ?? null);
  const scale = drawn ? Math.max(OFFICE_SCALE, pw / drawn.w, ph / drawn.h) : OFFICE_SCALE;
  // The door, pushed open into the room as the founder comes in, shuts behind it; walking down into it pushes it open out, toward the
  // viewer, and then goes back out to the city. One of the people (`crowd`) coming or going holds it open while in the doorway.
  const [swing, setSwing] = useState<{ way: Way; from?: FloorSpot; out?: boolean; crowd?: boolean } | null>(
    cameIn ? { way: 'shut' } : null,
  );
  const founder = useWalker(drawn?.ground ?? null, house.key, ([x, z], [, dz]) => {
    const entry = drawn?.ground.entry;
    if (!swing && entry && dz > 0 && Math.abs(x - entry[0]) < 0.35 && z > entry[1]) setSwing({ way: 'open', from: [x, z], out: true });
  });
  // One whose task is finished celebrates a few seconds.
  const cheers = useCheers();
  // The front wall goes see-through while a person reaches into it.
  const seeThrough = useSeeThrough(drawn, founder, crowd);
  // The door opens for whoever comes near it once it is free, and shuts when nobody is near.
  const through = useThroughDoor(crowd, drawn?.stage.door);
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
  const decisions = house.decisions.length;

  /** Walks out of the door: up to it, then, once nobody else swings it, it opens and the founder goes back to the city. */
  const goOut = () => {
    const entry = drawn?.ground.entry;
    if (entry) founder.go(entry, () => setLeaving(founder.get()?.at ?? entry));
  };

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <div className="flex h-9 shrink-0 items-center gap-2 border-b border-border px-2 text-sm">
        <button type="button" onClick={onBack} className="rounded-md px-1.5 py-0.5 text-muted hover:bg-hover hover:text-fg">
          ← Town
        </button>
        <TeamName team={house.key} name={house.name} fixed={house.hq} />
        <span className="truncate text-xs text-muted">
          {house.working ? `${house.working} of ${house.people.length} at work` : 'Lights off'}
        </span>
        <span className="flex-1" />
        {!house.hq && (
          <IconButton label="Another layout" onClick={reroll}>
            <Dices size={16} />
          </IconButton>
        )}
        <button
          type="button"
          onClick={() => show(DESK.opens, DESK.title)}
          className="flex items-center gap-1.5 rounded-md px-1.5 py-0.5 text-muted hover:bg-hover hover:text-fg"
        >
          Decisions
          {decisions > 0 && <span className="rounded-full bg-danger px-1.5 text-xs font-medium text-accent-fg">{decisions}</span>}
        </button>
      </div>
      <div className="relative flex min-h-0 flex-1">
        <Followed
          pane={pane}
          founder={founder}
          room={drawn && { w: drawn.w, h: drawn.h, toPixel: drawn.ground.toPixel }}
          size={[pw, ph]}
          scale={scale}
        >
          {drawn && pw > 0 && (
            <>
              <MotionsOf value={motions}>
                <svg
                  width={drawn.w * scale}
                  height={drawn.h * scale}
                  viewBox={`0 0 ${drawn.w} ${drawn.h}`}
                  className="block"
                  role="img"
                  aria-label={`${house.name}'s office`}
                >
                  <image
                    href={drawn.url}
                    width={drawn.w}
                    height={drawn.h}
                    style={PIXEL}
                    onClick={(e) => {
                      const r = e.currentTarget.getBoundingClientRect();
                      setSought(null);
                      founder.go(drawn.ground.toFloor((e.clientX - r.left) / scale, (e.clientY - r.top) / scale));
                    }}
                  />
                  <Monitors screens={drawn.screens} />
                  {drawn.cast.join && <JoinOutline join={drawn.cast.join} />}
                  <People drawn={drawn} founder={founder} crowd={crowd} scale={scale} cheers={cheers} />
                  <g opacity={seeThrough ? SEE_THROUGH : 1} style={{ transition: 'opacity 150ms' }} className="pointer-events-none">
                    <image href={drawn.front.url} width={drawn.w} height={drawn.h} style={PIXEL} />
                    {drawn.front.door && drawn.leaves && swing && (
                      <DoorSwing
                        pic={drawn.front.pic}
                        door={{ box: drawn.front.door, through: THROUGH, leaves: drawn.leaves }}
                        toPixel={drawn.ground.toPixel}
                        way={swing.way}
                        out={swing.out}
                        onDone={() => {
                          if (swing.crowd && swing.way === 'open') return; // held open till they are through
                          if (swing.way !== 'open') return setSwing(null);
                          // Sent somewhere else while it opened: it shuts again.
                          const [me, from] = [founder.get()?.at, swing.from];
                          if (me && from && Math.hypot(me[0] - from[0], me[1] - from[1]) < 0.05) onBack();
                          else setSwing({ way: 'shut', out: true });
                        }}
                      />
                    )}
                  </g>
                  <Bubbles drawn={drawn} crowd={crowd} />
                  <Marks drawn={drawn} crowd={crowd} people={house.people} scale={scale} cheers={cheers} />
                </svg>
              </MotionsOf>
              <Targets drawn={drawn} scale={scale} house={house} founder={founder} onOut={goOut} onSeek={seek} />
              {drawn.cast.board && (
                <PlanBoard board={drawn.cast.board} scale={scale} founder={founder} density={density} onDensity={setDensity} />
              )}
            </>
          )}
        </Followed>
        {drawn && (
          <NearWindow
            founder={founder}
            things={thingsOf(drawn.cast, house.people, DESK)}
            rows={figuresOf(drawn.stage.people)}
            sought={sought}
          />
        )}
      </div>
    </div>
  );
}

type Room = { w: number; h: number; toPixel: (x: number, y: number, z: number) => [number, number] };

/** The pane, with the room placed where the founder's walk has it; only this draws again at each step. */
function Followed(props: {
  pane: React.RefObject<HTMLDivElement | null>;
  founder: Founder;
  room: Room | null;
  size: [number, number];
  scale: number;
  children: ReactNode;
}) {
  const { pane, founder, room, size, scale } = props;
  const at = useFollow(founder, room?.toPixel ?? null, room ? [room.w, room.h] : [0, 0], size, scale);
  return (
    <div
      ref={pane}
      className="relative min-h-0 min-w-0 flex-1 overflow-hidden"
      // Focus going to something out of view scrolls even a pane that hides its overflow; only the walk moves the view.
      onScroll={(e) => {
        e.currentTarget.scrollLeft = 0;
        e.currentTarget.scrollTop = 0;
      }}
    >
      {room && (
        <div
          className="absolute top-0 left-0"
          style={{ width: room.w * scale, height: room.h * scale, transform: `translate(${at[0]}px, ${at[1]}px)` }}
        >
          {props.children}
        </div>
      )}
    </div>
  );
}
