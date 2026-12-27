// Giọng nói (bước 75), phần thuần: chữ theo chặng, vạch mức tiếng. Kiểu VoiceState khớp Go internal/app/voice.go.
export type VoicePhase = '' | 'listen' | 'think' | 'review' | 'fail';
export type VoiceState = { phase: VoicePhase; level: number; text?: string; hold?: boolean; risk?: string; hands?: boolean; error?: string; next?: string; watching?: string };
export const NO_VOICE: VoiceState = { phase: '', level: 0 };

/** Phím giữ để nói: khoá i18n của tên phím. */
export const VOICE_KEY: Record<string, 'vc.key.ralt' | 'vc.key.rcmd' | 'vc.key.rctrl' | 'vc.key.f7' | 'vc.key.f12'> = {
  ralt: 'vc.key.ralt', rcmd: 'vc.key.rcmd', rctrl: 'vc.key.rctrl', f7: 'vc.key.f7', f12: 'vc.key.f12',
};

export type VoiceHintKey = 'vc.idle' | 'vc.listenBtn' | 'vc.listenKey' | 'vc.listenHands' | 'vc.think' | 'vc.autoSend' | 'vc.waitSend' | 'vc.waitRisk' | 'vc.failed';
/** Dòng nói cho người dùng biết chuyện gì xảy ra tiếp. */
export function voiceHint(v: VoiceState, toggle = false): VoiceHintKey {
  switch (v.phase) {
    case 'listen': return v.hands ? 'vc.listenHands' : toggle ? 'vc.listenBtn' : 'vc.listenKey';
    case 'think': return 'vc.think';
    case 'review': return v.risk ? 'vc.waitRisk' : v.hold ? 'vc.waitSend' : 'vc.autoSend';
    case 'fail': return 'vc.failed';
    default: return 'vc.idle';
  }
}

/** Cao (0..1) của từng vạch: giữa cao nhất, nhấp nhô theo mức tiếng. */
export function bars(level: number, n = 7): number[] {
  const mid = (n - 1) / 2;
  return Array.from({ length: n }, (_, i) => Math.min(1, 0.12 + Math.max(0, level) * (1 - Math.abs(i - mid) / (mid + 1.5))));
}
