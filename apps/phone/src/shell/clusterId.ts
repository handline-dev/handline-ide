import { createContext, useContext } from 'react';

/** The cluster the board shows: the screens under it read the phone's connection to this one. */
export const ClusterId = createContext('');

export const useClusterId = () => useContext(ClusterId);
