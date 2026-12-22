// Each tool's name and its one colour on Usage: its line, its bars, its mark beside them.
import type { ToolOutlook } from '#src/usage/toolOutlook.ts';

type ToolLook = { name: string; color: string; fill: string; atTurns?: boolean };

const LOOK: Record<string, ToolLook> = {
  claude: { name: 'Claude', color: 'var(--accent)', fill: 'bg-accent' },
  // Its week is read only when one of its agents takes a turn.
  codex: { name: 'Codex', color: 'var(--success)', fill: 'bg-success', atTurns: true },
};

export const lookOf = (vendor: string): ToolLook => LOOK[vendor] ?? { name: vendor, color: 'var(--muted)', fill: 'bg-accent' };

/** Whether Usage reads this tool's week; the head and the graph name no other. */
export const isMetered = (vendor: string): boolean => vendor in LOOK;

/** A tool as the head and the graph draw it; `outlook` is null before the daemon knows it. */
/** `readAt`: when its line was last read, said only while now is past it by more than a reading is trusted (a tool read at its turns). */
export type ToolView = { vendor: string; outlook: ToolOutlook | null; readAt?: string };
