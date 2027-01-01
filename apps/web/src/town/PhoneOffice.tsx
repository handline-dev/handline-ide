// The phone's Town page: one office, look only, framed whole for a portrait screen (phoneMain.tsx hosts it). No founder but in a sample
// (PhoneSample.tsx), no walking in, no window or menu: the host's scene is drawn as the app's office is (office.ts, Cast.tsx), a tap on a
// person names it back to the host.
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { OWN } from '@handline/app-core/look';
import { Lawn } from '#src/town/Lawn.tsx';
import { Layer } from '#src/town/Layer.tsx';
import { Bubbles, castOf, Names, OFFICE_SCALE, shadowsOf } from '#src/town/Cast.tsx';
import { MarksOf } from '#src/town/Marks.tsx';
import { OfficeDoor, OfficePicture, useOfficeGL } from '#src/town/OfficePicture.tsx';
import { Followed } from '#src/town/Followed.tsx';
import { KindsOf, screenKind } from '#src/town/monitors.tsx';
import { OfficeNow, useOfficeNow } from '#src/town/spots.ts';
import { useCrowd, usePlaced, useToDesks, type Crowd } from '#src/town/crowd.ts';
import { useSteady } from '#src/town/steady.ts';
import { useOffice, type Drawn } from '#src/town/office.ts';
import { useSeeThrough } from '#src/town/Cast.tsx';
import { useEvening } from '#src/town/daylight.ts';
import { EVENING_YARD, lawnAt } from '#src/town/palette.ts';
import { SLAB } from '#src/town/room.ts';
import { paceFrames } from '#src/town/frames.ts';
import { ReadCells } from '#src/town/hungCells.tsx';
import type { Art } from '#src/town/offer.ts';
import { arrangedOf, farthestOf, frameOf, houseOf, personAt, PHONE_ZOOM, wholeOf, type Scene } from '#src/town/phoneScene.ts';
import type { Founder } from '#src/town/founder.tsx';
import { seatedAt, Talk, useGiven } from '#src/town/PhoneSample.tsx';
import type { Pair } from '#src/town/zoom.ts';
import type { Off } from '#src/town/laid.ts';
import { useSize } from '#src/ui/useSize.ts';
import { usePhoneLook } from '#src/town/phoneLook.ts';

/** How often the frames may step a second at rest (a screen's text, a door), while people walk, and while a finger moves the view (every
 *  display frame): a small office needs no more at rest, and a phone's battery is spared. */
const [REST_FPS, WALK_FPS, TOUCH_FPS, IDLE_FPS] = [10, 30, 0, 3];
/** How long (ms) with no touch before the frames at rest drop to IDLE_FPS. */
const IDLE_MS = 20_000;
const NONE_OFF: Off = new Map();
const NO_CHEERS = new Map<string, number>();
/** Nobody of the founder's is drawn, and the camera follows nobody. */
const NOBODY = { get: () => null, subscribe: () => () => {} } as unknown as Founder;

/** The scene's office drawn in the page's whole size; `visible` false stops every frame; `onAgent` hears a tap on a person. */
export function PhoneOffice({ scene, visible, onAgent }: { scene: Scene; visible: boolean; onAgent: (agent: string) => void }) {
  const crowd = useCrowd();
  const base = useMemo(() => houseOf(scene), [scene.workspace, scene.listed, scene.agents, scene.sample?.lead]); // eslint-disable-line react-hooks/exhaustive-deps
  const house = useSteady(base);
  const desks = useToDesks(crowd, house);
  const layoutKey = scene.office ? `${scene.office.version}:${JSON.stringify(scene.office.layout)}` : '';
  const arranged = useMemo(() => arrangedOf(scene.office), [layoutKey]); // eslint-disable-line react-hooks/exhaustive-deps
  const [art, setArt] = useState<Art>({});
  const { office, drawn } = useOffice({ house, dark: desks, density: 'wide', arranged, art, where: scene.workspace });
  const evening = useEvening();
  const lawn = lawnAt(evening, EVENING_YARD);
  return (
    <div className="flex h-dvh w-full flex-col overflow-hidden" style={{ backgroundColor: lawn }}>
      {Object.entries(scene.pictures ?? {}).map(([id, url]) => (
        <ReadCells key={id} url={url} onRead={(cells) => setArt((was) => ({ ...was, [id]: cells }))} />
      ))}
      {drawn && <Room scene={scene} visible={visible} house={house} crowd={crowd} office={office} drawn={drawn} onAgent={onAgent} />}
    </div>
  );
}

type RoomProps = Pick<ReturnType<typeof useOffice>, 'office'> & {
  scene: Scene;
  visible: boolean;
  house: ReturnType<typeof houseOf>;
  crowd: Crowd;
  drawn: Drawn;
  onAgent: (agent: string) => void;
};

function Room({ scene, visible, house, crowd, office, drawn, onAgent }: RoomProps) {
  const pane = useRef<HTMLDivElement>(null);
  const [pw, ph] = useSize(pane, (el) => [el.clientWidth, el.clientHeight] as const, [0, 0] as const);
  usePlaced(crowd, drawn.stage);
  const { sample } = scene;
  useGiven(crowd, sample?.gives ?? null);
  const sampled = !!sample;
  const founder = useMemo(() => (sampled ? seatedAt(drawn.cast.mine) : NOBODY), [sampled, drawn]);
  const [touched, setTouched] = useState(false);
  const walking = useSyncExternalStore(crowd.subscribe, () => crowd.get().size > 0);
  const [idle, setIdle] = useState(false);
  useEffect(() => {
    if (touched) return;
    const timer = setTimeout(() => setIdle(true), IDLE_MS);
    return () => clearTimeout(timer);
  }, [touched]);
  useEffect(() => {
    paceFrames({ fps: touched ? TOUCH_FPS : walking ? WALK_FPS : idle ? IDLE_FPS : REST_FPS, paused: !visible });
  }, [visible, touched, walking, idle]);
  const base = OFFICE_SCALE * PHONE_ZOOM;
  const framed = pw > 0 && ph > 0;
  const { zoom, centre, moved } = usePhoneLook(pane, {
    base,
    farthest: framed ? farthestOf(drawn.shape, [pw, ph], base) : 1,
    frame: (at, around) => (framed ? frameOf(drawn.shape, [pw, ph], { scale: at, focus: around ?? undefined }) : null),
    touching: (on) => {
      setTouched(on);
      if (on) setIdle(false);
    },
  });
  const scale = base * (sample && framed ? wholeOf(drawn.shape, [pw, ph], base) : zoom);
  const focus: Pair | null = framed ? frameOf(drawn.shape, [pw, ph], { scale, focus: centre ?? undefined }) : null;
  const seeThrough = useSeeThrough(office, founder, crowd);
  const kinds = useMemo(() => new Map(house.people.map((p) => [p.key, screenKind(p.motion, { page: !!p.pages?.length })])), [house.people]);
  const tapped = (at: [number, number]) => {
    if (moved.current) return;
    const now = office.shown() ?? drawn;
    const key = personAt({ figures: now.cast.figures, movers: crowd.get(), ground: now.ground, at });
    if (key) onAgent(key);
  };
  return (
    <OfficeNow value={office}>
      <Followed
        pane={pane}
        founder={NOBODY}
        room={{ w: drawn.w, h: drawn.h, toPixel: drawn.ground.toPixel, lean: drawn.lean, shape: drawn.shape }}
        size={[pw, ph]}
        scale={scale}
        still
        paneCanvas
        focus={focus}
      >
        {pw > 0 && (
          <KindsOf value={kinds}>
            <div className="relative" style={{ width: drawn.w * scale, height: drawn.h * scale }} role="img" aria-label="Office">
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
                off={NONE_OFF}
                onPoint={(what, at) => what === 'click' && at && tapped(at)}
              >
                <Seated crowd={crowd} founder={founder} />
                <Layer drawn={drawn} scale={scale}>
                  <Names drawn={drawn} crowd={crowd} scale={scale} hires={!sample} you={false} />
                </Layer>
                {drawn.front.door && <OfficeDoor swing={null} onDone={() => {}} />}
              </OfficePicture>
              <Layer drawn={drawn} scale={scale}>
                <Bubbles drawn={drawn} crowd={crowd} />
                {sample && <Talk drawn={drawn} sample={sample} scale={scale} />}
                <MarksOf drawn={drawn} crowd={crowd} people={house.people} scale={scale} cheers={NO_CHEERS} me={scene.me} pops={[]} />
              </Layer>
            </div>
          </KindsOf>
        )}
      </Followed>
    </OfficeNow>
  );
}

/** Everyone seated or walking, pushed onto the office's canvas as the people move (Cast.tsx People). */
function Seated({ crowd, founder }: { crowd: Crowd; founder: Founder }) {
  const gl = useOfficeGL();
  const office = useOfficeNow();
  useEffect(() => {
    if (!gl || !office) return;
    const put = () => {
      const drawn = office.shown();
      if (!drawn) return;
      const movers = crowd.get();
      gl.set({
        sprites: castOf({ drawn, me: founder.get(), movers, cheers: NO_CHEERS, look: OWN }),
        shadows: shadowsOf(drawn, founder.get(), movers),
      });
    };
    put();
    const offs = [crowd.subscribe(put), office.subscribe(put)];
    return () => offs.forEach((off) => off());
  }, [gl, office, crowd, founder]);
  return null;
}
