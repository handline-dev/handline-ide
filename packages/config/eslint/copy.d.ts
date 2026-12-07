import type { Rule } from 'eslint';

export const MAX_WORDS: number;
export const isSentence: (s: string) => boolean;
export const copyRule: Rule.RuleModule;
export const BANNED: string[];
export const bannedWord: (s: string) => string | null;
