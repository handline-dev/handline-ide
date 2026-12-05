// Find (⌘F) in an editor: CodeMirror's search bar on top, its words written as the app writes its labels (styles.css gives it the look).
import { search } from '@codemirror/search';
import { EditorState } from '@codemirror/state';

export const find = [
  search({ top: true }),
  EditorState.phrases.of({
    Find: 'Find',
    next: 'Next',
    previous: 'Previous',
    all: 'All',
    'match case': 'Match case',
    regexp: 'Regex',
    'by word': 'Whole word',
    close: 'Close',
  }),
];
