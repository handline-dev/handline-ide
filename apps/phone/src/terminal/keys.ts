const specialKeys = {
  Enter: '\r',
  Escape: '\x1b',
  Tab: '\t',
  Backspace: '\x7f',
  ArrowUp: '\x1b[A',
  ArrowDown: '\x1b[B',
  ArrowRight: '\x1b[C',
  ArrowLeft: '\x1b[D',
} as const;

export type RunTerminalInput = { text: string } | { key: keyof typeof specialKeys } | { control: string };

export function terminalKey(input: RunTerminalInput): string {
  if ('text' in input) return input.text;
  if ('key' in input) return specialKeys[input.key];
  if (input.control === '?') return '\x7f';
  const key = input.control.toUpperCase();
  if (key.length !== 1 || key < '@' || key > '_') throw new RangeError('Unsupported control key');
  return String.fromCharCode(key.charCodeAt(0) - 64);
}
