// Thẻ duyệt việc AI sắp làm (70) – chỉ hiển thị: việc gì, ở đâu, ảnh chỗ sắp bấm / chữ sắp gõ, Không · Luôn cho · Cho lần này.
// Không lấy focus, không nhận Enter / Esc, nút Cho sáng sau một nhịp – người dùng đang gõ hay bấm dở thì không lỡ tay cho phép.
import { useEffect, useState } from 'react';
import { useLang, useT } from '../../i18n';
import type { MsgKey } from '../../i18n/vi';
import type { AskReply, UserAsk } from '../../userAsk';

const ARM_MS = 400;

export function ApproveCard({ ask, onAnswer }: { ask: UserAsk; onAnswer: (r: AskReply) => Promise<boolean> }) {
  const t = useT();
  const lang = useLang();
  const [armed, setArmed] = useState(false);
  const [refused, setRefused] = useState(false);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const id = setTimeout(() => setArmed(true), ARM_MS);
    return () => clearTimeout(id);
  }, []);
  const reply = (r: AskReply) => void onAnswer(r).then((ok) => setRefused(!ok)).catch(() => setRefused(true));

  // câu của Go cụ thể hơn nhưng chỉ có tiếng Việt
  const what = lang === 'vi' || !ask.class ? ask.message : [t(`apv.do.${ask.class}` as MsgKey), ask.label && `“${ask.label}”`].filter(Boolean).join(' ');
  const where = [ask.app, ask.host || ask.window].filter(Boolean).join(' · ');
  const why = ask.secret ? 'apv.secret' : ask.risky ? 'apv.risky' : 'apv.rule';
  const plain = 'h-9 flex-none rounded-control border border-line bg-surface px-3.5 hover:bg-hover disabled:opacity-50';
  return (
    <div role="alertdialog" aria-label={t('apv.title')} className="flex max-h-[216px] w-[540px] flex-col gap-2 rounded-hud border border-line bg-surface p-3.5 text-ink">
      <div className="flex min-h-0 flex-1 gap-3">
        {ask.shot && <img src={ask.shot} alt={t('apv.shot')} className="h-20 w-[213px] flex-none rounded-control border border-line object-cover" />}
        <div className="flex min-w-0 flex-1 flex-col gap-1 overflow-y-auto">
          <span className="text-xs font-semibold text-accent-text">{t('apv.title')}</span>
          <span className="line-clamp-2 text-[15px] font-semibold break-words" title={what}>{what}</span>
          {where && <span className="truncate text-xs text-muted" title={where}>{where}</span>}
          <span className={`text-xs ${ask.risky || ask.secret ? 'text-warn' : 'text-muted'}`}>{t(why)}</span>
          {!!ask.chars && (
            <button onClick={() => setOpen(!open)} aria-expanded={open} className="self-start text-xs text-accent-text hover:underline">
              {t(open ? 'apv.hideText' : 'apv.showText', { n: ask.chars })}
            </button>
          )}
          {open && <pre className="rounded-control bg-soft px-2 py-1 font-mono text-xs break-all whitespace-pre-wrap">{ask.preview}</pre>}
        </div>
      </div>
      <div className="flex flex-none items-center gap-2">
        <span role={refused ? 'alert' : undefined} className={`min-w-0 flex-1 text-xs ${refused ? 'text-danger-text' : 'text-muted'}`}>{refused ? t('apv.refused') : ''}</span>
        <button onClick={() => reply('deny')} className={plain}>{t('apv.no')}</button>
        {ask.canRemember && <button disabled={!armed} onClick={() => reply('always')} title={t('apv.always.tip')} className={plain}>{t('apv.always')}</button>}
        <button disabled={!armed} onClick={() => reply('approve')} className="btn-primary h-9 flex-none rounded-control px-4 font-semibold text-on-accent disabled:opacity-50">{t('apv.once')}</button>
      </div>
    </div>
  );
}
