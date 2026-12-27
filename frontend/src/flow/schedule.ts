// Hẹn giờ / canh màn hình: chữ tóm tắt và node nào canh được. Khớp model.Schedule, model.Watch, model.Watchable (Go là nguồn chuẩn).
import type { model } from '../../wailsjs/go/models';
import { tr } from '../i18n/lang';
import type { Script, Step } from '../types';
import { orderedSteps } from './model';
import { nodeTitle } from './view';

type Schedule = Pick<model.Schedule, 'time' | 'repeat' | 'days' | 'watch'>;

export const dayLabels = () => [tr('sd.d1'), tr('sd.d2'), tr('sd.d3'), tr('sd.d4'), tr('sd.d5'), tr('sd.d6'), tr('sd.d7')];

export function scheduleSummary(s: Schedule | null): string {
  if (!s) return tr('sd.none');
  if (s.watch) return `${watchSummary(s.watch)} → ${s.watch.run ? tr('sw.sumRun') : tr('sw.sumTell')}`;
  return `${s.time} · ${s.repeat === 'once' ? tr('sd.once') : s.repeat === 'daily' ? tr('sd.daily') : s.days.map((d) => dayLabels()[d - 1]).join(', ')}`;
}

function watchSummary(w: model.Watch): string {
  if (w.kind === 'node') return tr('sw.sumNode');
  if (w.kind === 'window') return tr('sw.sumWindow', { t: w.text || w.app });
  return tr('sw.sumText', { t: w.text });
}

// Chữ trên chip ở trang Tệp: giờ hẹn, hoặc con mắt khi đang canh.
export const scheduleChip = (s: Schedule) => (s.watch ? '👀' : `⏱ ${s.time}`);

export const watchable = (s: Step) =>
  s.type === 'waitImage' ? s.findBy !== 'ai' : s.type === 'window' && (!s.winOp || s.winOp === 'waitOpen');

export const waitNodes = (sc: Script) => orderedSteps(sc).filter(watchable).map((s) => ({ id: s.id, label: `${s.ref} · ${nodeTitle(s)}` }));

export function scheduleReady(s: Schedule): boolean {
  const w = s.watch;
  if (!w) return s.repeat !== 'weekdays' || s.days.length > 0;
  if (w.kind === 'node') return w.stepId !== '';
  return w.kind === 'text' ? w.text.trim().length >= 2 : (w.text + w.app).trim() !== '';
}
