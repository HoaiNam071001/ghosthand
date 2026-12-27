import { describe, expect, it } from 'vitest';
import { aiLine, aiRuns, type AiEvent } from './aiLog';

const ev = (seq: number, kind: string, more: Partial<AiEvent> = {}): AiEvent => ({ seq, kind, at: `2026-12-27T10:00:0${seq}+07:00`, runId: 'r1', ...more });

describe('dòng thời gian của AI', () => {
  it('gom theo lượt, mới nhất trước, đếm node lỗi', () => {
    const runs = aiRuns([ev(1, 'start', { script: 'A' }), ev(2, 'node', { status: 'fail' }), ev(3, 'end', { status: 'fail' }), ev(4, 'start', { runId: 'r2', script: 'B' })]);
    expect(runs.map((r) => [r.id, r.script, r.state, r.bad])).toEqual([['r2', 'B', '', 0], ['r1', 'A', 'fail', 1]]);
    expect(runs[1].events).toHaveLength(3);
  });
  it('chữ của mốc', () => {
    expect(aiLine(ev(1, 'node', { type: 'click', status: 'success', effect: { verdict: 'none' } }))).toMatchObject({ tone: 'ok', detail: 'Không thấy thay đổi' });
    expect(aiLine(ev(1, 'node', { type: 'type', status: 'success', chars: 12 })).detail).toBe('12 ký tự');
    expect(aiLine(ev(1, 'node', { type: 'click', name: 'Bấm Gửi', status: 'fail', msg: 'bị cấm' }))).toMatchObject({ title: 'Bấm Gửi', tone: 'fail' });
    expect(aiLine(ev(1, 'pause', { by: 'key' })).detail).toBe('bạn gõ phím');
    expect(aiLine(ev(1, 'pause')).detail).toBe('bạn bấm Tạm dừng');
    expect(aiLine(ev(1, 'end', { status: 'stopped', by: 'corner' })).detail).toBe('bạn đưa chuột vào góc màn hình');
    expect(aiLine(ev(1, 'end', { status: 'stopped', by: 'voice' })).detail).toBe('bạn nói dừng');
    expect(aiLine(ev(1, 'gap', { lost: 3 })).title).toContain('3');
  });
});
