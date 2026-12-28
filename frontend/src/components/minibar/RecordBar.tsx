// Thanh mini khi đang ghi macro (bước 24) – chỉ hiển thị; dùng chung với #demo-minibar. Một dòng như thanh chạy thu gọn.
import { useT } from '../../i18n';
import { Stop } from '../icons';

export function RecordBarView({ elapsed, onStop }: { elapsed: string; onStop: () => void }) {
  const t = useT();
  return (
    <div className="drag flex h-[36px] w-[320px] items-center gap-1.5 overflow-hidden rounded-hud border border-line bg-surface pr-1 pl-1.5 text-ink">
      <span className="grid h-6 w-6 flex-none place-items-center rounded-full bg-soft">
        <span className="h-2 w-2 animate-pulse rounded-full bg-danger" />
      </span>
      <span className="min-w-0 flex-1 truncate text-[12px] font-semibold" title={t('rb2.note')}>{t('rb2.title')}</span>
      <span className="flex-none font-mono text-[11px] text-muted">{elapsed}</span>
      <button aria-label={t('rb2.stop')} title={`${t('rb2.stop')} (F9)`} onClick={onStop} className="btn-danger-soft grid h-7 w-7 flex-none place-items-center rounded-md">
        <Stop className="h-2.5 w-2.5" />
      </button>
    </div>
  );
}
