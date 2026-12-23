// On the week graph, what a tool's account leaves unused at its reset: an outlined box on the tool's line, its money beside it where there is room.
import { usd } from '@handline/app-core/shared';
import { placeWords } from '#src/usage/plotWords.ts';
import { lookOf } from '#src/usage/tools.ts';
import { useWidth } from '#src/usage/useWidth.ts';

/** `at` is how far across the graph, 0 to 1; `top` and `height` are in points of it. */
export type Unused = { vendor: string; at: number; top: number; height: number; usd: number; hover: string };

/** The graph's height (h-60) in pixels. */
const HEIGHT = 240;

/** `now` is how far across the now line stands, 0 to 1. */
export function UnusedMarks({ marks, now }: { marks: Unused[]; now: number }) {
  const [box, width] = useWidth();
  const down = (points: number) => ((100 - points) / 100) * HEIGHT;
  const words = placeWords({
    marks: marks.map((m) => ({ x: m.at * width, top: down(m.top), bottom: down(m.top - m.height), text: wordsOf(m) })),
    now: now * width,
    width,
    height: HEIGHT,
  });
  return (
    <div ref={box} className="pointer-events-none absolute inset-0">
      {marks.map((m, i) => {
        const { color } = lookOf(m.vendor);
        const place = words[i];
        return (
          <span key={m.hover}>
            <span
              title={m.hover}
              className="pointer-events-auto absolute w-1.5 -translate-x-1/2 border bg-bg"
              style={{ left: `${m.at * 100}%`, bottom: `${m.top - m.height}%`, height: `${m.height}%`, borderColor: color }}
            />
            {place && (
              <span
                title={m.hover}
                className="pointer-events-auto absolute bg-bg text-xs whitespace-nowrap tabular-nums"
                style={{ ...place, color }}
              >
                {wordsOf(m)}
              </span>
            )}
          </span>
        );
      })}
    </div>
  );
}

const wordsOf = (m: Unused) => `${usd(m.usd)} unused`;
