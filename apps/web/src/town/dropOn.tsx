// Files dragged onto a person in an office: held there a moment, its chat opens, as a sidebar row springs open (springOpen.ts), so they
// can be let go in its message box; let go on the person, they are added to its chat's next message and the chat opens.
import type { Dropped } from '@handline/app-data';
import { useEffect, useEffectEvent, useState, type DragEvent } from 'react';
import { useAttachments } from '#src/chat/attachments.tsx';
import { carriesFiles, readDropped } from '#src/ui/fileDrop.tsx';
import { useSpringOpen } from '#src/ui/springOpen.ts';

/** Files let go on a person, read and waiting to be added to its next message. */
type Drop = { id: number; agent: string; dropped: Dropped[] };

let nextId = 1;

/** Spread on a person's target: `open` brings up its chat, `take` hears the files let go on it once they are read. */
export function useDropOn(open: () => void, take: (dropped: Dropped[]) => void) {
  const spring = useSpringOpen(open);
  const onDrop = (e: DragEvent) => {
    spring.props.onDrop();
    if (!carriesFiles(e)) return;
    void readDropped(e.dataTransfer).then(take);
    open();
  };
  return { ...spring.props, onDrop, 'data-takes-files': '' };
}

/** The drops on an office's people, kept by the office rather than the person, whose target can go while a folder is still read (it
 *  stands up from its desk); `takers` adds each to its agent's next message. */
export function useDrops() {
  const [drops, setDrops] = useState<Drop[]>([]);
  return {
    take: (agent: string) => (dropped: Dropped[]) => setDrops((all) => [...all, { id: nextId++, agent, dropped }]),
    takers: drops.map((d) => <TakeDrop key={d.id} drop={d} onTaken={() => setDrops((all) => all.filter((other) => other.id !== d.id))} />),
  };
}

/** Adds the drop to its agent's next message, where its chat's box shows it (attachments.tsx keeps them per agent), then is gone. */
function TakeDrop({ drop, onTaken }: { drop: Drop; onTaken: () => void }) {
  const { add } = useAttachments(drop.agent);
  const take = useEffectEvent(() => {
    add(drop.dropped);
    onTaken();
  });
  useEffect(() => take(), []);
  return null;
}
