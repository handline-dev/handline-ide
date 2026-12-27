// The town's colours, the same in light and dark: warm walls and floor boards, the colour of each kind of block. The furniture
// (furniture.ts) and the city (street.ts) give most of their blocks colours of their own.
import type { Kind } from '#src/town/room.ts';

export type RGB = [number, number, number];

/** The names under the people: dark ink with a light halo, readable on the floor and the furniture. */
// eslint-disable-next-line no-restricted-syntax -- drawn art keeps its own colours in light and dark, not the theme's roles
const css = ([r, g, b]: RGB) => `rgb(${r} ${g} ${b})`;
export const NAME_INK = css([74, 64, 56]);
export const NAME_HALO = css([255, 250, 240]);
/** The mark of one on hold: the names' ink, quieter. */
export const NAME_MUTED = css([100, 87, 77]);
/** The steps done of a task, on the bar over its agent's head, and the steps left. */
export const STEP_LEFT = css([222, 210, 194]);
export const STEP_DONE = css([72, 150, 92]);
/** The confetti thrown for a finished task: the steps' green and four bright ones. */
export const CONFETTI = [STEP_DONE, css([240, 176, 48]), css([226, 84, 96]), css([84, 148, 232]), css([168, 104, 216])];
/** The lit window of an agent at work: the green of the app's working mark (--color-working). */
export const WORKING_GLOW: RGB = [84, 184, 112];
/** The window of an agent stopped on a fault: a dim red glow, the app's fault mark (--color-fault). */
export const STOPPED_GLOW: RGB = [208, 72, 64];
/** The legend's marks: a lit and a dark window, the window of one stopped, and a building nobody works in. */
/** What a standing person's shadow multiplies the floor by, each 0-1. */
export const SHADOW: RGB = [209 / 255, 204 / 255, 214 / 255];
/** Behind a person in the look editor. */
export const LOOK_BACK = css([241, 237, 226]);
/** The dust a building going up raises: the pavement's, lit. */
export const DUST = css([230, 226, 218]);
export const SWATCH = { lit: css(WORKING_GLOW), dark: css([76, 88, 106]), stopped: css(STOPPED_GLOW), empty: css([168, 168, 168]) };
/** A sign's dark board and the name on it: a building's, a group's in its room (groupSigns.ts). */
export const SIGN: Record<'board' | 'ink', RGB> = { board: [58, 62, 72], ink: [244, 239, 226] };
export const SIGN_INK = css(SIGN.ink);
/** A sign's plate, drawn over the building's own where the city is shown too small for a name to fit that one. */
export const SIGN_PLATE = css(SIGN.board);
/** The HQ's screen (street.ts builds it), and on it the count's disc while nothing waits. */
export const SCREEN_DARK: RGB = [34, 38, 50];
export const SCREEN_PLATE = css(SCREEN_DARK);
export const SCREEN_IDLE = css([90, 96, 110]);
/** The dark back of a building's doorway, seen past its open door (doorway.ts). */
export const THROUGH: RGB = [58, 50, 46];
/** What evening multiplies a colour by, each 0-1: outdoors, and outdoors seen from a room, darker against its lights. What gives its own
 *  light keeps its colour; a room itself is nightLight.ts's. */
export const EVENING_OUT: RGB = [0.56, 0.6, 0.82];
export const EVENING_YARD: RGB = [0.34, 0.38, 0.6];
/** The sky through a window, at its bottom and its top: by day, and in the evening. */
export const SKY_DAY: [RGB, RGB] = [
  [200, 228, 246],
  [128, 184, 232],
];
export const SKY_EVENING: [RGB, RGB] = [
  [120, 98, 150],
  [36, 46, 92],
];
/** The lawn an office or the city stands on, round its picture, as evening `evening` (0-1, daylight.ts) under `dusk` shows it. */
export const lawnAt = (evening: number, dusk: RGB) =>
  css(([118, 176, 96] as RGB).map((v, i) => Math.round(v * (1 + (dusk[i] - 1) * evening))) as RGB);
/** How much of a wall shows where it hides the founder or a person reaching into the front wall. */
export const SEE_THROUGH = 0.4;

export const KIND_COLOUR: Record<Kind, RGB> = {
  floor: [226, 176, 124],
  slab: [120, 84, 62],
  wall: [236, 218, 196],
  side: [220, 198, 174],
  glass: [172, 214, 240],
  frame: [74, 80, 98],
  sill: [220, 196, 170],
  door: [176, 116, 70],
  baseboard: [200, 160, 120],
  paper: [248, 246, 238],
  road: [70, 72, 80],
  walk: [196, 200, 206],
  grass: [104, 168, 84],
  lane: [236, 236, 228],
  lit: WORKING_GLOW,
  win: [76, 88, 106],
  trunk: [120, 84, 56],
  leaf: [84, 150, 70],
  thing: [200, 200, 200],
  rug: [240, 228, 206],
};
/** The cut along a wall's top: the top face of the walls takes it, so no thin box sits on the wall to show a sliver of its side. */
export const WALL_TOP: RGB = [96, 70, 58];
/** A bit of the office on the page, by day as by night: its floor, which furniture's colours stand out on, its wall and the wall's cut. */
export const ROOM_CSS = { floor: css(KIND_COLOUR.floor), wall: css(KIND_COLOUR.wall), edge: css(WALL_TOP) };
/** Surfaces drawn at their own colour whatever the sun does: walls and what is set in them. */
export const LIT_KINDS: Kind[] = ['wall', 'side', 'glass', 'frame', 'door', 'lit'];

/** The card a moving workspace shows (MoveCard.tsx, OfficeMove.tsx): dark in light and dark, its name and its quieter lines, its edge and bar track. */
export const MOVE_CARD = css([21, 21, 28]);
export const MOVE_INK = css([244, 242, 238]);
export const MOVE_QUIET = css([169, 166, 176]);
// eslint-disable-next-line no-restricted-syntax -- drawn art keeps its own colours in light and dark, not the theme's roles
export const MOVE_EDGE = 'rgb(255 255 255 / 0.14)';
// eslint-disable-next-line no-restricted-syntax -- drawn art keeps its own colours in light and dark, not the theme's roles
export const MOVE_TRACK = 'rgb(255 255 255 / 0.2)';
