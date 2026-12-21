import { defaultKeymap, history, historyKeymap } from '@codemirror/commands';
import { bracketMatching, indentOnInput, indentUnit } from '@codemirror/language';
import { lintGutter, setDiagnostics } from '@codemirror/lint';
import { EditorState } from '@codemirror/state';
import { EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from '@codemirror/view';
import { useEffect, useEffectEvent, useRef } from 'react';
import type { CorefileProblem } from '../api/types';
import { corefileProblemText } from '../lib/corefile';
import { corefileLanguage } from './language';

interface Props {
  value: string;
  readOnly: boolean;
  problems: CorefileProblem[];
  onChange: (text: string) => void;
}

const MONO = "'JetBrains Mono Variable', ui-monospace, monospace";

const theme = EditorView.theme({
  '&': {
    minHeight: '560px',
    backgroundColor: 'var(--code-bg)',
    color: 'var(--ink-2)',
    border: '1px solid var(--input-line)',
    borderRadius: '8px',
    fontSize: '13.5px',
    overflow: 'hidden',
  },
  '&.cm-focused': { outline: '2px solid var(--acc)', outlineOffset: '1px' },
  '.cm-scroller': { fontFamily: MONO, lineHeight: '1.7' },
  '.cm-content': { padding: '16px 0', caretColor: 'var(--acc)' },
  '.cm-line': { padding: '0 20px 0 8px' },
  '.cm-gutters': { backgroundColor: 'transparent', color: 'var(--faint)', border: 'none' },
  '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--row-hover)' },
  '.cm-content ::selection': { backgroundColor: 'var(--zone-cur)' },
  '&.cm-focused .cm-matchingBracket': { backgroundColor: 'var(--new-soft)', outline: '1px solid var(--acc)' },
  '.cm-tooltip': {
    backgroundColor: 'var(--surface)',
    color: 'var(--ink)',
    border: '1px solid var(--line)',
    borderRadius: '6px',
    maxWidth: '420px',
  },
});

/** CodeMirror wrapped as a controlled component. */
export function CorefileEditor({ value, readOnly, problems, onChange }: Props) {
  const parent = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView | null>(null);

  // Effect events see the latest props without being dependencies. As
  // dependencies they would rebuild the editor on every keystroke.
  const emit = useEffectEvent((text: string) => onChange(text));
  const initialText = useEffectEvent(() => value);

  useEffect(() => {
    const editor = new EditorView({
      parent: parent.current!,
      state: EditorState.create({
        doc: initialText(),
        extensions: [
          lineNumbers(),
          lintGutter(),
          history(),
          bracketMatching(),
          indentOnInput(),
          indentUnit.of('    '),
          EditorState.tabSize.of(4),
          highlightActiveLine(),
          highlightActiveLineGutter(),
          // No Tab key here: it must keep moving the focus, or keyboard
          // users could not leave the editor.
          keymap.of([...defaultKeymap, ...historyKeymap]),
          corefileLanguage,
          theme,
          EditorState.readOnly.of(readOnly),
          EditorView.contentAttributes.of({ 'aria-label': 'Treść Corefile', spellcheck: 'false' }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged) emit(u.state.doc.toString());
          }),
        ],
      }),
    });
    view.current = editor;
    return () => {
      editor.destroy();
      view.current = null;
    };
  }, [readOnly]);

  // The text also changes from outside, when the user reverts it.
  useEffect(() => {
    const editor = view.current;
    if (!editor || editor.state.doc.toString() === value) return;
    editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: value } });
  }, [value]);

  // readOnly is a dependency because a rebuilt editor starts without marks.
  useEffect(() => {
    const editor = view.current;
    if (!editor) return;
    const { doc } = editor.state;
    const diagnostics = problems
      // The text may already be shorter than the one that was checked.
      .filter((p) => p.line > 0 && p.line <= doc.lines)
      .map((p) => {
        const line = doc.line(p.line);
        const indent = line.text.length - line.text.trimStart().length;
        return { from: line.from + indent, to: line.to, severity: 'error' as const, message: corefileProblemText(p) };
      });
    editor.dispatch(setDiagnostics(editor.state, diagnostics));
  }, [problems, readOnly]);

  return <div ref={parent} />;
}
