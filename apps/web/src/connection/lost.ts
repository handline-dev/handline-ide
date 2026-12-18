// A daemon that cannot be reached: what it shows is old, and its answers are off.
import { useSelected } from '@handline/app-react';

/** Whether the daemon the subtree reads is lost (Store.lost): an answer pressed now would go out whenever the connection is back. */
export const useLost = () => useSelected((s) => s.lost);
