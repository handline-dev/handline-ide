import { describe, expect, it } from 'vitest';
import { changedFile, pathOf } from '#src/task/filePath.ts';

const files = [{ path: 'src/a.ts' }, { path: 'src/ui/Row.tsx' }, { path: 'src/chat/Row.tsx' }];

describe('the file a written path means', () => {
  it('drops the line it points at', () => {
    expect(['src/a.ts:12', 'src/a.ts:12-20', './src/a.ts'].map(pathOf)).toEqual(['src/a.ts', 'src/a.ts', 'src/a.ts']);
  });
  it('finds it by its path, its end, or an absolute path', () => {
    expect(changedFile(files, 'src/a.ts:3')?.path).toBe('src/a.ts');
    expect(changedFile(files, 'ui/Row.tsx')?.path).toBe('src/ui/Row.tsx');
    expect(changedFile(files, '/work/repo/src/a.ts')?.path).toBe('src/a.ts');
  });
  it('picks none when two end the same', () => {
    expect(changedFile(files, 'Row.tsx')).toBeUndefined();
    expect(changedFile(files, 'b.ts')).toBeUndefined();
  });
});
