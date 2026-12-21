import { useEffect, useRef } from 'react';
import type { ModalOptions } from '#src/ui/modal.tsx';

/** A modal's call: while it runs, Esc, the backdrop and Back leave the modal open, so the answer it waits for still shows in it. */
export function guarded<A extends unknown[]>(run?: (...a: A) => Promise<unknown>) {
  let running = false;
  const call =
    run &&
    (async (...a: A) => {
      running = true;
      try {
        return await run(...a);
      } finally {
        running = false;
      }
    });
  const options: ModalOptions = { canClose: () => !running };
  return { run: call, options };
}

/** A modal that says itself what a dismissal (Esc, the backdrop, Back) does: `hold` gives it the answer, false to stay open. */
export function answered() {
  let answer = () => true;
  const options: ModalOptions = { canClose: () => answer() };
  return { hold: (f: () => boolean) => void (answer = f), options };
}

/** A text box whose whole text is selected each time it is shown, so typing replaces it; a later focus keeps what was typed. */
export function useSelectWhen<T extends HTMLInputElement | HTMLTextAreaElement>(shown: boolean) {
  const box = useRef<T>(null);
  useEffect(() => {
    if (shown) box.current?.select();
  }, [shown]);
  return box;
}
