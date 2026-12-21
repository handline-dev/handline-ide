// Settings: over the whole app so the founder can focus on it, its sections in a menu by scope on the left (SettingsMenu); Back to app at
// the menu's top, or Escape, leaves. A town window shows the same sections as a tab (SettingsWindow).
import { AnimatePresence, motion } from 'framer-motion';
import { SettingsFrame } from '#src/settings/SettingsFrame.tsx';
import { LeavesWhole } from '#src/ui/Grow.tsx';
import { LayerDragStrip, useLayer } from '#src/ui/layers.tsx';
import { closeSettings, useSettingsOpen, useSettingsOpening, type SettingsTarget } from '#src/settings/open.ts';

export function Settings() {
  const open = useSettingsOpen();
  const { to, n, first } = useSettingsOpening();
  return (
    <AnimatePresence>
      {open && (
        <motion.div
          key="settings"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.12 }}
          className="fixed inset-x-0 top-0 bottom-7 z-40 flex bg-bg"
        >
          <LeavesWhole>
            <Frame key={first} to={to} opening={n} />
          </LeavesWhole>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function Frame({ to, opening }: { to: SettingsTarget; opening: number }) {
  useLayer({ close: closeSettings, cover: 'drag' });
  return (
    <div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
      {/* Over the menu, not above it: its grey runs up to the window's top edge. */}
      <LayerDragStrip className="absolute left-0 top-0 w-56" />
      <SettingsFrame to={to} opening={opening} />
    </div>
  );
}
