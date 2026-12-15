import { useState } from 'react';

const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

/** The Town's film, playing by itself on a loop. A click pauses it; while it does not play (paused, or the browser or a wish for less
 *  motion keeps it still) the browser's own controls show. */
export function Film() {
  const [playing, setPlaying] = useState(false);
  return (
    <figure className="film">
      <video
        src="/town.mp4"
        poster="/town-poster.jpg"
        aria-label="A town where each building is a workspace, then one office: four agents work at their desks and three stand in line at the door, waiting for you"
        autoPlay={!still}
        controls={!playing}
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
        onClick={playing ? (e) => e.currentTarget.pause() : undefined}
        muted
        loop
        playsInline
      />
      <figcaption>Working at their desks. Waiting for you at your door.</figcaption>
    </figure>
  );
}
