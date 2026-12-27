// Thẻ hỏi của node Hỏi người dùng (bước 56 D1) – chỉ hiển thị: câu hỏi, danh sách mục, ô nhập tuỳ chọn, Từ chối /
// Đồng ý. Thanh mini (thanh nở ra) và màn chính dùng chung; #demo-minibar?ask=1 xem mẫu.
import { useT } from '../../i18n';
import { useEffect, useRef, useState } from 'react';

export function AskCard({ message, items = [], input = false, kind, app, onAnswer }: {
  message: string; items?: string[]; input?: boolean; kind?: 'handoff' | 'guide'; app?: string; onAnswer: (approve: boolean, text: string) => void;
}) {
  const t = useT();
  const handoff = kind === 'handoff';
  const title = t(handoff ? 'ak.handoff' : kind ? 'ak.guide' : 'ak.title');
  const [text, setText] = useState('');
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => ref.current?.focus(), []);
  const onKey = (e: React.KeyboardEvent) => {
    if (kind) return; // người dùng đang làm ở app khác (ô mật khẩu, chỗ khoanh): thẻ không lấy focus, không nhận Enter / Esc
    if (e.key === 'Enter' && !e.shiftKey) onAnswer(true, text);
    else if (e.key === 'Escape') onAnswer(false, text);
    else return;
    e.preventDefault();
  };
  return (
    <div role="alertdialog" aria-label={title} onKeyDown={onKey}
      className="flex w-[540px] flex-col gap-2.5 rounded-hud border border-line bg-surface p-4 text-ink">
      <span className="text-xs font-semibold text-accent-text">{title}</span>
      <span className="line-clamp-3 text-[15px] font-semibold">{handoff ? t('ak.handoffMsg', { app: app || t('ak.handoffApp') }) : message}</span>
      {items.length > 0 && (
        <ul className="max-h-[84px] overflow-auto rounded-control bg-soft px-3 py-1.5 font-mono text-xs text-muted">
          {items.map((it, i) => <li key={i} className="truncate leading-5">{it}</li>)}
        </ul>
      )}
      {input && (
        <input ref={ref} value={text} onChange={(e) => setText(e.target.value)} placeholder={t('ak.ph')}
          className="h-9 rounded-control border border-line bg-field px-3 outline-none focus:border-accent" />
      )}
      <div className="flex items-center gap-2">
        <span className="text-xs text-muted">{t(handoff ? 'ak.handoffNote' : kind ? 'ak.guideNote' : 'ak.keys')}</span>
        <button onClick={() => onAnswer(false, text)} className="ml-auto h-9 flex-none rounded-control border border-line bg-surface px-3.5 hover:bg-hover">{t(kind ? 'ak.skip' : 'ask.deny')}</button>
        <button autoFocus={!input && !kind} onClick={() => onAnswer(true, text)} className="btn-primary h-9 flex-none rounded-control px-4 font-semibold text-on-accent">{t(kind ? 'ak.done' : 'ak.ok')}</button>
      </div>
    </div>
  );
}
