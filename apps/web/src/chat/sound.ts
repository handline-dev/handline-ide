// The one sound playing in the app, so starting another (or Listen) pauses it.
let playing: HTMLAudioElement | null = null;

/** Pauses what plays now unless it is `next`, and makes `next` the one playing. */
export function takeSound(next: HTMLAudioElement | null) {
  if (playing && playing !== next) playing.pause();
  playing = next;
}

/** Forgets `a` when it is the one playing (it left the screen). */
export const dropSound = (a: HTMLAudioElement | null) => void (playing === a && (playing = null));
