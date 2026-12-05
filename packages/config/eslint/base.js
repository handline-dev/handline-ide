import js from '@eslint/js';
import tseslint from 'typescript-eslint';
import annotation from 'eslint-plugin-annotation';
import { boundaries } from '#eslint/boundaries.js';
import { limits } from '#eslint/limits.js';
import { readable } from '#eslint/readable.js';

const skip = { skipBlankLines: true, skipComments: true };
export const ignores = {
  ignores: [
    '**/dist/**',
    '**/.turbo/**',
    '**/node_modules/**',
    'contract/protocol.ts',
    'contract/gen/**',
    'contract/fixtures/**',
    '**/*.gen.ts',
  ],
};

/** The shared rules for the package whose `eslint.config.js` passes its own directory. */
export const base = (dir) => [
  ignores,
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    linterOptions: { reportUnusedDisableDirectives: 'error' },
    languageOptions: { parserOptions: { projectService: true } },
    plugins: { readable, annotation },
    rules: {
      'readable/group-index': 'error',
      'readable/handler-lines': 'error',
      'readable/comment-lines': 'error',
      'annotation/sort': 'error',
      'annotation/sort-keys': 'error',
      'annotation/unique': 'error',
      'max-lines': ['error', { max: limits.fileLines, ...skip }],
      'max-lines-per-function': ['error', { max: limits.functionLines, IIFEs: true, ...skip }],
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_', varsIgnorePattern: '^_', ignoreRestSiblings: true }],
      'max-depth': ['error', limits.depth],
      'no-sequences': ['error', { allowInParentheses: false }],
      '@typescript-eslint/no-floating-promises': [
        'error',
        { allowForKnownSafeCalls: [{ from: 'package', package: 'node:test', name: ['test', 'describe', 'it'] }] },
      ],
      '@typescript-eslint/no-misused-promises': 'error',
      '@typescript-eslint/consistent-type-imports': 'error',
      '@typescript-eslint/max-params': ['error', { max: 3 }],
      '@typescript-eslint/no-unnecessary-type-assertion': 'error',
    },
  },
  {
    files: ['**/*.tsx'],
    rules: { 'max-lines-per-function': ['error', { max: limits.componentLines, IIFEs: true, ...skip }] },
  },
  {
    files: ['**/*.js', '**/*.mjs', '**/*.cjs'],
    ...tseslint.configs.disableTypeChecked,
  },
  ...boundaries(dir),
];
