import { describe, expect, it } from 'vitest';
import type { model } from '../../wailsjs/go/models';
import type { Step } from '../types';
import { scheduleReady, scheduleSummary, watchable } from './schedule';

const clock = { time: '08:00', repeat: 'daily', days: [] as number[] };
const watch = (p: Partial<model.Watch>) => ({ ...clock, watch: { kind: 'text', text: '', app: '', stepId: '', run: false, restS: 60, ...p } });

describe('hẹn giờ / canh màn hình', () => {
  it('tóm tắt', () => {
    expect(scheduleSummary(null)).toBe('Chưa hẹn');
    expect(scheduleSummary(clock)).toBe('08:00 · hằng ngày');
    expect(scheduleSummary(watch({ text: 'Có đơn mới' }))).toBe('khi thấy “Có đơn mới” → báo');
    expect(scheduleSummary(watch({ kind: 'window', app: 'Zalo', run: true }))).toBe('khi mở cửa sổ “Zalo” → chạy');
  });
  it('đủ thông tin mới lưu được', () => {
    expect(scheduleReady({ ...clock, repeat: 'weekdays' })).toBe(false);
    expect(scheduleReady(watch({ text: 'a' }))).toBe(false);
    expect(scheduleReady(watch({ text: 'đơn' }))).toBe(true);
    expect(scheduleReady(watch({ kind: 'node' }))).toBe(false);
  });
  it('node canh được', () => {
    const s = (p: Partial<Step>) => watchable(p as Step);
    expect(s({ type: 'waitImage', findBy: 'text' })).toBe(true);
    expect(s({ type: 'waitImage', findBy: 'ai' })).toBe(false);
    expect(s({ type: 'window', winOp: 'close' })).toBe(false);
    expect(s({ type: 'click' })).toBe(false);
  });
});
