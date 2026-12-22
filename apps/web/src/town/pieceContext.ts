import { createContext, type ReactNode } from 'react';

/** The picked piece's items, for a menu inside the office floor's that wants them too: an agent's, whose desk is under it. */
export const PieceMenuItems = createContext<ReactNode>(null);

/** The event a canvas of the office hears when something laid over it was pressed with the right button: the client point to pick at. */
export const PICK_AT = 'office-pick-at';
