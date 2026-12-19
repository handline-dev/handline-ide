import { Dialog } from '@base-ui/react/dialog';

/** The dim behind every dialog: black at a fixed alpha, so it darkens in both themes. */
export function Scrim() {
  return (
    <Dialog.Backdrop className="fixed inset-0 z-50 bg-scrim transition-opacity duration-150 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0" />
  );
}
