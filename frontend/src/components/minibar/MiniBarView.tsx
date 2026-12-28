// Phần hiển thị của thanh mini (dùng chung với #demo-minibar). progress: 0..1 – vòng tiến độ (đang chờ ảnh: theo thời
// gian chờ); title: việc đang làm (flow/runState.ts); lines: 1–3 dòng mono (node đang chạy, lượt / thử lại / khớp nhất,
// vòng / click / thời gian).
// open = false: một dòng, chỉ vòng tiến độ + tiêu đề + nút cần ngay (Tạm dừng, Dừng); dòng chi tiết + chip AI chỉ khi mở.
// onStep: đang dừng vì debug – hiện nút chạy node kế (F10); nút Tiếp tục chạy tới điểm dừng sau.
// onHold: đang nhường và sắp tự chạy tiếp – nút Giữ dừng. Muốn bấm Tạm dừng phải dời chuột, dời chuột đã làm app nhường nên
// nút kia đã thành ▶: thiếu nút này thì bấm "dừng" lại hoá chạy tiếp – nên hiện cả khi thu gọn.
// capturing: AI vừa chụp / đọc màn hình – chấm đỏ cạnh tiêu đề.
// video: app đang quay lại màn hình (76 C7) – nhãn phải luôn thấy trong lúc quay.
// ai: lượt do AI chạy – chip mức AI cạnh tiêu đề, bấm thì hàng chọn mức thay cho các dòng chữ.
// idle: không chạy (lần chạy từ ngoài đã xong, thanh mini giữ lại) – nút Dừng thành Mở app.
import { useState } from 'react';
import { AiLevel } from '../../aiLevel';
import { useT } from '../../i18n';
import { Pause, Play, Stop, StepIcon, StepIconName, StepOver } from '../icons';
import { AiChip, AiLevelRow } from './AiChip';

const R = 22;
const CIRC = 2 * Math.PI * R;

type Props = {
  title: string; lines: string[]; icon: StepIconName; progress: number; paused: boolean; countdown: number;
  canPause: boolean; onPause: () => void; onStop: () => void; onStep?: () => void; onHold?: () => void; onClose?: () => void;
  ai?: { level: AiLevel; onLevel: (l: AiLevel) => void }; aiOpen?: boolean; capturing?: boolean; video?: boolean; idle?: boolean;
  open?: boolean; onToggle?: () => void;
};

export function MiniBarView(p: Props) {
  const { title, lines, ai, capturing, video, open = true } = p;
  const t = useT();
  const [aiOpen, setAiOpen] = useState(!!p.aiOpen);
  return (
    <div className={`drag flex items-center overflow-hidden rounded-hud border border-line bg-surface text-ink ${open ? 'h-[96px] w-[540px] gap-3 pr-1.5 pl-4' : 'h-[36px] w-[320px] gap-1.5 pr-1 pl-1.5'}`}>
      <Ring {...p} open={open} />
      <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className={`truncate font-semibold ${open ? '' : 'text-[12px]'}`} title={open ? undefined : [title, ...lines].join('\n')}>{title}</span>
          {capturing && <span className="h-2 w-2 flex-none animate-pulse rounded-full bg-danger" role="status" aria-label={t('mb.aiShotL')} title={t('mb.aiShot')} />}
          {!open && video && <VideoTag />}
          {open && ai && <AiChip level={ai.level} open={aiOpen} onToggle={() => setAiOpen(!aiOpen)} />}
        </div>
        {!open ? null : ai && aiOpen ? <AiLevelRow level={ai.level} onLevel={(l) => { ai.onLevel(l); setAiOpen(false); }} />
          : lines.map((l) => <span key={l} className="whitespace-pre font-mono text-xs text-muted">{l}</span>)}
      </div>
      <Actions {...p} open={open} />
    </div>
  );
}

function VideoTag({ className = '' }: { className?: string }) {
  const t = useT();
  return (
    <span title={t('mb.videoTip')} className={`flex flex-none items-center gap-1 text-[10px] leading-3 font-semibold whitespace-nowrap text-danger-text ${className}`}>
      <span className="h-1.5 w-1.5 rounded-full bg-danger" />{t('mb.video')}
    </span>
  );
}

function Ring({ icon, progress, paused, countdown, video, open }: Props) {
  const counting = countdown > 0;
  return (
    <div className={`relative flex-none ${open ? 'h-[50px] w-[50px]' : 'h-6 w-6'}`}>
      <svg width="100%" height="100%" viewBox="0 0 50 50" aria-hidden>
        <defs>
          <linearGradient id="ring" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stopColor="var(--c-accent)" /><stop offset="1" stopColor="var(--c-accent)" stopOpacity=".35" />
          </linearGradient>
        </defs>
        <circle cx="25" cy="25" r={R} fill="none" stroke="var(--c-soft)" strokeWidth="3.5" />
        <circle cx="25" cy="25" r={R} fill="none" stroke="url(#ring)" strokeWidth="3.5" strokeLinecap="round"
          strokeDasharray={`${(progress * CIRC).toFixed(1)} ${CIRC.toFixed(1)}`} transform="rotate(-90 25 25)" />
      </svg>
      <span className={`absolute grid place-items-center rounded-full ${open ? 'inset-2.5' : 'inset-1'} ${paused || counting ? 'bg-soft text-muted' : 'bg-accent-soft text-accent-text'}`}>
        {counting ? <span className={`font-mono font-semibold ${open ? 'text-[13px]' : 'text-[10px]'}`}>{countdown}</span>
          : paused ? <Pause className="h-2.5 w-2.5" />
          : <StepIcon type={icon} className={open ? 'h-[15px] w-[15px]' : 'h-2.5 w-2.5'} />}
      </span>
      {open && video && <VideoTag className="absolute top-full left-1/2 mt-0.5 -translate-x-1/2" />}
    </div>
  );
}

// Nút chỉ có icon, chữ nằm ở tooltip – thanh gọn nhất có thể.
function Actions({ paused, canPause, onPause, onStop, onStep, onHold, onClose, onToggle, idle, open }: Props) {
  const t = useT();
  const square = `grid flex-none place-items-center rounded-md ${open ? 'h-8 w-8' : 'h-7 w-7'}`;
  const btn = `${square} border border-line bg-surface hover:bg-hover`;
  const ghost = `${square} text-muted hover:bg-hover hover:text-ink`;
  return (
    <>
      {onStep && <button aria-label={t('mb.stepL')} title={t('mb.stepTip')} onClick={onStep} className={btn}><StepOver /></button>}
      {onHold && <button aria-label={t('mb.hold')} title={t('mb.holdTip')} onClick={onHold} className={btn}><Pause className="h-3 w-3" /></button>}
      {idle ? (
        <button aria-label={t('mb.openApp')} title={t('mb.openApp')} onClick={onStop} className={btn}>
          <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden><path d="M7 1.5h3.5V5M10.5 1.5L6 6M9 7.5v2a1 1 0 01-1 1H2.5a1 1 0 01-1-1V4a1 1 0 011-1h2" /></svg>
        </button>
      ) : (
        <>
          <button aria-label={paused ? t('mb.resume') : t('mb.pause')} title={onStep ? t('mb.toBp') : paused ? t('mb.resume') : t('mb.pause')} disabled={!canPause} onClick={onPause}
            className={`${btn} disabled:opacity-40`}>
            {paused ? <Play className="h-3 w-3" /> : <Pause className="h-3 w-3" />}
          </button>
          <button aria-label={t('mb.stop')} title={`${t('mb.stop')} (F8)`} onClick={onStop} className={`btn-danger-soft ${square}`}>
            <Stop className="h-2.5 w-2.5" />
          </button>
        </>
      )}
      {idle && (
        <button aria-label={t('mb.close')} title={t('mb.closeTip')} onClick={onClose} className={ghost}>
          <svg width="11" height="11" viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden><path d="M2 2l10 10M12 2L2 12" /></svg>
        </button>
      )}
      {onToggle && (
        <button aria-label={open ? t('ot.less') : t('ot.more')} title={open ? t('ot.less') : t('ot.more')} aria-expanded={open} onClick={onToggle}
          className={`${ghost} !w-5`}>
          <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden><path d={open ? 'M2 8l4-4 4 4' : 'M2 4l4 4 4-4'} /></svg>
        </button>
      )}
    </>
  );
}
