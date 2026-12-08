// A workspace heading's machine when it is Off or offline (in a cluster of two or more), the state before its short name in the
// warning colour, so a cut name keeps the state. It takes only the room the title leaves. A machine running full while another has
// room (the Move offer) shows a Move mark instead, which opens the workspace's Move window.
import { useRead } from '@handline/app-data';
import { ArrowRight, TriangleAlert } from 'lucide-react';
import { PlaceWord } from '#src/connection/PlaceWord.tsx';
import { useOpenMove } from '#src/workspace/MoveTo.tsx';

export function WorkspaceMachine({ ws, machine }: { ws: string; machine: string }) {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const open = useOpenMove(ws);
  const n = nodes.find((x) => x.id === machine);
  const down = !n ? null : !n.online ? 'offline' : !n.on ? 'Off' : null;
  if (nodes.length < 2 || !n) return null;
  if (!down && n.move_offer && open) {
    const press = (e: React.MouseEvent) => {
      e.stopPropagation();
      open();
    };
    return (
      <span className="flex min-w-0 flex-1 basis-0 justify-end">
        <button
          type="button"
          onClick={press}
          title={`${n.name} at its CPU limit`}
          className="flex min-w-0 items-center gap-1 rounded px-1 text-xs text-accent outline-none hover:bg-hover/30 focus-visible:ring-2 focus-visible:ring-accent"
        >
          <ArrowRight size={12} className="shrink-0" />
          <span className="truncate">Move</span>
        </button>
      </span>
    );
  }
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
