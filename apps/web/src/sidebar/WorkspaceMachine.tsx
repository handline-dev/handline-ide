// A workspace heading's machine when it is Off or offline (in a cluster of two or more), the state before its short name in the
// warning colour, so a cut name keeps the state. It takes only the room the title leaves.
import { useRead } from '@handline/app-data';
import { TriangleAlert } from 'lucide-react';
import { PlaceWord } from '#src/connection/PlaceWord.tsx';

export function WorkspaceMachine({ machine }: { machine: string }) {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const n = nodes.find((x) => x.id === machine);
  const down = !n ? null : !n.online ? 'offline' : !n.on ? 'Off' : null;
  if (nodes.length < 2 || !n) return null;
  // Only a machine that cannot run the workspace now is worth a word on its heading.
  if (!down) return null;
  const short = n.name.split('.')[0] || n.name;
  return (
    <PlaceWord
      icon={TriangleAlert}
      name={`${down} · ${short}`}
      warn
      className="flex-1 basis-0 justify-end"
      iconClass="hidden @[12rem]:block"
    />
  );
}
