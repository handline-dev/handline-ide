// A process's command (load.get, clipped to 120 characters) in the few words a row has room for, and the kind of work it is.

type Proc = { agent: string | null; command: string; cpu_pct: number; rss_bytes: number; running: boolean };

const base = (word: string) => word.slice(word.lastIndexOf('/') + 1) || word;

/** The program's path and the words after it. A Mac app's path holds spaces, so its program is named by its bundle. */
function split(command: string): { path: string; name: string; args: string[] } {
  const app = /^(\/(?:(?! [-/]).)*\/([^/]+)\.app\/Contents\/MacOS)\/(.*)$/.exec(command);
  if (app) {
    const [, dir = '', name = '', rest = ''] = app;
    // A clipped command ends inside the program's own name.
    const args = name.startsWith(rest.trim()) ? '' : rest.startsWith(name) ? rest.slice(name.length) : (/ .*/.exec(rest)?.[0] ?? '');
    return { path: dir, name, args: args.split(' ').filter(Boolean) };
  }
  const [path = '', ...args] = command.replace('/Application Support/', '/Application_Support/').split(' ').filter(Boolean);
  return { path, name: base(path).replace(/^-/, ''), args };
}

/** The program's file name and its first words, up to its first flag: `go test daemon`, `node vite build`, `zsh`. */
export function commandName(command: string): string {
  const { name, args } = split(command);
  const flag = args.findIndex((a) => a.startsWith('-'));
  return [name, ...args.slice(0, flag < 0 ? 2 : Math.min(flag, 2)).map(base)].join(' ');
}

export type WorkKind = 'Tests' | 'Build' | 'Git' | 'Browser' | 'Simulator';

/** Programs that only start the one named after them. */
const WRAPPER = /^(node|deno|python[\d.]*|bash|sh|zsh|npx|xcrun|env|time|nice|caffeinate|exec|\w+=.*)$/i;
/** Programs whose next word says what they do. */
const RUNNER = /^(go|cargo|swift|pnpm|npm|yarn|bun|turbo|make|xcodebuild)$/;
/** Flags whose value is the next word, which says nothing of the work. */
const VALUED = /^(-C|-F|--dir|--filter|--prefix|--import)$/;
/** A runner's task that names packages, not programs. */
const PACKAGES = /^(install|uninstall|i|add|get|remove|rm|update)$/;
const PROGRAM: [RegExp, WorkKind][] = [
  [/^(vitest|jest|mocha|pytest|playwright|xctest)$|\.test$/, 'Tests'],
  [
    /^(vite|tsc|tsgo|esbuild|rollup|webpack|compile|link|asm|cgo|clang(\+\+)?|ld|swiftc|swift-frontend|swift-build|rustc|xcodebuild)$/,
    'Build',
  ],
  [/^git(-.+)?$/, 'Git'],
  [/^(Google Chrome|Chromium|Safari|firefox|chrome-headless-shell|com\.apple\.WebKit)/i, 'Browser'],
  [/^(Simulator|simctl|launchd_sim|qemu-system-.+)$/, 'Simulator'],
];
const TASK: [RegExp, WorkKind][] = [
  [/^test(:.+)?$/, 'Tests'],
  [/^(build|vet|check)(:.+)?$/, 'Build'],
];
const kindIn = (table: [RegExp, WorkKind][], word: string) => table.find(([re]) => re.test(word))?.[1] ?? null;

/** What a command is at work on, or null for anything outside the five kinds. It reads the program and its first words only: a file that
 *  has "test" in its path is not Tests. */
export function workKind(command: string): WorkKind | null {
  const { path, name, args } = split(command);
  if (path.includes('/CoreSimulator/')) return 'Simulator';
  // A program that renames itself puts its name in brackets: `node (vitest 1)`.
  const words = [
    name,
    ...args.filter((a, i) => !a.startsWith('-') && !VALUED.test(args[i - 1] ?? '')).map((a) => a.replace(/^\(|\)$/g, '')),
  ];
  while (words.length > 1 && WRAPPER.test(base(words[0] ?? ''))) words.shift();
  const program = base(words[0] ?? '').replace(/\.[cm]?js$/, '');
  if (name === 'node' && args.includes('--test')) return 'Tests';
  if (RUNNER.test(program) && !PACKAGES.test(words[1] ?? ''))
    for (const word of words.slice(1, 4)) {
      const kind = kindIn(TASK, word) ?? kindIn(PROGRAM, base(word));
      if (kind) return kind;
    }
  return kindIn(PROGRAM, program);
}

/** An agent's processes that run now, the heaviest first. Its `top` in load.get mixes in ended ones, which are mostly the heaviest. */
export const runningOf = <P extends Proc>(processes: readonly P[], agent: string): P[] =>
  processes.filter((p) => p.running && p.agent === agent).sort((a, b) => b.cpu_pct - a.cpu_pct || b.rss_bytes - a.rss_bytes);

/** What is heavy under an agent: the kind of its heaviest running process that has one. */
export function heaviestWork(processes: readonly Proc[], agent: string): WorkKind | null {
  for (const p of runningOf(processes, agent)) {
    const kind = workKind(p.command);
    if (kind) return kind;
  }
  return null;
}

/** The three readings of load.get's processes a screen uses, as one name for the shared export. */
export const processView = { commandName, heaviestWork, runningOf };
