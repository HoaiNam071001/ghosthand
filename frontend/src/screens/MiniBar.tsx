// Thanh mini khi đang chạy (design v2, artboard MiniBar) – cửa sổ nhỏ always-on-top, 320×36 thu gọn / 540×96 mở (window.go)
import { tr, useT } from '../i18n';
import { useEffect, useReducer } from 'react';
import { HoldPause, PauseScript, ResumeScript, SetMiniBarSlim, StepScript, StopScript } from '../../wailsjs/go/app/App';
import { Quit } from '../../wailsjs/runtime/runtime';
import { MiniBarView } from '../components/minibar/MiniBarView';
import { usePersistedFlag } from '../usePersistedFlag';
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

export default function MiniBar() {
  const rec = useRecording();
  const ask = useUserAsk();
  const voice = useVoice();
  // Thanh chạy mặc định thu gọn 1 dòng (nhớ lựa chọn), thanh ghi luôn gọn, thanh nói cần cỡ đủ. Một chỗ duy nhất gọi Go:
  // nhiều chỗ bật / tắt nối nhau thì các lời gọi Wails có thể tới sai thứ tự.
  const [open, toggleOpen] = usePersistedFlag('ghosthand.minibar.open');
  const talking = !ask && (voice.now.phase !== '' || voice.bar);
  const slim = !!rec || (!talking && !open);
  useEffect(() => {
    if (inWails) SetMiniBarSlim(slim);
  }, [slim]);
  if (rec) return <RecordBar since={rec.since} />;
  // đang nói (75): lấy chỗ của thanh chạy cho tới khi câu được gửi; lượt đang chạy thì phím F8 vẫn dừng được
  if (talking) {
    return <VoiceBar now={voice.now} toggle={voice.toggle} onDone={stopVoice} onHold={holdVoice} onSend={sendVoice} onCancel={cancelVoice} onOpen={closeVoiceBar} />;
  }
  // node Hỏi người dùng (56 D1): cửa sổ đã nở cao (askapi.go) – thẻ hỏi dưới thanh
  const bar = <RunBar open={open} onToggle={toggleOpen} />;
  return ask ? <div className="flex flex-col gap-2">{bar}<AskView ask={ask} onAnswer={answerAsk} /></div> : bar;
}

function RecordBar({ since }: { since: number }) {
  const [, tick] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    const id = setInterval(tick, 500);
    return () => clearInterval(id);
  }, []);
  return <RecordBarView elapsed={fmtElapsed(Date.now() - since)} onStop={stopRecording} />;
}

function RunBar({ open, onToggle }: { open: boolean; onToggle: () => void }) {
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
      onStep={paused && p?.break ? () => StepScript() : undefined} onHold={paused && p?.pausedBy === 'touch' && p.resumeAt ? () => HoldPause() : undefined} onClose={inWails ? Quit : undefined} open={open} onToggle={onToggle} ai={ai} capturing={capturing} video={video} idle={!running && !chat.busy} />
  );
}
