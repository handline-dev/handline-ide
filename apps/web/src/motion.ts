/** The app's motion: one spring for panels that open, close or move. */
export const spring = { type: 'spring', stiffness: 420, damping: 38, mass: 0.8 } as const;
/** A line that comes in only fades: no spring, which would make an opacity change linger. */
export const fade = { duration: 0.15 } as const;
export const instant = { duration: 0 } as const;
