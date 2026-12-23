// Settings > Data: a copy count as a tinted pill, and the colour of the note beside it.
import { copiesWord, type Tone } from '#src/settings/data/dataStatus.ts';

const TONE: Record<Tone, string> = {
  red: 'bg-danger/15 text-danger',
  amber: 'bg-warning/15 text-warning',
  green: 'bg-success/15 text-success',
};
export const NOTE: Record<Tone, string> = { red: 'text-danger', amber: 'text-warning', green: 'text-muted' };

export function Pill({ tone, copies }: { tone: Tone; copies: number }) {
  return <span className={`shrink-0 rounded-full px-2 text-xs leading-5 ${TONE[tone]}`}>{copiesWord(copies)}</span>;
}
