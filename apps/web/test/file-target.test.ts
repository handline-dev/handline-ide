import hljs from 'highlight.js/lib/common';
import { describe, expect, it } from 'vitest';
import { labelOf } from '#src/layout/kinds.tsx';
import { openItems } from '#src/layout/openItems.ts';
import { endingWith, isBinaryPath, isMarkdownPath, parseFileLink, placesOf, splitPath } from '#src/viewer/fileTarget.ts';
import { filesAgent } from '#src/tools/subtasks.ts';
import { hljsRanges } from '#src/viewer/hljsRanges.ts';

describe('parseFileLink', () => {
  it('takes the line, and a column after it, off the path', () => {
    expect(parseFileLink('src/a.ts:42')).toEqual({ path: 'src/a.ts', line: 42 });
    expect(parseFileLink('src/a.ts:42:7')).toEqual({ path: 'src/a.ts', line: 42 });
    expect(parseFileLink('/w/x/src/a.ts:3')).toEqual({ path: '/w/x/src/a.ts', line: 3 });
  });
  it('keeps a path with no line, or a line 0, whole', () => {
    expect(parseFileLink('src/a.ts')).toEqual({ path: 'src/a.ts' });
    expect(parseFileLink('src/a.ts:0')).toEqual({ path: 'src/a.ts:0' });
    expect(parseFileLink('src/a:b.ts')).toEqual({ path: 'src/a:b.ts' });
  });
});

describe('a path with no root', () => {
  const agents = [{ key: 'a1', workspace: 'w1' }];
  const workspaces = [
    { key: 'w1', folders: [{ path: '/w/one' }, { path: '/w/more' }] },
    { key: 'w2', folders: [{ path: '/w/two' }] },
  ];
  const at = (agent: string | null) => placesOf('a/b.png', { agent, agents, workspaces }).map((p) => `${p.agent ?? ''}:${p.path}`);
  it("may be in its agent's worktree, then its workspace's folders, or with no agent in every workspace's", () => {
    expect(at('a1')).toEqual(['a1:a/b.png', ':/w/one/a/b.png', ':/w/more/a/b.png']);
    expect(at(null)).toEqual([':/w/one/a/b.png', ':/w/more/a/b.png', ':/w/two/a/b.png']);
  });
  it("is not looked for in another project's folders for an agent that is gone", () => {
    expect(at('gone')).toEqual(['gone:a/b.png']);
  });
  it('is copied without the agent or the cluster its tab names', () => {
    for (const opens of ['file:a/b.png|a1', '@c/file:a/b.png|a1'])
      expect(openItems(opens).at(-1)).toMatchObject({ id: 'copy', text: 'a/b.png' });
  });
});

describe('the agent of the files a task names', () => {
  it('is its owner, else the last agent that handed it on', () => {
    const agents = [{ key: 'a1' }, { key: 'a2' }];
    const handoffs = [{ from: 'a1' }, { from: 'a2' }, { from: 'p1' }];
    expect(filesAgent({ to: 'a1', handoffs }, agents)).toBe('a1');
    expect(filesAgent({ to: 'p1', handoffs }, agents)).toBe('a2');
    expect(filesAgent({ to: 'p1', handoffs: [] }, agents)).toBeNull();
  });
});

describe('the kind of file', () => {
  it('knows Markdown and files that are never text by their extension', () => {
    expect(isMarkdownPath('docs/A.MD')).toBe(true);
    expect(isMarkdownPath('docs/a.markdown')).toBe(true);
    expect(isMarkdownPath('src/a.ts')).toBe(false);
    expect(isBinaryPath('img/logo.png')).toBe(true);
    expect(isBinaryPath('dist/app.wasm')).toBe(true);
    expect(isBinaryPath('src/png.ts')).toBe(false);
  });
  it('splits a path into its folder and name', () => {
    expect(splitPath('go/internal/a.go')).toEqual({ dir: 'go/internal/', name: 'a.go' });
    expect(splitPath('README.md')).toEqual({ dir: '', name: 'README.md' });
  });
  it('finds the files a path written from a subfolder means', () => {
    const files = ['go/internal/filerw/doc.go', 'old/internal/filerw/doc.go', 'internal/filerw/doc.go.bak', 'x/doc.go'];
    expect(endingWith(files, 'internal/filerw/doc.go')).toEqual(['go/internal/filerw/doc.go', 'old/internal/filerw/doc.go']);
    expect(endingWith(['a/b.go', 'b.go'], 'b.go')).toEqual(['a/b.go']);
  });
});

describe('hljsRanges', () => {
  it('places each span of the output on the plain text, entities counted as one character', () => {
    const text = 'const s = "a<b" && 1; // done';
    const ranges = hljsRanges(hljs.highlight(text, { language: 'javascript' }).value);
    const of = (cls: string) => ranges.filter((r) => r.cls === cls).map((r) => text.slice(r.from, r.to));
    expect(of('hljs-keyword')).toEqual(['const']);
    expect(of('hljs-string')).toEqual(['"a<b"']);
    expect(of('hljs-number')).toEqual(['1']);
    expect(of('hljs-comment')).toEqual(['// done']);
  });
  it('keeps nested spans, the outer one first, and leaves out empty ones', () => {
    expect(hljsRanges('<span class="a">x<span class="b">yz</span></span><span class="c"></span>w')).toEqual([
      { from: 0, to: 3, cls: 'a' },
      { from: 1, to: 3, cls: 'b' },
    ]);
  });
  it('covers a comment over several lines as one range', () => {
    const text = '/* one\ntwo */\nx = 1';
    const r = hljsRanges(hljs.highlight(text, { language: 'javascript' }).value).find((x) => x.cls === 'hljs-comment');
    expect(r && text.slice(r.from, r.to)).toBe('/* one\ntwo */');
  });
});

describe('a file tab', () => {
  it('is titled by its file name, without the line, and copies the path without it', () => {
    expect(labelOf('file:src/app/Main.tsx:12')).toBe('Main.tsx');
    expect(openItems('file:src/app/Main.tsx:12').at(-1)).toEqual({
      id: 'copy',
      label: 'Copy path',
      text: 'src/app/Main.tsx',
      name: 'the path',
    });
  });
});
