// The office camera going over to arranging and back: the people fade out where they are, then the camera tilts down to look nearly
// straight at the floor and glides to the room's middle while the floor's squares come up; Done takes the same way back.
import { useEffect, useRef, useState } from 'react';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import { EDIT_PITCH, PITCH } from '#src/town/view.ts';

/** How long the people take to fade, then how long the camera takes to tilt, in ms. */
const FADE_MS = 150;
const TILT_MS = 500;
const ALL_MS = FADE_MS + TILT_MS;
const FRAME_MS = 1000 / 60;

/** Where the way over stands at `t` (0 looking at the people, 1 arranging): how much the people show, and how far the camera has
 *  tilted, eased in and out. */
export function tiltAt(t: number): { people: number; k: number } {
  const u = Math.min(1, Math.max(0, (t * ALL_MS - FADE_MS) / TILT_MS));
  return { people: Math.min(1, Math.max(0, 1 - (t * ALL_MS) / FADE_MS)), k: u * u * (3 - 2 * u) };
}

/** The camera's pitch `k` of the way down to arranging. */
export const pitchAt = (k: number) => PITCH + (EDIT_PITCH - PITCH) * k;

/** How far over to arranging the office is (0-1), going toward `on` a frame at a time. */
export function useTilt(on: boolean): number {
  const [t, setT] = useState(on ? 1 : 0);
  const goal = on ? 1 : 0;
  // The frame before's time: each step goes on by the time between frames, the first by one frame's.
  const last = useRef<number | null>(null);
  useEffect(() => {
    if (t === goal) {
      last.current = null;
      return;
    }
    const id = requestFrame((now: number) => {
      const by = (last.current === null ? FRAME_MS : now - last.current) / ALL_MS;
      last.current = now;
      setT((was) => (goal > was ? Math.min(goal, was + by) : Math.max(goal, was - by)));
    });
    return () => cancelFrame(id);
  }, [t, goal]);
  return t;
}
