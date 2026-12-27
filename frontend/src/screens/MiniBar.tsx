// Thanh mini khi đang chạy (design v2, artboard MiniBar) – cửa sổ nhỏ always-on-top, 540×96 (window.go)
import { tr, useT } from '../i18n';
import { useEffect, useReducer, useState } from 'react';
import { HoldPause, PauseScript, ResumeScript, StepScript, StopScript } from '../../wailsjs/go/app/App';
import { Quit } from '../../wailsjs/runtime/runtime';
import { AiLevel } from '../aiLevel';
import { Pause, Play, Stop, StepIcon, StepIconName, StepOver } from '../components/icons';
import { AiChip, AiLevelRow } from '../components/minibar/AiChip';
import { useAssistant } from '../assistantStore';
import { doingKey, lastWords } from '../flow/assistant';
import { useAiLevel, useAiVideo, useCaptureDot } from '../components/minibar/hooks';
import { elapsedNow, fmtElapsed, Progress, useEngine } from '../engineStore';
import { RecordBarView } from '../components/minibar/RecordBar';
import { stopRecording, useRecording, useScript } from '../store';
import { inWails, setWindowMode } from '../windowMode';
import { counterText, progressNode, progressSteps } from '../flow/progress';
import { runTitle } from '../flow/runState';
import { AskView } from '../components/ask/AskView';
import { answerAsk, useUserAsk } from '../userAsk';
import VoiceBar from '../components/voice/VoiceBar';
import { cancelVoice, closeVoiceBar, holdVoice, sendVoice, stopVoice, useVoice } from '../voiceStore';

// Số mẫu khi xem trên trình duyệt (#minibar)
const sample: Progress = {
  loop: 4, loops: 10, step: 3, total: 6, nodeId: '11', ref: 'n11', clicks: 142, elapsedMs: 86_000, paused: false,
  from: { ref: 'n10', port: 'next' }, counter: { ref: 'n10', count: 3, max: 5 },
};
const R = 22;
const CIRC = 2 * Math.PI * R;

export default function MiniBar() {
  const rec = useRecording();
  const ask = useUserAsk();
  const voice = useVoice();
  if (rec) return <RecordBar since={rec.since} />;
  // đang nói (75): lấy chỗ của thanh chạy cho tới khi câu được gửi; lượt đang chạy thì phím F8 vẫn dừng được
  if (!ask && (voice.now.phase !== '' || voice.bar)) {
    return <VoiceBar now={voice.now} toggle={voice.toggle} onDone={stopVoice} onHold={holdVoice} onSend={sendVoice} onCancel={cancelVoice} onOpen={closeVoiceBar} />;
  }
  // node Hỏi người dùng (56 D1): cửa sổ đã nở cao (askapi.go) – thẻ hỏi dưới thanh
  return ask ? <div className="flex flex-col gap-2"><RunBar /><AskView ask={ask} onAnswer={answerAsk} /></div> : <RunBar />;
}

function RecordBar({ since }: { since: number }) {
  const [, tick] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    const id = setInterval(tick, 500);
    return () => clearInterval(id);
  }, []);
  return <RecordBarView elapsed={fmtElapsed(Date.now() - since)} onStop={stopRecording} />;
}

function RunBar() {
  const t = useT();
  const engine = useEngine();
  const { steps } = useScript();
  const p = engine.progress ?? (inWails ? null : sample);
  const running = engine.running || !inWails;
  const paused = !!p?.paused;
  const counting = engine.countdown > 0;

  // Vẽ lại mỗi 0,5 giây để đồng hồ chạy giữa các lần Go báo tiến độ.
  const [, tick] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    const id = setInterval(tick, 500);
    return () => clearInterval(id);
  }, []);

  const elapsed = inWails ? elapsedNow(engine) : sample.elapsedMs;
  // Đang chờ ảnh / pixel: vòng tiến độ theo thời gian chờ (thời gian tính tiếp giữa 2 lần Go báo).
  const w = p?.wait;
  const waitNow = w ? Math.min(w.elapsedMs + (p!.paused ? 0 : Date.now() - engine.receivedAt), w.timeoutMs) : 0;
  // Vô hạn vòng: vòng tiến độ chỉ theo bước trong vòng hiện tại.
  const progress = w ? (w.timeoutMs > 0 ? waitNow / w.timeoutMs : 0) : !p || p.total === 0 ? 0
    : p.loops > 0 ? ((p.loop - 1) * p.total + p.step) / (p.loops * p.total)
    : p.step / p.total;
  const cur = p?.nodeId ? steps.find((s) => s.id === p.nodeId) : undefined;
  const capturing = useCaptureDot();
  const video = useAiVideo();
  const ai = useAiLevel(inWails && running && engine.source === 'ai');

  // Trợ lý (74): giữa hai thao tác không có lượt chạy nào nhưng việc chưa xong – thanh vẫn phải nói đang làm gì và cho dừng.
  const { chat, last } = useAssistant();
  const said = !running && last ? lastWords(chat) : '';

  const stop = () => {
    if (running || chat.busy) StopScript();
    setWindowMode('main');
  };

  return (
    <MiniBarView progress={progress} paused={paused} countdown={engine.countdown} icon={cur?.type ?? 'click'}
      title={!running && chat.busy ? t('ast.mbThink', { d: t(doingKey(chat)).toLowerCase() })
        : !running && said && !engine.lastError ? t('ast.mbDone')
        : !running ? (engine.lastError ? t('mb.err', { e: engine.lastError }) : engine.source === 'user' ? t('mb.notRun') : t('mb.finished'))
        : counting ? t('mb.startIn', { n: engine.countdown })
        : !p ? t('mb.starting')
        : runTitle(p, waitNow, Date.now())}
      lines={said ? [said] : [
        ...(p?.nodeId ? [progressNode(p, engine.foreign ? progressSteps(p) : steps)] : []),
        ...(p?.counter || p?.retry || (w && (w.kind === 'image' || w.kind === 'pixel'))
          ? [[p.counter && counterText(p.counter), p.retry && t('mb.retry', { a: p.retry, b: p.retries ?? 0 }), w && (w.kind === 'image' || w.kind === 'pixel') && t('mb.best', { n: w.best ?? 0 })].filter(Boolean).join('   ')] : []),
        t('mb.loop', { a: p?.loop ?? 0, b: p && p.loops > 0 ? p.loops : '∞', c: p?.clicks ?? 0, t: fmtElapsed(elapsed) }),
        ...(engine.preset ? [t('mb.preset', { p: engine.preset })] : [])]}
      canPause={running && !counting} onPause={() => (paused ? ResumeScript() : PauseScript())} onStop={stop}
      onStep={paused && p?.break ? () => StepScript() : undefined} onHold={paused && p?.pausedBy === 'touch' && p.resumeAt ? () => HoldPause() : undefined} onClose={inWails ? Quit : undefined} ai={ai} capturing={capturing} video={video} idle={!running && !chat.busy} />
  );
}

// Phần hiển thị (dùng chung với #demo-minibar). progress: 0..1 – vòng tiến độ (đang chờ ảnh: theo thời gian chờ);
// title: việc đang làm (flow/runState.ts); lines: 1–3 dòng mono (node đang chạy, lượt / thử lại / khớp nhất, vòng / click / thời gian).
// onStep: đang dừng vì debug – hiện nút chạy node kế (F10); nút Tiếp tục chạy tới điểm dừng sau.
// onHold: đang nhường và sắp tự chạy tiếp – nút Giữ dừng. Muốn bấm Tạm dừng phải dời chuột, dời chuột đã làm app nhường nên nút kia
// đã thành ▶: thiếu nút này thì bấm "dừng" lại hoá chạy tiếp.
// capturing: AI vừa chụp / đọc màn hình – chấm đỏ cạnh tiêu đề.
// video: app đang quay lại màn hình (76 C7) – nhãn phải luôn thấy trong lúc quay.
// ai: lượt do AI chạy – chip mức AI cạnh tiêu đề, bấm thì hàng chọn mức thay cho các dòng chữ.
// idle: không chạy (lần chạy từ ngoài đã xong, thanh mini giữ lại) – nút Dừng thành Mở app.
export function MiniBarView({ title, lines, icon, progress, paused, countdown, canPause, onPause, onStop, onStep, onHold, onClose, ai, aiOpen = false, capturing = false, video = false, idle = false }: {
  title: string; lines: string[]; icon: StepIconName; progress: number; paused: boolean; countdown: number;
  canPause: boolean; onPause: () => void; onStop: () => void; onStep?: () => void; onHold?: () => void; onClose?: () => void;
  ai?: { level: AiLevel; onLevel: (l: AiLevel) => void }; aiOpen?: boolean; capturing?: boolean; video?: boolean; idle?: boolean;
}) {
  const t = useT();
  const counting = countdown > 0;
  const [open, setOpen] = useState(aiOpen);
  return (
    <div className="drag flex h-[96px] w-[540px] items-center gap-3.5 overflow-hidden rounded-hud border border-line bg-surface pr-3.5 pl-4 text-ink">
      <div className="relative h-[50px] w-[50px] flex-none">
        <svg width="50" height="50" viewBox="0 0 50 50" aria-hidden>
          <defs>
            <linearGradient id="ring" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0" stopColor="var(--c-accent)" /><stop offset="1" stopColor="var(--c-accent)" stopOpacity=".35" />
            </linearGradient>
          </defs>
          <circle cx="25" cy="25" r={R} fill="none" stroke="var(--c-soft)" strokeWidth="3.5" />
          <circle cx="25" cy="25" r={R} fill="none" stroke="url(#ring)" strokeWidth="3.5" strokeLinecap="round"
            strokeDasharray={`${(progress * CIRC).toFixed(1)} ${CIRC.toFixed(1)}`} transform="rotate(-90 25 25)" />
        </svg>
        <span className={`absolute inset-2.5 grid place-items-center rounded-full ${paused || counting ? 'bg-soft text-muted' : 'bg-accent-soft text-accent-text'}`}>
          {counting ? <span className="font-mono text-[13px] font-semibold">{countdown}</span>
            : paused ? <Pause className="h-3.5 w-3.5" />
            : <StepIcon type={icon} className="h-[15px] w-[15px]" />}
        </span>
        {video && <span title={t('mb.videoTip')} className="absolute top-full left-1/2 mt-0.5 flex -translate-x-1/2 items-center gap-1 text-[10px] leading-3 font-semibold whitespace-nowrap text-danger-text"><span className="h-1.5 w-1.5 rounded-full bg-danger" />{t('mb.video')}</span>}
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
        <div className="flex min-w-0 items-center gap-2">
          <span className="truncate font-semibold">{title}</span>
          {capturing && <span className="h-2 w-2 flex-none animate-pulse rounded-full bg-danger" role="status" aria-label={t('mb.aiShotL')} title={t('mb.aiShot')} />}
          {ai && <AiChip level={ai.level} open={open} onToggle={() => setOpen(!open)} />}
        </div>
        {ai && open ? <AiLevelRow level={ai.level} onLevel={(l) => { ai.onLevel(l); setOpen(false); }} />
          : lines.map((l) => <span key={l} className="whitespace-pre font-mono text-xs text-muted">{l}</span>)}
      </div>
      {onStep && (
        <button aria-label={t('mb.stepL')} title={t('mb.stepTip')} onClick={onStep}
          className="grid h-11 w-11 place-items-center rounded-[9px] border border-line bg-surface hover:bg-hover"><StepOver /></button>
      )}
      {onHold && (
        <button aria-label={t('mb.hold')} title={t('mb.holdTip')} onClick={onHold}
          className="grid h-11 w-11 place-items-center rounded-[9px] border border-line bg-surface hover:bg-hover"><Pause className="h-3.5 w-3.5" /></button>
      )}
      <button aria-label={paused ? t('mb.resume') : t('mb.pause')} title={onStep ? t('mb.toBp') : undefined} disabled={!canPause} onClick={onPause}
        className="grid h-11 w-11 place-items-center rounded-[9px] border border-line bg-surface hover:bg-hover disabled:opacity-40">
        {paused ? <Play className="h-3.5 w-3.5" /> : <Pause className="h-3.5 w-3.5" />}
      </button>
      {idle ? (
        <>
          <button onClick={onStop} className="flex h-11 items-center rounded-[9px] border border-line bg-surface px-3.5 font-semibold hover:bg-hover">{t('mb.openApp')}</button>
          <button aria-label={t('mb.close')} title={t('mb.closeTip')} onClick={onClose}
            className="grid h-11 w-11 flex-none place-items-center rounded-[9px] text-muted hover:bg-hover hover:text-ink">
            <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden><path d="M2 2l10 10M12 2L2 12" /></svg>
          </button>
        </>
      ) : (
        <button onClick={onStop} className="btn-danger-soft flex h-11 items-center gap-2 rounded-[9px] px-3.5 font-semibold">
          <Stop className="h-2.5 w-2.5" />{t('mb.stop')} <span className="font-mono text-[11px] font-normal opacity-75">F8</span>
        </button>
      )}
    </div>
  );
}
