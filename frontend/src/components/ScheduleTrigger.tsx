// Khối "lúc nào" của hộp Hẹn giờ – chỉ hiển thị: theo giờ (bước 22) hoặc khi thấy một thứ trên màn hình (76 C11).
import { useT } from '../i18n';
import type { model } from '../../wailsjs/go/models';
import type { Schedule } from './ScheduleDialog';
import { dayLabels } from '../flow/schedule';
import NumInput, { fieldBox } from './NumInput';
import Segmented from './Segmented';
import Select from './Select';
import { Switch } from './Switch';

export type WaitNode = { id: string; label: string };
type Props = { s: Schedule; set: (p: Partial<Schedule>) => void };
const box = `${fieldBox} text-ink outline-none`;

export function ClockFields({ s, set }: Props) {
  const t = useT();
  return (
    <>
      <div className="flex items-end gap-3">
        <label className="flex flex-col gap-1.5 text-muted">{t('sd.at')}
          <input type="time" value={s.time} onChange={(e) => set({ time: e.target.value })} className={`${box} w-[110px] font-mono`} />
        </label>
        <div className="flex flex-1 flex-col gap-1.5 text-muted">{t('sd.repeat')}
          <Segmented value={s.repeat} onChange={(repeat) => set({ repeat })} full
            options={[{ id: 'once', label: t('sd.onceCap') }, { id: 'daily', label: t('sd.dailyCap') }, { id: 'weekdays', label: t('sd.pickDays') }]} />
        </div>
      </div>
      {s.repeat === 'weekdays' && (
        <div className="flex gap-1">
          {dayLabels().map((d, i) => {
            const on = s.days.includes(i + 1);
            return (
              <button key={d} aria-pressed={on} onClick={() => set({ days: on ? s.days.filter((x) => x !== i + 1) : [...s.days, i + 1].sort() })}
                className={`h-8 flex-1 rounded-control border text-[13px] ${on ? 'border-accent bg-accent-soft font-semibold text-accent-text' : 'border-line hover:bg-hover'}`}>{d}</button>
            );
          })}
        </div>
      )}
    </>
  );
}

export function WatchFields({ watch, set, nodes }: { watch: model.Watch; set: (w: model.Watch) => void; nodes: WaitNode[] }) {
  const t = useT();
  const put = (p: Partial<model.Watch>) => set({ ...watch, ...p } as model.Watch);
  return (
    <>
      <Segmented value={watch.kind} onChange={(kind) => put({ kind, stepId: kind === 'node' ? watch.stepId || (nodes[0]?.id ?? '') : watch.stepId })} full
        options={[{ id: 'text', label: t('sw.text') }, { id: 'window', label: t('sw.window') }, { id: 'node', label: t('sw.node') }]} />
      {watch.kind === 'text' && (
        <label className="flex flex-col gap-1.5 text-muted">{t('sw.textLabel')}
          <input autoFocus value={watch.text} onChange={(e) => put({ text: e.target.value })} placeholder={t('sw.textHint')} className={box} />
        </label>
      )}
      {watch.kind === 'window' && (
        <div className="flex gap-3">
          <label className="flex min-w-0 flex-1 flex-col gap-1.5 text-muted">{t('sw.title')}
            <input value={watch.text} onChange={(e) => put({ text: e.target.value })} placeholder={t('sw.titleHint')} className={`${box} w-full`} />
          </label>
          <label className="flex min-w-0 flex-1 flex-col gap-1.5 text-muted">{t('sw.app')}
            <input value={watch.app} onChange={(e) => put({ app: e.target.value })} placeholder={t('sw.appHint')} className={`${box} w-full`} />
          </label>
        </div>
      )}
      {watch.kind === 'node' && (nodes.length > 0
        ? <Select value={watch.stepId} onChange={(stepId) => put({ stepId })} className={`${box} flex items-center`} aria-label={t('sw.node')}
            options={nodes.map((n) => ({ value: n.id, label: n.label }))} />
        : <span className="text-[13px] text-muted">{t('sw.noNode')}</span>)}
      <div className="flex items-center justify-between gap-3">{t('sw.then')}
        <Segmented value={watch.run ? 'run' : 'tell'} onChange={(v) => put({ run: v === 'run' })}
          options={[{ id: 'tell', label: t('sw.tell') }, { id: 'run', label: t('sw.run') }]} />
      </div>
      <label className="flex items-center justify-between gap-3">{t('sw.rest')}
        <NumInput value={watch.restS || 60} onChange={(restS) => put({ restS })} min={10} unit={t('sw.sec')} className="w-28" />
      </label>
      <span className="text-xs text-muted">{t('sw.note')}</span>
    </>
  );
}

export const Minimize = ({ s, set }: Props) => {
  const t = useT();
  return <label className="flex items-center justify-between">{t('sd.minimize')}<Switch on={s.minimize} onChange={(minimize) => set({ minimize })} label={t('sd.minimizeShort')} /></label>;
};
