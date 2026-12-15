import { useState, type KeyboardEvent } from 'react';

const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

/** Space or Enter plays or pauses the film from the keyboard, as a click does. */
function toggle(e: KeyboardEvent<HTMLVideoElement>) {
  if (e.key !== ' ' && e.key !== 'Enter') return;
  e.preventDefault();
  const v = e.currentTarget;
  void (v.paused ? v.play() : v.pause());
}

/** The Town's film, playing by itself on a loop. A click pauses it; while it does not play (paused, or the browser or a wish for less
 *  motion keeps it still) the browser's own controls show. */
export function Film() {
  const [playing, setPlaying] = useState(false);
  return (
    <figure className="film">
      <video
        src="/town.mp4"
        poster="/town-poster.jpg"
        aria-label="One office at work: you ask the lead for Apple Pay at checkout, it splits the work between its teams, the tester asks before a $1 test charge, you allow it, and the lead reports it ready for your review"
        autoPlay={!still}
        controls={!playing}
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
        onClick={playing ? (e) => e.currentTarget.pause() : undefined}
        tabIndex={0}
        onKeyDown={toggle}
        muted
        loop
        playsInline
      />
      <figcaption>Ask once. Your team splits the work and asks before anything risky.</figcaption>
    </figure>
  );
}
