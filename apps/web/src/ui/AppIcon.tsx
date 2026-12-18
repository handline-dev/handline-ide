// An app's icon as the Mac that runs the agents has it (screen.icon), at the text's size; a plain square while it loads or when none.
import { useAppIcon } from '@handline/app-data';
import { AppWindow } from 'lucide-react';

export function AppIcon({ bundle, size = 16 }: { bundle: string; size?: number }) {
  const src = useAppIcon(bundle);
  if (!src) return <AppWindow size={size} className="shrink-0 text-muted" aria-hidden />;
  return <img src={src} alt="" width={size} height={size} className="shrink-0" />;
}
