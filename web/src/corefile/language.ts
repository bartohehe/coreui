import { HighlightStyle, StreamLanguage, syntaxHighlighting, type StreamParser } from '@codemirror/language';
import { tags as t } from '@lezer/highlight';

interface State {
  /** How many braces are open: 0 outside, 1 in a server block, 2 in a plugin. */
  depth: number;
  /** No word was read on this line yet. */
  lineStart: boolean;
}

/**
 * Colors a Corefile. This is only a rough reading of the text, line by line;
 * whether the file is correct is up to the backend.
 */
export const corefileParser: StreamParser<State> = {
  name: 'corefile',
  startState: () => ({ depth: 0, lineStart: true }),
  token(stream, state) {
    if (stream.sol()) state.lineStart = true;
    if (stream.eatSpace()) return null;

    // Only at the start of a word: in "a#b" the # belongs to the word.
    if (stream.peek() === '#') {
      stream.skipToEnd();
      return 'comment';
    }
    const first = state.lineStart;
    state.lineStart = false;

    if (stream.match(/^"(?:[^"\\]|\\.)*"?/)) return 'string';
    stream.match(/^\S+/);
    const word = stream.current();
    if (word === '{') {
      state.depth++;
      return 'brace';
    }
    if (word === '}') {
      state.depth = Math.max(0, state.depth - 1);
      return 'brace';
    }
    if (first && word === 'import') return 'keyword';
    if (state.depth === 0) return 'heading';
    if (first) return state.depth === 1 ? 'typeName' : 'propertyName';
    return null;
  },
  indent(state, textAfter, cx) {
    const depth = textAfter.trimStart().startsWith('}') ? state.depth - 1 : state.depth;
    return Math.max(0, depth) * cx.unit;
  },
  languageData: { commentTokens: { line: '#' } },
};

// The colors are CSS variables, so one style works in both themes.
const style = HighlightStyle.define([
  { tag: t.heading, color: 'var(--acc)', fontWeight: '600' },
  { tag: t.typeName, color: 'var(--ink)', fontWeight: '600' },
  { tag: t.propertyName, color: 'var(--ink)' },
  { tag: t.keyword, color: 'var(--warn-ink)', fontWeight: '600' },
  { tag: t.string, color: 'var(--ok-ink)' },
  { tag: t.comment, color: 'var(--faint)', fontStyle: 'italic' },
  { tag: t.brace, color: 'var(--faint)' },
]);

export const corefileLanguage = [StreamLanguage.define(corefileParser), syntaxHighlighting(style)];
