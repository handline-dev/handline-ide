import { copy, react, refs, test } from '@handline/config/eslint';

// Metro reads its config as CommonJS.
const metro = {
  files: ['metro.config.cjs'],
  rules: { '@typescript-eslint/no-require-imports': 'off' },
  languageOptions: { globals: { require: 'readonly', module: 'writable', __dirname: 'readonly' } },
};
export default [{ ignores: ['ios/**', '.expo/**'] }, ...react(import.meta.dirname), copy, refs, ...test, metro];
