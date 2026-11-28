// A team office's floor plan on its stand (plan.ts): a click walks the founder to it and opens the office's layout over it, Compact or
// Roomy, kept per office in this browser; the office is laid out again at once around the founder.
import { usePersisted } from '#src/persist/kv.ts';
import type { Founder } from '#src/town/founder.tsx';
import type { Box } from '#src/town/people.ts';
import type { Density } from '#src/town/plan.ts';
import { Popover } from '#src/ui/Popover.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';

const DENSITIES = ['compact', 'roomy'] as const;
const WORD: Record<Density, string> = { compact: 'Compact', roomy: 'Roomy' };

/** An office's layout, kept per office. */
export const useDensity = (team: string) =>
  usePersisted<Density>(`town/density/${team}`, 'roomy', (d) => (DENSITIES.includes(d) ? d : 'roomy'));

export function PlanBoard({
  board,
  scale,
  founder,
  density,
  onDensity,
}: {
  board: Box & { name: [number, number]; at: [number, number] };
  scale: number;
  founder: Founder;
  density: Density;
  onDensity: (d: Density) => void;
}) {
  return (
    <Popover
      side="top"
      align="center"
      trigger={
        <button
          type="button"
          title="Layout"
          style={{ left: (board.x - 1) * scale, top: (board.y - 1) * scale, width: (board.w + 2) * scale, height: (board.h + 2) * scale }}
          className="pointer-events-auto absolute cursor-pointer rounded-sm outline-accent hover:outline focus-visible:outline"
          onClick={() => founder.go(board.at, () => founder.turn('up'))}
        />
      }
    >
      <Segmented label="Layout" value={density} options={DENSITIES} word={(d) => WORD[d]} onChange={onDensity} />
    </Popover>
  );
}
