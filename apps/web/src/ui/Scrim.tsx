import { Dialog } from '@base-ui/react/dialog';
import { useState, type ComponentProps } from 'react';
import { focusBack } from '#src/ui/windows.ts';

/** The dim behind every dialog: black at a fixed alpha, so it darkens in both themes. */
export function Scrim() {
  return (
    <Dialog.Backdrop className="fixed inset-0 z-50 bg-scrim transition-opacity duration-150 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0" />
  );
}

/** The box of every dialog: closing it gives the focus back to the window it opened from. */
export function DialogPopup(props: Omit<ComponentProps<typeof Dialog.Popup>, 'finalFocus'>) {
  // Read as it first draws, before a field in it takes the focus.
  const [back] = useState(focusBack);
  return <Dialog.Popup {...props} finalFocus={back} />;
}
