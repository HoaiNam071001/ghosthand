// Node Chỉ chỗ (bước 73) – cách kết thúc + dòng chi tiết thẻ. Chạy ở internal/engine/guide.go.
import { tr } from '../i18n/lang';
import type { Step } from '../types';

// Khớp model.GuideUntils
export type GuideUntil = 'click' | 'text' | 'done';
export const GUIDE_UNTILS: { id: GuideUntil; label: string }[] = [
  { id: 'click', get label() { return tr('fx.guide.click'); } },
  { id: 'text', get label() { return tr('fx.guide.text'); } },
  { id: 'done', get label() { return tr('fx.guide.done'); } },
];

// Dòng chi tiết thẻ: "“Bấm nút này” · chữ "CC" …" – where: dòng mô tả chỗ khoanh (detail.ts)
export const fmtGuide = (s: Pick<Step, 'message'>, where: string) =>
  `${s.message?.trim() ? `“${s.message.trim()}”` : tr('fx.guide.noSay')} · ${where}`;
