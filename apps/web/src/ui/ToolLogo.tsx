// The coding tools' marks, drawn in the text color.
import { TOOL_MARKS } from '@handline/tokens';

// A tool's own colour where its mark names an account; OpenAI's mark has none but the text's.
const BRAND: Record<string, string> = { claude: 'text-claude' };

/** Nothing for a tool with no mark. `brand`: in the tool's own colour. */
export function ToolLogo({ tool, size = 16, brand }: { tool: string; size?: number; brand?: boolean }) {
  const mark = TOOL_MARKS[tool];
  if (!mark) return null;
  return (
    <svg
      role="img"
      aria-hidden
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="currentColor"
      className={`shrink-0 ${(brand && BRAND[tool]) || ''}`}
    >
      <path d={mark} />
    </svg>
  );
}
