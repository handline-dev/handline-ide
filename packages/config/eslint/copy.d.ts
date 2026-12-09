import type { Linter, Rule } from 'eslint';

export const MAX_WORDS: number;
export const isSentence: (s: string) => boolean;
export const copyRule: Rule.RuleModule;
export const BANNED: [string, string][];
export const readsAsText: (s: string) => boolean;
export const copy: Linter.Config;
export const bannedWord: (s: string) => string | null;
