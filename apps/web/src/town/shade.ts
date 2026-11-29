// A drawn picture of a room (live.ts draws it): top-down RGBA plus, per pixel, the object id and depth that people.ts places the people
// by.
export type Picture = { w: number; h: number; rgba: Uint8ClampedArray<ArrayBuffer>; id: Int32Array; depth: Float32Array };

/** The kinds of surface that lie flat and take no line. */
export const FLAT_KINDS: ReadonlySet<string> = new Set(['floor', 'baseboard', 'rug', 'road', 'walk', 'grass', 'lane']);
