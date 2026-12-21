import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { lookOf } from '#src/usage/tools.ts';

/** A tool's mark in the colour its line has. */
export function ToolMark({ vendor, size = 14 }: { vendor: string; size?: number }) {
  return (
    <span className="inline-flex shrink-0" style={{ color: lookOf(vendor).color }}>
      <ToolLogo tool={vendor} size={size} />
    </span>
  );
}

/** Over one tool's accounts in a list that has several. */
export function ToolHeading({ vendor }: { vendor: string }) {
  return (
    <h3 className="flex h-10 items-end gap-1.5 pb-2 text-xs font-medium text-muted">
      <ToolMark vendor={vendor} />
      {lookOf(vendor).name}
    </h3>
  );
}
