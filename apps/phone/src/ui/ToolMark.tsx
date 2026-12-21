import Svg, { Path } from 'react-native-svg';
import { TOOL_COLORS, TOOL_MARKS } from '@handline/tokens';
import { useTheme } from '#src/ui/theme.ts';

/** The mark of the tool an account is for, in the tool's own colour; nothing for one without a mark. */
export function ToolMark({ tool, size = 18 }: { tool: string; size?: number }) {
  const theme = useTheme();
  const mark = TOOL_MARKS[tool];
  if (!mark) return null;
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" accessible={false}>
      <Path fill={TOOL_COLORS[tool] ?? theme.ink} d={mark} />
    </Svg>
  );
}
