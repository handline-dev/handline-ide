// The founder's right-click menu, standing still in the city or an office: Change look opens the look editor on its own look (look.ts),
// kept on the board, as an agent's menu does. A plain click turns it to face us and hop.
// Over the picture at the founder's box (Targets.tsx), with a mark there, sitting or walking too, that a new window keeps clear of.
import { Shirt } from 'lucide-react';
import { useEffectEvent, useLayoutEffect, useRef } from 'react';
import { founderBox, useFounder, type Founder, type Ground } from '#src/town/founder.tsx';
import { useLook, useSetLook } from '#src/town/look.ts';
import { editLook } from '#src/town/LookEditor.tsx';
import { ContextMenu, MenuItem } from '#src/ui/Menu.tsx';
import { FOUNDER_MARK } from '#src/town/openSide.ts';
import type { Box } from '#src/town/people.ts';

const NOWHERE: Box = { x: 0, y: 0, w: 0, h: 0 };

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
  const editMine = () => void editLook({ title: 'Your name and look', look, founder: true, save });
  const button = useRef<HTMLButtonElement>(null);
  const mark = useRef<HTMLSpanElement>(null);
  const put = useEffectEvent(() => {
    const [floor, me] = [ground(), founder.get()];
    const box = floor && me ? founderBox(floor, me.at) : NOWHERE;
    const [left, top, width, height] = [box.x, box.y, box.w, box.h].map((px) => `${Math.round(px * scale)}px`);
    for (const element of [mark.current, button.current]) if (element) Object.assign(element.style, { left, top, width, height });
  });
  useLayoutEffect(() => {
    put();
    const offs = [founder.subscribe(put), ...(follow ? [follow(put)] : [])];
    return () => offs.forEach((off) => off());
  }, [founder, follow, standing, scale]);
  const items = (
    <MenuItem icon={<Shirt size={14} />} onClick={editMine}>
      Change look…
    </MenuItem>
  );
  return (
    <>
      <span ref={mark} {...{ [FOUNDER_MARK]: '' }} aria-hidden className="pointer-events-none absolute" />
      {standing && (
        <ContextMenu items={items}>
          <button
            ref={button}
            type="button"
            aria-label="You"
            title="You"
            onClick={founder.hop}
            className="pointer-events-auto absolute cursor-pointer rounded-sm outline-accent hover:outline focus-visible:outline"
          />
        </ContextMenu>
      )}
    </>
  );
}
