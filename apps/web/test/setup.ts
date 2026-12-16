import { givePort } from '@handline/app-data/port';

// Tells React this is a test environment, so act() flushes updates without a warning.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// The page's port without the page (src/port.ts would load the toasts and more before a test could stand in for them).
givePort({
  kept: { read: (_, fallback) => fallback, write: () => {} },
  files: { put: async () => {}, get: async () => undefined, drop: async () => {}, keys: async () => [] },
  picture: () => ({ url: '', free: () => {} }),
  openUrl: () => {},
  onLeave: () => () => {},
  onFront: () => () => {},
  offerUndo: () => () => {},
});
