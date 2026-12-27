import { describe, expect, it } from 'vitest';
import { agreedName, brainName, doingKey, lastWords, NO_CHAT, parseMoney, rows, spentText, toolKey } from './assistant';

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
  it('tên bộ não và nơi nhận màn hình', () => {
    expect(brainName('claude')).toBe('Claude Code');
    expect(brainName('api', { name: 'localhost:11434', model: 'qwen', local: true })).toBe('localhost:11434 · qwen');
    expect(brainName('api', { name: 'OpenAI', model: '', local: false })).toBe('OpenAI');
    expect(agreedName('api:Anthropic')).toBe('Anthropic');
    expect(agreedName('codex')).toBe('Codex (OpenAI)');
  });
  it('token, tiền', () => {
    expect(spentText({})).toBe('');
    expect(spentText({ tokens: 900 })).toBe('900 token');
    expect(spentText({ tokens: 12_345, costUsd: 0.004 })).toBe('12.3k token · ≈ $0.0040');
    expect([parseMoney(''), parseMoney('0,5'), parseMoney('2.'), parseMoney('a'), parseMoney('-1')]).toEqual([0, 0.5, 2, null, null]);
  });
});
