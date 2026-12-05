import { forwardRef, useEffect, useImperativeHandle, useRef } from 'react';
import { EditorState } from '@codemirror/state';
import { EditorView, keymap, lineNumbers, highlightActiveLine, drawSelection, dropCursor } from '@codemirror/view';
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { highlightSelectionMatches, searchKeymap, openSearchPanel } from '@codemirror/search';
import { sql, MySQL } from '@codemirror/lang-sql';
import { syntaxHighlighting, HighlightStyle, bracketMatching, indentOnInput } from '@codemirror/language';
import { tags } from '@lezer/highlight';

export interface QueryEditorHandle {
  focus: () => void;
  format: () => void;
  search: () => void;
}

interface Props {
  value: string;
  onChange: (value: string) => void;
  onRun: () => void;
  dialect?: 'mysql' | 'sqlite';
  readOnly?: boolean;
}

const theme = EditorView.theme({
  '&': { height: '100%', fontSize: '13px', background: 'transparent' },
  '.cm-scroller': { overflow: 'auto', fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace', lineHeight: '1.65' },
  '.cm-content': { padding: '12px 0' },
  '&.cm-focused': { outline: 'none' },
  '.cm-gutters': { borderRight: '1px solid rgba(128,128,128,.2)', color: 'var(--ant-color-text-quaternary)' },
});

const highlight = HighlightStyle.define([
  { tag: tags.keyword, color: '#7c3aed' },
  { tag: [tags.string, tags.special(tags.string)], color: '#087f5b' },
  { tag: [tags.number, tags.bool], color: '#b45309' },
  { tag: tags.comment, color: '#8a8f98', fontStyle: 'italic' },
  { tag: [tags.name, tags.propertyName], color: '#1d4ed8' },
]);

// 轻量格式化只调整 SQL 结构空白；字符串、引号标识符和注释原样保留。
function formatSQL(source: string) {
  const clauses = new Set(['FROM', 'WHERE', 'LEFT JOIN', 'RIGHT JOIN', 'INNER JOIN', 'JOIN', 'GROUP BY', 'ORDER BY', 'HAVING', 'LIMIT', 'UNION ALL']);
  const trimmed = source.trim();
  let output = '';
  let index = 0;
  const wordAt = (position: number) => /^[A-Za-z_][A-Za-z0-9_]*/.exec(trimmed.slice(position))?.[0].toUpperCase() ?? '';
  const phraseAt = (position: number, phrase: string) => {
    const candidate = trimmed.slice(position, position + phrase.length).toUpperCase();
    if (candidate !== phrase) return false;
    const before = trimmed[position - 1] ?? ' ';
    const after = trimmed[position + phrase.length] ?? ' ';
    return !/[A-Za-z0-9_]/.test(before) && !/[A-Za-z0-9_]/.test(after);
  };
  while (index < trimmed.length) {
    const char = trimmed[index];
    if (/\s/.test(char)) {
      if (output && !output.endsWith('\n') && !output.endsWith(' ')) output += ' ';
      index += 1;
      continue;
    }
    if (char === "'" || char === '"' || char === '`') {
      const quote = char;
      const start = index++;
      while (index < trimmed.length) {
        if (trimmed[index] === '\\') { index += 2; continue; }
        if (trimmed[index] === quote) {
          index += 1;
          if (trimmed[index] === quote) { index += 1; continue; }
          break;
        }
        index += 1;
      }
      output += trimmed.slice(start, index);
      continue;
    }
    if ((char === '-' && trimmed[index + 1] === '-') || char === '#') {
      const end = trimmed.indexOf('\n', index);
      const next = end < 0 ? trimmed.length : end + 1;
      output += trimmed.slice(index, next);
      index = next;
      continue;
    }
    if (char === '/' && trimmed[index + 1] === '*') {
      const end = trimmed.indexOf('*/', index + 2);
      const next = end < 0 ? trimmed.length : end + 2;
      output += trimmed.slice(index, next);
      index = next;
      continue;
    }
    const word = wordAt(index);
    if (index === 0 && word === 'SELECT') {
      output = 'SELECT\n  ';
      index += word.length;
      continue;
    }
    const clause = ['UNION ALL', 'LEFT JOIN', 'RIGHT JOIN', 'INNER JOIN', 'GROUP BY', 'ORDER BY'].find((phrase) => phraseAt(index, phrase))
      ?? (clauses.has(word) ? word : '');
    if (clause) {
      output = output.replace(/[ \t]+$/, '') + '\n' + clause + ' ';
      index += clause.length;
      continue;
    }
    if (word === 'AND') {
      output = output.replace(/[ \t]+$/, '') + '\n  AND ';
      index += word.length;
      continue;
    }
    if (char === ',') {
      output = output.replace(/[ \t]+$/, '') + ',\n  ';
      index += 1;
      continue;
    }
    output += char;
    index += 1;
  }
  return output.trim();
}

export const QueryEditor = forwardRef<QueryEditorHandle, Props>(function QueryEditor(
  { value, onChange, onRun, dialect = 'sqlite', readOnly }, ref,
) {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView | undefined>(undefined);
  const change = useRef(onChange);
  const run = useRef(onRun);
  change.current = onChange;
  run.current = onRun;

  useImperativeHandle(ref, () => ({
    focus: () => view.current?.focus(),
    search: () => { if (view.current) openSearchPanel(view.current); },
    format: () => {
      const current = view.current;
      if (!current || readOnly) return;
      const formatted = formatSQL(current.state.doc.toString());
      current.dispatch({ changes: { from: 0, to: current.state.doc.length, insert: formatted } });
    },
  }), [readOnly]);

  useEffect(() => {
    if (!host.current) return;
    const state = EditorState.create({
      doc: value,
      extensions: [
        lineNumbers(), history(), drawSelection(), dropCursor(), EditorState.allowMultipleSelections.of(true),
        indentOnInput(), bracketMatching(), highlightActiveLine(), highlightSelectionMatches(),
        sql({ dialect: dialect === 'mysql' ? MySQL : undefined, upperCaseKeywords: true }),
        syntaxHighlighting(highlight), theme,
        keymap.of([
          ...defaultKeymap, ...historyKeymap, ...searchKeymap, indentWithTab,
          { key: 'Mod-Enter', run: () => { run.current(); return true; } },
          { key: 'Mod-Shift-f', run: (target) => {
            const formatted = formatSQL(target.state.doc.toString());
            target.dispatch({ changes: { from: 0, to: target.state.doc.length, insert: formatted } });
            return true;
          } },
        ]),
        EditorView.editable.of(!readOnly),
        EditorView.updateListener.of((update) => {
          if (update.docChanged) change.current(update.state.doc.toString());
        }),
      ],
    });
    view.current = new EditorView({ state, parent: host.current });
    return () => { view.current?.destroy(); view.current = undefined; };
    // editor 生命周期按数据源驱动隔离；外部 value 通过下方 effect 同步。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dialect, readOnly]);

  useEffect(() => {
    const current = view.current;
    if (current && current.state.doc.toString() !== value) {
      current.dispatch({ changes: { from: 0, to: current.state.doc.length, insert: value } });
    }
  }, [value]);
  return <div className="query-editor" ref={host} />;
});
