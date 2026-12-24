// A workspace heading's machine when it is Off or offline (in a cluster of two or more): the state word in the warning colour, whole;
// the machine's name is its tooltip.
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
    <span title={`${down} · ${short}`} className="flex shrink-0">
      <PlaceWord icon={TriangleAlert} name={down} warn className="shrink-0" />
    </span>
  );
}
