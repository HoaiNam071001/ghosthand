// Khung trợ lý (bước 74) – chỉ hiển thị: lời đã nói, việc đang làm, gợi ý kịch bản có sẵn, ô giao việc. AssistantPanel nối Go, màn
// #demo-assistant đưa dữ liệu giả.
import { useEffect, useRef, useState } from 'react';
import { useT } from '../../i18n';
import { AssistantState, doingKey, Row, rows, spentText } from '../../flow/assistant';
import { Mic, Play, Stop } from '../icons';
import VoiceTalk, { VoiceTalkProps } from '../voice/VoiceTalk';

export type Suggestion = { name: string; path: string };
export type AssistantViewProps = {
  chat: AssistantState;
  agent: string; // tên hiện ra; '' = chưa có AI nào dùng được
  vendor: string; // hãng nhận nội dung màn hình
  direct: boolean; // gọi thẳng nhà cung cấp bằng key của người dùng, không mượn app AI
  agreed: boolean;
  auto: boolean; // không hỏi từng bước
  text: string; onText: (t: string) => void;
  suggestions: Suggestion[]; onRun: (s: Suggestion) => void;
  error: string; saved: string;
  talk: VoiceTalkProps; onMic: () => void; // giọng nói (75)
  onSend: () => void; onStop: () => void; onNew: () => void; onSave: () => void; onRemember: (text: string) => Promise<boolean>; onAgree: () => void; onSettings: () => void; onClose: () => void;
};

const btn = 'h-8 flex-none rounded-control border border-line bg-surface px-3 hover:bg-hover';

export default function AssistantView(p: AssistantViewProps) {
  const t = useT();
  const { chat } = p;
  const ready = !!p.agent && p.agreed;
  return (
    <section role="dialog" aria-label={t('ast.title')} onKeyDown={(e) => e.key === 'Escape' && p.onClose()}
      className="flex max-h-[70vh] w-[560px] max-w-full flex-col overflow-hidden rounded-panel border border-line bg-surface text-[13px] text-ink shadow-[0_16px_48px_rgb(0_0_0/.22)]">
      <header className="flex items-center gap-2 border-b border-line bg-chrome px-3.5 py-2">
        <span className="font-semibold">{t('ast.title')}</span>
        {p.agent && <span className="min-w-0 truncate text-xs text-muted">{t('ast.via', { a: p.agent })}</span>}
        <button onClick={p.onSettings} className="ml-auto flex-none text-xs text-muted underline hover:text-ink">{t(p.auto ? 'ast.modeAuto' : 'ast.modeAsk')}</button>
        {chat.lines.length > 0 && !chat.busy && <button onClick={p.onNew} className="h-7 rounded-control border border-line bg-surface px-2 text-xs hover:bg-hover">{t('ast.new')}</button>}
        <button onClick={p.onClose} aria-label={t('ast.close')} className="grid h-7 w-7 place-items-center rounded-md text-muted hover:bg-hover hover:text-ink">✕</button>
      </header>
      {chat.lines.length > 0 && <Chat chat={chat} />}
      {chat.steps > 0 && !chat.busy && (
        <div className="flex items-center gap-2 border-t border-line px-3.5 py-2">
          <span className="min-w-0 flex-1 text-xs text-muted">{p.saved ? t('ast.saved') : t('ast.canSave', { n: chat.steps })}</span>
          {!p.saved && <button onClick={p.onSave} className={btn}>{t('ast.save')}</button>}
        </div>
      )}
      {chat.lines.length > 0 && !chat.busy && p.agent && <After spent={spentText(chat)} onRemember={p.onRemember} />}
      {!p.agent && <Notice text={t('ast.noAgent')} action={t('ast.openSettings')} onAction={p.onSettings} />}
      {p.agent && !p.agreed && <Notice text={p.direct ? t('ast.consentApi', { v: p.vendor }) : t('ast.consent', { a: p.agent, v: p.vendor })} action={t('ast.agree')} onAction={p.onAgree} primary />}
      {p.suggestions.length > 0 && !chat.busy && (
        <div className="flex flex-wrap items-center gap-1.5 border-t border-line px-3.5 py-2">
          <span className="text-xs text-muted">{t('ast.have')}</span>
          {p.suggestions.map((s) => (
            <button key={s.path} title={s.path} onClick={() => p.onRun(s)} className="flex h-7 max-w-[240px] items-center gap-1.5 rounded-control border border-line bg-field px-2 text-xs hover:bg-hover">
              <Play className="h-2.5 w-2.5 flex-none" /><span className="truncate">{s.name}</span>
            </button>
          ))}
        </div>
      )}
      {p.error && <div role="alert" className="border-t border-line px-3.5 py-2 text-danger-text">{p.error}</div>}
      {p.talk.now.next && <div className="border-t border-line px-3.5 py-2 text-xs text-muted">{t('vc.next', { s: p.talk.now.next })}</div>}
      {p.talk.now.phase !== '' && <div className="flex items-center border-t border-line px-3.5 py-2"><VoiceTalk {...p.talk} /></div>}
      <Composer {...p} ready={ready} />
    </section>
  );
}

function Chat({ chat }: { chat: AssistantState }) {
  const t = useT();
  const list = rows(chat.lines);
  const acting = chat.busy && !!chat.doing && list[list.length - 1]?.kind === 'do'; // dòng cuối chính là việc đang làm
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => { end.current?.scrollIntoView({ block: 'nearest' }); }, [chat]);
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-3.5 py-3" aria-live="polite">
      {list.map((r, i) => <ChatRow key={i} row={r} live={acting && i === list.length - 1} />)}
      {chat.busy && !acting && <span className="animate-pulse text-xs text-muted">{t(doingKey(chat))}</span>}
      <div ref={end} />
    </div>
  );
}

function ChatRow({ row, live }: { row: Row; live: boolean }) {
  const t = useT();
  switch (row.kind) {
    case 'user': return <p className="max-w-[85%] self-end rounded-lg bg-soft px-3 py-1.5 whitespace-pre-wrap [overflow-wrap:anywhere]">{row.text}</p>;
    case 'do': return <p className={`text-xs text-muted ${live ? 'animate-pulse' : ''}`}>{row.keys.map((k) => (k.n > 1 ? `${t(k.key)} ×${k.n}` : t(k.key))).join(' · ')}{live && '…'}</p>;
    case 'error': return <p className="text-danger-text [overflow-wrap:anywhere]">{row.text}</p>;
    case 'run': return <p className="text-xs text-muted">{t('ast.ran', { s: row.text })}</p>;
    default: return <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{row.text}</p>;
  }
}

// After – dưới cuộc trò chuyện vừa xong: đã dùng bao nhiêu, và chỗ người dùng tự ghi điều cần nhớ cho lần sau.
function After({ spent, onRemember }: { spent: string; onRemember: AssistantViewProps['onRemember'] }) {
  const t = useT();
  const [note, setNote] = useState<string | null>(null);
  const [kept, setKept] = useState(false);
  const keep = () => { if (note?.trim()) void onRemember(note).then((ok) => { if (ok) { setNote(null); setKept(true); } }); };
  return (
    <div className="flex min-h-10 items-center gap-2 border-t border-line px-3.5 py-1.5 text-xs text-muted">
      {note === null ? (
        <>
          <span className="min-w-0 flex-1 font-mono">{spent}</span>
          {kept && <span>{t('ast.kept')}</span>}
          <button onClick={() => { setNote(''); setKept(false); }} className="flex-none underline hover:text-ink">{t('ast.remember')}</button>
        </>
      ) : (
        <>
          <input autoFocus value={note} maxLength={200} onChange={(e) => setNote(e.target.value)} placeholder={t('ast.rememberPh')} aria-label={t('ast.remember')}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) keep(); if (e.key === 'Escape') { e.stopPropagation(); setNote(null); } }}
            className="h-8 min-w-0 flex-1 rounded-control border border-line bg-field px-2 text-[13px] text-ink outline-none focus:ring-focus" />
          <button onClick={keep} disabled={!note.trim()} className={`${btn} text-[13px] text-ink disabled:opacity-40`}>{t('ast.keep')}</button>
        </>
      )}
    </div>
  );
}

function Notice({ text, action, onAction, primary }: { text: string; action: string; onAction: () => void; primary?: boolean }) {
  return (
    <div className="flex items-center gap-3 border-t border-line px-3.5 py-2.5">
      <span className="min-w-0 flex-1 text-xs text-muted">{text}</span>
      <button onClick={onAction} className={primary ? 'btn-primary h-8 flex-none rounded-control px-3 font-semibold text-on-accent' : btn}>{action}</button>
    </div>
  );
}

function Composer({ chat, text, onText, onSend, onStop, talk, onMic, ready }: AssistantViewProps & { ready: boolean }) {
  const t = useT();
  const box = useRef<HTMLTextAreaElement>(null);
  useEffect(() => { box.current?.focus(); }, []);
  const empty = !text.trim();
  return (
    <div className="flex items-end gap-2 border-t border-line px-3.5 py-3">
      <textarea ref={box} value={text} rows={2} aria-label={t('ast.input')} disabled={chat.busy}
        placeholder={t(!ready ? 'ast.phInstant' : chat.canTalk ? 'ast.phMore' : 'ast.ph')} onChange={(e) => onText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing) return; // đang gõ bộ gõ tiếng Việt thì Enter chỉ chốt chữ
          e.preventDefault();
          if (!empty) onSend();
        }}
        className="min-w-0 flex-1 resize-none rounded-control border border-line bg-field px-2.5 py-1.5 outline-none focus:ring-focus disabled:opacity-60" />
      <button onClick={onMic} disabled={talk.now.phase !== '' && talk.now.phase !== 'fail'} aria-label={t('vc.mic')} title={t('vc.mic')}
        className="grid h-9 w-9 flex-none place-items-center rounded-control border border-line bg-surface text-muted hover:bg-hover hover:text-ink disabled:opacity-40"><Mic /></button>
      {chat.busy
        ? <button onClick={onStop} className="btn-danger-soft flex h-9 flex-none items-center gap-2 rounded-control px-3.5 font-semibold"><Stop className="h-2.5 w-2.5" />{t('mb.stop')}</button>
        : <button onClick={onSend} disabled={empty} className="btn-primary h-9 flex-none rounded-control px-4 font-semibold text-on-accent disabled:opacity-40">{t('ast.send')}</button>}
    </div>
  );
}
