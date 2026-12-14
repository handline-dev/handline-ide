// A click on the founder, standing still in the city or an office, opens the look editor on its own look (look.ts), kept on the board.
// Over the picture as a page element at the founder's box, as the office's other targets are (Targets.tsx).
import { useEffectEvent, useLayoutEffect, useRef } from 'react';
import { founderBox, useFounder, type Founder, type Ground } from '#src/town/founder.tsx';
import { useLook, useSetLook } from '#src/town/look.ts';
import { editLook } from '#src/town/LookEditor.tsx';

/** The founder's own target on a picture drawn `scale` times its pixels: shown only while it stands still out of its chair. Placed on
 *  the ground `ground` gives now, as the founder or (`follow`) that ground moves, outside React renders. */
export function MyLook({
  founder,
  ground,
  follow,
  scale,
}: {
  founder: Founder;
  ground: () => Ground | null;
  follow?: (l: () => void) => () => void;
  scale: number;
}) {
  const standing = useFounder(founder, (me) => !!me && !me.moving && !me.seated);
  const look = useLook();
  const save = useSetLook();
  const editMine = () => void editLook({ title: 'Your look', look, founder: true, save });
  const ref = useRef<HTMLButtonElement>(null);
  const put = useEffectEvent(() => {
    const [el, g, me] = [ref.current, ground(), founder.get()];
    if (!el) return;
    const b = g && me && !me.moving && !me.seated ? founderBox(g, me.at) : { x: 0, y: 0, w: 0, h: 0 };
    const [left, top, width, height] = [b.x, b.y, b.w, b.h].map((n) => `${Math.round(n * scale)}px`);
    Object.assign(el.style, { left, top, width, height });
  });
  useLayoutEffect(() => {
    put();
    const offs = [founder.subscribe(put), ...(follow ? [follow(put)] : [])];
    return () => offs.forEach((off) => off());
  }, [founder, follow, standing, scale]);
  if (!standing) return null;
  return (
    <button
      ref={ref}
      type="button"
      aria-label="You"
      title="You"
      onClick={editMine}
      className="pointer-events-auto absolute cursor-pointer rounded-sm outline-accent hover:outline focus-visible:outline"
    />
  );
}
