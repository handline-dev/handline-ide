export class Missing extends Error {}
export class Leak extends Error {}

export function isMissing(error) {
  return error instanceof Missing && !(error instanceof Leak);
}
