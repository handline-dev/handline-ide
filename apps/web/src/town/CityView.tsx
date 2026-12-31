// The city, drawn like the offices (street.ts, live.ts). The wheel, the office's zoom buttons, + and - and M zoom (camera.tsx). A click on a building
// walks the founder in, on the street walks there; a double click, or any zoomed all the way out, races it there.
// The building site adds a workspace; the town's places (places.ts) open Settings, the mail, the board or Help; the HQ's screen, Requests.
import { useEffect, useEffectEvent, useMemo, useRef, useState, useSyncExternalStore, type MouseEvent, type UIEvent } from 'react';
import { newWorkspace } from '#src/NewWorkspace.tsx';
import { openPalette } from '#src/palette/store.ts';
import { Placed, useCamera, type Camera, useTownKeys, useWheelZoom } from '#src/town/camera.tsx';
import { SITE, type City } from '#src/town/city.ts';
import { isPlace, usePlaces } from '#src/town/places.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { stepOf, useCity, type Drawn, type Town } from '#src/town/cityPicture.ts';
import { CityCanvas } from '#src/town/CityCanvas.tsx';
import { MyLook } from '#src/town/MyLook.tsx';
import { useByHq } from '#src/town/others.ts';
import { PeopleByHq } from '#src/town/OtherPeople.tsx';
import { Lawn } from '#src/town/Lawn.tsx';
import { useEvening } from '#src/town/daylight.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { EVENING_OUT, lawnAt } from '#src/town/palette.ts';
import { FounderName, useFounder, useWalker, type Founder } from '#src/town/founder.tsx';
import type { Way } from '#src/town/door.tsx';
import { DOOR, SLAB } from '#src/town/room.ts';
import type { Rise } from '#src/town/cityAbove.ts';
import { CityPlan } from '#src/town/CityPlan.tsx';
import { Signs, YouTag, type Sign } from '#src/town/Signs.tsx';
import type { HouseSpot } from '#src/town/city.ts';
import { Dust, riseLeft, useRising } from '#src/town/rising.tsx';
import { CITY_PERSON_PX, HQ_SCREEN, type Door } from '#src/town/street.ts';
import { WaitsBoard, WaitsPlate } from '#src/town/WaitsBoard.tsx';
import { NEAR_PX } from '#src/town/view.ts';
import { leanBy } from '#src/town/pan.ts';
import { ZoomPill } from '#src/town/officeView.tsx';
import { useSize } from '#src/ui/useSize.ts';
import { useLookAround } from '#src/town/lookAround.ts';
import { cityFit } from '#src/town/fitView.ts';
import type { Spot } from '#src/town/walk.ts';

export type { Sign };

/** The building site's sign: what a click on it does. */
const SITE_SIGN: Sign = { name: '+ New workspace', short: '+', sub: '', decisions: 0, more: 0, action: true };
/** The least time the founder hurries toward a building before going in: as long as the longest rush (founder.tsx), so it gets there. */
const HEAD_MS = 800;
/** How long after the click that asks for it the form that adds a team opens. */
const FORM_MS = 250;

/** How close below a building's front the founder must be, in metres, to be at its door: walking up there takes it in, and its door
 *  stays open while it is there. */
const AT_DOOR = 0.7;
/** How close the founder stands to a front on its doorstep, where held keys stop it: it goes in from there. */
const DOORSTEP = 0.3;
/** At its door: before its front, or in its doorway. */
const atDoor = (d: Door, [x, z]: Spot) => x > d.x0 && x < d.x1 && z > Math.min(d.front, d.inside[1] - 0.01) && z - d.front < AT_DOOR;
/** The close-up's scale, shown as 100%. */
const CLOSE = NEAR_PX / CITY_PERSON_PX;
/** A door swinging; `from` is where the founder stood when it began to open. */
type Swinging = { key: string; way: Way; from?: Spot };

/** Toward a building: the founder hurries there, the camera with it, and goes in (`onThere`) once it is up, whether or not the walk got
 *  there. */
function useHeadFor(founder: Founder, doors: readonly Door[], { toward, onThere }: { toward: string | null; onThere: () => void }) {
  const headed = useRef<string | null>(null);
  const going = useRef(0);
  useEffect(() => () => clearTimeout(going.current), []);
  const there = useEffectEvent(() => onThere());
  useEffect(() => {
    const d = doors.find((d) => d.key === toward);
    if (!d || headed.current === toward) return;
    headed.current = toward;
    founder.rush(d.at);
    const wait = Math.max(riseLeft(d.key), HEAD_MS);
    going.current = window.setTimeout(there, wait);
  }, [toward, doors, founder]);
}

const pinScroll = (e: UIEvent<HTMLDivElement>) => {
  e.currentTarget.scrollLeft = 0;
  e.currentTarget.scrollTop = 0;
};

/** Over the city's pane until its first picture is drawn, so the lawn under it is not seen alone. */
const CityOpening = () => (
  <div className="absolute inset-0 z-30 flex items-center justify-center bg-bg text-muted">
    <Spinner size={24} label="Opening Town" />
  </div>
);

/** The lawn under the city's picture: it goes first. */
function LawnUnder({
  camera,
  from,
  drawn,
  scale,
  town,
}: {
  camera: Camera;
  from: Parameters<typeof Placed>[0]['from'];
  drawn: Drawn;
  scale: number;
  town: Town;
}) {
  return (
    <Placed camera={camera} from={from}>
      <svg
        width={drawn.w * scale}
        height={drawn.h * scale}
        viewBox={`0 0 ${drawn.w} ${drawn.h}`}
        className="pointer-events-none absolute top-0 left-0 overflow-visible"
      >
        <Lawn w={town.room.w} d={town.room.d} y={-SLAB} toPixel={drawn.view.toPixel} />
      </svg>
    </Placed>
  );
}

export function CityView({
  city,
  signs,
  onPlace,
  arranging,
  left,
  before,
  toward,
  onThere,
  onWalk,
  onEnter,
  onMade,
}: {
  city: City;
  signs: Record<string, Sign>;
  /** A house put somewhere, or turned, while the city is arranged. */
  onPlace: (key: string, spot: HouseSpot) => void;
  /** The buildings are being arranged: a click goes nowhere and opens nothing. */
  arranging: boolean;
  /** The building the founder last came out of: it steps out of that door. None when the city is first shown. */
  left: string | null;
  /** The building the founder stands before when the city first shows, when it came out of none. */
  before: string | null;
  /** A building the founder hurries to, the camera with it; `onThere` once the building is up. */
  toward: string | null;
  onThere: () => void;
  /** The founder walks. */
  onWalk?: () => void;
  /** The founder goes into a building. */
  onEnter: (key: string) => void;
  /** A new team was made at the building site: its name. */
  onMade: (name: string) => void;
}) {
  const townPlaces = usePlaces();
  const { show } = useTownShown();
  const town = useCity(city, townPlaces.live);
  // Placed from the step of where the camera stands now (useCamera), from by the door before it is placed: in between it leans (Placed).
  const [eye, setEye] = useState<number | null>(null);
  const drawn = town.at(eye ?? town.start);
  const [pane, setPane] = useState<HTMLDivElement | null>(null);
  // The camera over the city, all the way up and still (cityAbove.ts), once it is arranged.
  const [up, setUp] = useState<Rise | null>(null);
  const [pw, ph] = useSize(pane, (el) => [el.clientWidth, el.clientHeight] as const, [0, 0] as const);
  const walk = useMemo(() => {
    const door = drawn.doors.find((d) => d.key === left);
    // Out of a building, the founder steps out of its door, wherever it stood in the city before it went in.
    if (door) return { ...drawn.ground, outOf: door.inside };
    const at = drawn.doors.find((d) => d.key === before);
    return at ? { ...drawn.ground, outOf: at.out } : drawn.ground;
  }, [drawn, left, before]);
  const rising = useRising(drawn.doors.map((d) => d.key));
  // The door swinging, if any: one the founder came out of starts open. `live` is the latest, for walks that end after a render.
  const [swing, setSwing] = useState<Swinging | null>(() => (left ? { key: left, way: 'held' } : null));
  const live = useRef(swing);
  useEffect(() => {
    live.current = swing;
  });
  const swingTo = (next: Swinging | null) => {
    live.current = next;
    setSwing(next);
  };
  // The place last used by walking up into it: it opens once, until the founder has stepped away from it.
  const used = useRef<string | null>(null);
  /** What a place opens, once while the founder stays at it. */
  const openOnce = (key: string) => {
    if (used.current === key) return;
    used.current = key;
    townPlaces.open(key, show);
  };
  /** Out of door `d`, one square out, where the door shuts behind the founder. */
  const goOut = (f: Founder, d: Door) =>
    f.go(d.out, () => {
      if (live.current?.key === d.key && live.current.way === 'held') swingTo({ key: d.key, way: 'shut' });
    });
  /** In through a door: into its office; at a place, what it opens, and back out of its door. */
  const goIn = (f: Founder, d: Door) => {
    if (!isPlace(d.key)) return onEnter(d.key);
    openOnce(d.key);
    goOut(f, d);
  };
  /** Through an open door: from its doorstep into its doorway and in; a place opens from the doorstep. */
  const walkIn = (f: Founder, d: Door) => {
    const me = f.get();
    const inside = () => (isPlace(d.key) ? goIn(f, d) : f.through([d.inside], () => goIn(f, d)));
    if (!me || me.at[1] - d.front < DOORSTEP) inside();
    else f.go(d.in, inside);
  };
  /** At a door: the founder faces it while it opens, and goes in once it is open. Another door swinging snaps shut. */
  const enter = (f: Founder, d: Door) => {
    const s = live.current;
    if (s?.key === d.key && s.way === 'held') return walkIn(f, d);
    if (s?.key === d.key && s.way !== 'shut') return;
    f.turn('up');
    swingTo({ key: d.key, way: 'open', from: f.get()?.at });
  };
  const founder = useWalker(walk, 'city', (at, [, dz], f) => {
    if (dz >= 0) return;
    const door = drawn.doors.find((d) => atDoor(d, at));
    if (door && !(isPlace(door.key) && used.current === door.key)) enter(f, door);
    const stop = drawn.stops.find((d) => d.key !== SITE && atDoor(d, at));
    if (stop) openOnce(stop.key);
  });
  useHeadFor(founder, drawn.doors, { toward, onThere });
  const walked = useEffectEvent(() => onWalk?.());
  useEffect(() => founder.subscribe(() => founder.get()?.moving && walked()), [founder]);
  // Away from the place it used, the founder may use it again.
  useEffect(
    () =>
      founder.subscribe(() => {
        const me = founder.get();
        const at = [...drawn.doors, ...drawn.stops].find((d) => d.key === used.current);
        if (!me || !at || !atDoor(at, me.at)) used.current = null;
      }),
    [founder, drawn],
  );
  // The whole town is the city's ground in the pane, the lawn round it left to run past the pane's edges.
  const [x0, x1] = drawn.shape.side(drawn.shape.bottom);
  // A drag looks round the city till the founder moves.
  const away = useLookAround({
    pane,
    founder,
    on: true,
    view: () => ({ ground: walk, scale: camera.scale(), size: [town.room.w, town.room.d] }),
  });
  const { camera, level, scale, can, farthest } = useCamera({
    founder,
    size: [Math.ceil(x1 - x0), Math.ceil(drawn.shape.bottom - drawn.shape.top)],
    pane: [pw, ph],
    look: town.look,
    middle: town.frame.middle,
    span: [0, town.room.w],
    close: CLOSE,
    away,
  });
  // The camera stands across from what the pane's middle shows, wherever the founder is.
  const aimed = useSyncExternalStore(camera.subscribe, () => stepOf(camera.eye(), town.room.w));
  if (aimed !== null && aimed !== eye) setEye(aimed);
  useWheelZoom(pane, camera);
  const whole = cityFit({ camera, look: away, shape: drawn.shape, toFloor: walk.toFloor });
  useTownKeys(pane, { find: openPalette, toggle: () => can && whole.toggle(), step: (dir) => can && camera.step(dir) });
  const swung = drawn.doors.find((d) => d.key === swing?.key);
  const near = useFounder(founder, (me) => !me || !swung || atDoor(swung, me.at));
  // Out of the doorway the founder came out of.
  const out = useRef(left);
  const goOutOf = useEffectEvent((d: Door) => goOut(founder, d));
  useEffect(() => {
    const d = drawn.doors.find((d) => d.key === out.current);
    if (!d) return;
    out.current = null;
    goOutOf(d);
  }, [walk, drawn, founder]);
  const way = swing && (swing.way === 'held' && !near ? 'shut' : swing.way);
  // The form opens a moment after the click that asks for it, so the second click of a double click does not land on it and close it.
  const opening = useRef(0);
  useEffect(() => () => clearTimeout(opening.current), []);
  const addTeam = () => {
    clearTimeout(opening.current);
    opening.current = window.setTimeout(() => void newWorkspace('New workspace').then((made) => made && onMade(made.name)), FORM_MS);
  };
  const others = useByHq(city, drawn.stops);
  const evening = useEvening();
  const lawn = lawnAt(evening, EVENING_OUT);
  // The lawn is all there is to see till the city's first picture is drawn: a turning mark covers it, not a green flash.
  const [shown, setShown] = useState(false);
  if (pw === 0) return <div ref={setPane} className="min-h-0 flex-1" />;
  /** What arriving before a building does: its door opens and the founder goes in; at the building site, the form that adds a team. */
  const arrive = (d: Door) => {
    if (d.key === SITE) addTeam();
    else if (drawn.stops.some((s) => s.key === d.key)) townPlaces.open(d.key, show);
    else enter(founder, d);
  };
  const pick = (d: Door, { twice }: { twice: boolean }) => {
    // A double click, or one zoomed all the way out, races there instead of walking.
    (twice || farthest ? founder.rush : founder.go)(d.at, () => arrive(d));
  };
  const places = [...drawn.doors, ...drawn.stops];
  const waitsBox = drawn.boxes.get(HQ_SCREEN);
  const openRequests = () => show('requests', 'Requests');
  // Where the click is on the pane, then back through the camera's place and the lean to the picture's pixel as placed.
  const walkToFloor = (e: MouseEvent<SVGRectElement>) => {
    if (!pane || arranging) return;
    const r = pane.getBoundingClientRect();
    const [ox, oy] = camera.at().split(',').map(Number);
    const k = camera.scale();
    const { skew, shift } = leanBy(drawn.view.side, (camera.eye() ?? drawn.eye) - drawn.eye, k);
    const [x, y] = [e.clientX - r.left + pane.scrollLeft - ox, e.clientY - r.top + pane.scrollTop - oy];
    founder.go(walk.toFloor((x - skew * y - shift) / k, y / k));
  };
  const from = { eye: drawn.eye, side: drawn.view.side };
  return (
    // Tab to a building out of view scrolls even a pane that hides its overflow; only the camera moves the view. The founder held in the
    // middle near the town's edge sees past its grounds: the lawn goes on there, as round an office.
    <div ref={setPane} className="relative min-h-0 flex-1 overflow-hidden" style={{ backgroundColor: lawn }} onScroll={pinScroll}>
      {!arranging && <LawnUnder camera={camera} from={from} drawn={drawn} scale={scale} town={town} />}
      <CityCanvas
        town={town}
        drawn={drawn}
        swing={
          swung?.leaves && way
            ? {
                tag: `${DOOR}:${swung.key}`,
                way,
                onDone: () => {
                  if (way === 'shut') return swingTo(null);
                  if (way !== 'open') return;
                  swingTo({ key: swung.key, way: 'held' });
                  // Sent somewhere else while it opened: the door shuts as it walks away.
                  const me = founder.get();
                  const from = swing?.from;
                  if (me && from && Math.hypot(me.at[0] - from[0], me.at[1] - from[1]) < 0.05) walkIn(founder, swung);
                },
              }
            : null
        }
        camera={camera}
        pane={[pw, ph]}
        founder={founder}
        ground={walk}
        others={others}
        above={arranging}
        onAbove={setUp}
        onShown={() => setShown(true)}
      />
      {!shown && <CityOpening />}
      {!arranging && (
        <Placed camera={camera} from={from}>
          <svg
            width={drawn.w * scale}
            height={drawn.h * scale}
            viewBox={`0 0 ${drawn.w} ${drawn.h}`}
            className="relative"
            role="group"
            aria-label="Your workspaces as a city"
          >
            <rect width={drawn.w} height={drawn.h} fill="transparent" onClick={walkToFloor} />
            <Signs
              doors={places}
              signs={{ ...signs, ...townPlaces.signs, [SITE]: SITE_SIGN }}
              boxes={drawn.boxes}
              scale={scale}
              onPick={pick}
            />
            {[...rising.keys()].map((key) => {
              const box = drawn.boxes.get(`house:${key}`);
              return box && <Dust key={key} box={box} />;
            })}
            {waitsBox && scale >= 1 && <WaitsBoard box={waitsBox} scale={scale} onOpen={openRequests} />}
            {scale < 1 ? (
              <YouTag founder={founder} ground={walk} scale={scale} />
            ) : (
              <FounderName founder={founder} ground={walk} text="You" scale={scale} />
            )}
          </svg>
          <PeopleByHq others={others} ground={walk} scale={scale} arranging={arranging} />
          <MyLook founder={founder} ground={() => walk} scale={scale} />
          {waitsBox && scale < 1 && (
            <svg
              width={drawn.w * scale}
              height={drawn.h * scale}
              viewBox={`0 0 ${drawn.w} ${drawn.h}`}
              className="pointer-events-none absolute top-0 left-0"
            >
              <WaitsPlate box={waitsBox} w={drawn.w} h={drawn.h} scale={scale} onOpen={openRequests} />
            </svg>
          )}
        </Placed>
      )}
      {arranging && up && <CityPlan city={city} signs={signs} onPlace={onPlace} up={up} />}
      {can && !arranging && (
        <ZoomPill can={{ in: level < 1, out: level > 0 }} step={camera.step} percent={(scale / CLOSE) * 100} onFit={whole.fit} />
      )}
    </div>
  );
}
