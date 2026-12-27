import { describe, expect, it } from 'vitest';
import { bars, NO_VOICE, voiceHint } from './voice';

describe('giọng nói', () => {
  it('nói đúng chuyện xảy ra tiếp theo', () => {
    expect(voiceHint(NO_VOICE)).toBe('vc.idle');
    expect(voiceHint({ phase: 'listen', level: 0 })).toBe('vc.listenKey');
    expect(voiceHint({ phase: 'listen', level: 0 }, true)).toBe('vc.listenBtn');
    expect(voiceHint({ phase: 'listen', level: 0, hands: true })).toBe('vc.listenHands');
    expect(voiceHint({ phase: 'review', level: 0, text: 'mở mail' })).toBe('vc.autoSend');
    expect(voiceHint({ phase: 'review', level: 0, hold: true })).toBe('vc.waitSend');
    expect(voiceHint({ phase: 'review', level: 0, hold: true, risk: 'xoá' })).toBe('vc.waitRisk');
  });
  it('vạch mức tiếng', () => {
    const quiet = bars(0), loud = bars(1);
    expect(quiet).toHaveLength(7);
    expect(Math.max(...quiet)).toBeLessThan(0.2);
    expect(loud[3]).toBeGreaterThan(loud[0]);
    expect(Math.max(...loud)).toBeLessThanOrEqual(1);
  });
});
