import hljs from 'highlight.js/lib/common';
import { describe, expect, it } from 'vitest';
import { labelOf } from '#src/layout/kinds.tsx';
import { openItems } from '#src/layout/openItems.ts';
import { endingWith, isBinaryPath, isMarkdownPath, parseFileLink, splitPath } from '#src/viewer/fileTarget.ts';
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
