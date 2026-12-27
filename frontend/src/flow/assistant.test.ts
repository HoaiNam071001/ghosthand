import { describe, expect, it } from 'vitest';
import { doingKey, lastWords, NO_CHAT, rows, toolKey } from './assistant';

describe('assistant', () => {
  it('gộp việc liền nhau, tách ở câu nói', () => {
    expect(rows([
      { kind: 'user', text: 'mở mail' }, { kind: 'do', text: 'describe_screen', count: 2 }, { kind: 'do', text: 'run_step', count: 1 }, { kind: 'do', text: 'screenshot', count: 1 },
      { kind: 'say', text: 'đã mở' }, { kind: 'do', text: 'run_step', count: 1 },
    ])).toEqual([
      { kind: 'user', text: 'mở mail' }, { kind: 'do', keys: [{ key: 'ast.do.look', n: 3 }, { key: 'ast.do.act', n: 1 }] },
      { kind: 'say', text: 'đã mở' }, { kind: 'do', keys: [{ key: 'ast.do.act', n: 1 }] },
    ]);
  });
  it('tool lạ vẫn có chữ; không gọi tool = đang nghĩ', () => {
    expect(toolKey('moi')).toBe('ast.do.other');
    expect(doingKey(NO_CHAT)).toBe('ast.thinking');
    expect(doingKey({ ...NO_CHAT, doing: 'run_step' })).toBe('ast.do.act');
  });
  it('câu cuối cắt một dòng', () => {
    const s = { ...NO_CHAT, lines: [{ kind: 'say', text: 'a\nb' }, { kind: 'do', text: 'run_step' }] };
    expect(lastWords(s)).toBe('a b');
    expect(lastWords({ ...s, lines: [{ kind: 'error', text: 'x'.repeat(99) }] })).toHaveLength(58);
    expect(lastWords(NO_CHAT)).toBe('');
  });
});
