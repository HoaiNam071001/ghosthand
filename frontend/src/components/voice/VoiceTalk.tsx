// Một câu nói (bước 75) – chỉ hiển thị, dùng chung khung trợ lý, thanh mini và màn mẫu: vạch mức tiếng lúc nghe, chữ nhận được để xem lại.
import { useEffect, useState } from 'react';
import { bars, voiceHint, VoiceState } from '../../flow/voice';
import { useT } from '../../i18n';

export type VoiceTalkProps = {
  now: VoiceState;
  toggle?: boolean; // bắt đầu bằng nút micro: cần nút để nói xong, vì không có phím nào để thả
  onDone: () => void; onHold: () => void; onSend: (text: string) => void; onCancel: () => void;
};
const btn = 'h-8 flex-none rounded-control border border-line bg-surface px-3 hover:bg-hover';

export function Wave({ level }: { level: number }) {
  return (
    <span className="flex h-8 w-11 flex-none items-center justify-center gap-[3px]" aria-hidden>
      {bars(level).map((h, i) => <span key={i} className="w-[3px] rounded-full bg-accent transition-[height] duration-75" style={{ height: `${Math.round(h * 28)}px` }} />)}
    </span>
  );
}

export default function VoiceTalk({ now, toggle, onDone, onHold, onSend, onCancel }: VoiceTalkProps) {
  const t = useT();
  const [text, setText] = useState(now.text ?? '');
  useEffect(() => setText(now.text ?? ''), [now.text]);
  const review = now.phase === 'review';
  const hint = now.error || t(voiceHint(now, toggle), { w: now.risk ?? '' });
  return (
    <div className="flex min-w-0 flex-1 items-center gap-3" onKeyDown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); onCancel(); } }}>
      {now.phase === 'listen' && <Wave level={now.level} />}
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        {review && (
          <input value={text} aria-label={t('vc.text')} onFocus={onHold} onChange={(e) => { onHold(); setText(e.target.value); }}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing && text.trim()) onSend(text); }}
            className="h-8 w-full min-w-0 rounded-control border border-line bg-field px-2 text-[13px] text-ink outline-none focus:ring-focus" />
        )}
        <span role="status" className={`${review ? 'text-xs' : 'text-[13px]'} ${now.error ? 'line-clamp-2 text-danger-text' : 'text-muted'} ${now.phase === 'think' ? 'animate-pulse' : ''}`}>{hint}</span>
      </div>
      {now.phase === 'listen' && toggle && <button onClick={onDone} className={btn}>{t('vc.done')}</button>}
      {review && <button onClick={() => onSend(text)} disabled={!text.trim()} className="btn-primary h-8 flex-none rounded-control px-3 font-semibold text-on-accent disabled:opacity-40">{t('ast.send')}</button>}
      {now.phase !== '' && <button onClick={onCancel} className={btn}>{t(now.phase === 'fail' ? 'ast.close' : 'vc.cancel')}</button>}
    </div>
  );
}
