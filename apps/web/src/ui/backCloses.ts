// The open modals, top last: Back closes the top one (a modal with steps goes back a step instead) before it moves (layout/nav.ts).
import { useEffect, useLayoutEffect, useRef } from 'react';

type Layer = { onBack: () => void };
const stack: Layer[] = [];

export const modalOpen = () => stack.length > 0;

/** The top modal's Back; whether there was one. */
export function closeTop() {
  const top = stack[stack.length - 1];
  top?.onBack();
  return !!top;
}

/** While `open`, Back calls `onBack`: it closes the modal, or goes back a step. */
export function useBackCloses(open: boolean, onBack: () => void) {
  const back = useRef(onBack);
  useLayoutEffect(() => {
    back.current = onBack;
  });
  useEffect(() => {
    if (!open) return;
    const layer: Layer = { onBack: () => back.current() };
    stack.push(layer);
    return () => void stack.splice(stack.indexOf(layer), 1);
  }, [open]);
}
