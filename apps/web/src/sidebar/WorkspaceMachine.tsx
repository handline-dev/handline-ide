// A workspace heading's machine when the cluster has two or more: its short name, or Off or offline before it in the warning colour,
// so a cut name keeps the state. It takes only the room the title leaves.
import { useRead } from '@handline/app-data';
import { Laptop, TriangleAlert } from 'lucide-react';
import { PlaceWord } from '#src/connection/PlaceWord.tsx';

export function WorkspaceMachine({ machine }: { machine: string }) {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const n = nodes.find((x) => x.id === machine);
  if (nodes.length < 2 || !n) return null;
  const short = n.name.split('.')[0] || n.name;
  const down = !n.online ? 'offline' : !n.on ? 'Off' : null;
  return (
    <PlaceWord
      icon={down ? TriangleAlert : Laptop}
      name={down ? `${down} · ${short}` : short}
      warn={!!down}
      className="flex-1 basis-0 justify-end"
      iconClass="hidden @[12rem]:block"
    />
  );
}
