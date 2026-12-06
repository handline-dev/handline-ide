// A workspace's mark: its kept icon, or the first letter of its name, on its colour; the same in the sidebar, its tab and its page.
import { TINTS, useLook } from '#src/workspace/IconPicker.tsx';

const SIZES = {
  16: { box: 'size-4 rounded-sm text-xs', icon: 11 },
  32: { box: 'size-8 rounded-lg text-lg', icon: 20 },
} as const;

export function WorkspaceMark({ ws, name, size = 16 }: { ws: string; name?: string; size?: keyof typeof SIZES }) {
  const look = useLook(ws);
  const { box, icon } = SIZES[size];
  const Icon = look.icon;
  if (look.image) return <img aria-hidden src={look.image} alt="" className={`${box} inline-block shrink-0 object-cover`} />;
  return (
    <span
      aria-hidden
      className={`${box} ${TINTS[look.tint]} inline-flex shrink-0 items-center justify-center leading-none font-semibold text-bg`}
    >
      {Icon ? <Icon size={icon} strokeWidth={2.25} /> : (name ?? look.name).slice(0, 1).toUpperCase()}
    </span>
  );
}
