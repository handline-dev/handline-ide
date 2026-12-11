// What a browser's or a simulator's bar names but does not press: the simulator and the device it runs on, muted at the bar's right end.
import { Laptop, Smartphone } from 'lucide-react';
import type { Machine } from '#src/tools/webMachine.ts';

const ICON = { device: Laptop, sim: Smartphone };
const NAME_FROM = { any: '', sm: 'hidden @sm:inline', xl: 'hidden @xl:inline' };

export const machineWord = (m: Machine) => (m.clusterName ? `${m.name} · ${m.clusterName}` : m.name);

/** `from`: the bar's width its names show from; a narrower bar has the icon alone. */
export function BarNames({ names, icon, from }: { names: string[]; icon: keyof typeof ICON; from: keyof typeof NAME_FROM }) {
  const text = names.join(' · ');
  const Icon = ICON[icon];
  return (
    <span
      title={text}
      aria-label={text}
      role="img"
      className={`flex items-center gap-1.5 text-sm text-muted ${from === 'any' ? 'ml-auto min-w-0 px-2' : 'ml-1 max-w-1/4 shrink-0 border-l border-border pr-2 pl-3'}`}
    >
      <Icon size={14} aria-hidden className="shrink-0" />
      <span className={`truncate ${NAME_FROM[from]}`}>{text}</span>
    </span>
  );
}
