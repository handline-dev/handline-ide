// A workspace's mark: the first letter of its name on a colour of its own, the same in the sidebar, its tab and its page.
import { useRead } from '@handline/app-data';

const TINTS = ['bg-series-1', 'bg-series-2', 'bg-series-3', 'bg-series-4', 'bg-series-5', 'bg-series-6'] as const;

/** The colour follows the key's number, so a rename keeps it and workspaces made one after another differ. */
export const tintOf = (key: string) => {
  const n = Number(/\d+$/.exec(key)?.[0] ?? [...key].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7));
  return TINTS[n % TINTS.length];
};

const SIZES = { 16: 'size-4 rounded-sm text-xs', 32: 'size-8 rounded-lg text-lg' } as const;

export function WorkspaceMark({ ws, name, size = 16 }: { ws: string; name?: string; size?: keyof typeof SIZES }) {
  const listed = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === ws)?.name;
  const letter = (name ?? listed ?? '').slice(0, 1).toUpperCase();
  return (
    <span
      aria-hidden
      className={`${SIZES[size]} ${tintOf(ws)} inline-flex shrink-0 items-center justify-center leading-none font-semibold text-bg`}
    >
      {letter}
    </span>
  );
}
