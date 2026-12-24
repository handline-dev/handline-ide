/** Metro's own imports: a picture is its asset's number, and `require.context` a folder of them. */
declare module '*.png' {
  const asset: number;
  export default asset;
}
interface NodeRequire {
  context(folder: string, deep: boolean, names: RegExp): { (name: string): number; keys(): string[] };
}
declare module '*.html' {
  const asset: number;
  export default asset;
}
