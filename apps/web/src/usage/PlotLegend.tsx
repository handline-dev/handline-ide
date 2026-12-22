// Under the week graph: what each mark on it is, in words, so nothing needs a hover.
import { ToolMark } from '#src/usage/ToolMark.tsx';
import { lookOf } from '#src/usage/tools.ts';

const SWATCH = 'h-2 w-5 shrink-0 overflow-visible';

export function PlotLegend({ tools }: { tools: string[] }) {
  // What both tools' lines share is drawn in neither's colour.
  const shared = tools.length === 1 ? lookOf(tools[0]).color : 'var(--muted)';
  return (
    <div className="mt-1 flex flex-wrap gap-x-5 gap-y-1 pl-10 text-xs text-muted">
      {tools.map((vendor) => (
        <span key={vendor} className="flex items-center gap-1.5">
          <ToolSwatch vendor={vendor} />
          <ToolMark vendor={vendor} size={11} />
          {lookOf(vendor).name}
        </span>
      ))}
      {tools.some((vendor) => lookOf(vendor).atTurns) && (
        <span className="flex items-center gap-1.5">
          <svg className={SWATCH} viewBox="0 0 20 8" aria-hidden>
            <line x1={0} x2={20} y1={4} y2={4} stroke="var(--muted)" strokeWidth={2} />
          </svg>
          Not read
        </span>
      )}
      <span className="flex items-center gap-1.5">
        <svg className={SWATCH} viewBox="0 0 20 8" aria-hidden>
          <line x1={0} x2={20} y1={4} y2={4} stroke={shared} strokeWidth={2} strokeDasharray="5 4" />
        </svg>
        At this rate
      </span>
      <span className="flex items-center gap-1.5">
        <span className="h-2.5 w-1.5 border" style={{ borderColor: shared }} aria-hidden />
        Unused at a reset
      </span>
      <span className="flex items-center gap-1.5">
        <svg className="h-3 w-2 shrink-0" viewBox="0 0 2 12" aria-hidden>
          <line x1={1} x2={1} y1={0} y2={12} stroke="var(--muted)" strokeDasharray="1 3" />
        </svg>
        Reset
      </span>
    </div>
  );
}

/** The tool's line as the graph draws it: smooth, or a step at its reading. */
function ToolSwatch({ vendor }: { vendor: string }) {
  const { color, atTurns } = lookOf(vendor);
  return (
    <svg className={SWATCH} viewBox="0 0 20 8" fill="none" stroke={color} strokeWidth={2} aria-hidden>
      <path d={atTurns ? 'M0,1H10V7H20' : 'M0,4H20'} />
    </svg>
  );
}
