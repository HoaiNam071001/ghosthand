// Màn #demo-assistant (bước 74): khung trợ lý ở các trạng thái + Cài đặt → AI → Trợ lý, dữ liệu giả, không cần Go.
import { useState } from 'react';
import AssistantView, { AssistantViewProps } from '../components/assistant/AssistantView';
import { AssistantForm, AssistantSettingsView } from '../components/settings/AssistantSettings';
import { VoiceForm, VoiceSettingsView } from '../components/settings/VoiceSettings';
import VoiceBar from '../components/voice/VoiceBar';
import { AssistantState, NO_CHAT } from '../flow/assistant';
import { NO_VOICE, VoiceState } from '../flow/voice';

const BUSY: AssistantState = { busy: true, doing: 'run_step', steps: 2, canTalk: false, lines: [
  { kind: 'user', text: 'mở trang báo cáo tháng này rồi tải file về' }, { kind: 'do', text: 'describe_screen', count: 2 }, { kind: 'do', text: 'run_step', count: 1 },
  { kind: 'say', text: 'Trang đã mở, mình đang tìm nút tải.' }, { kind: 'do', text: 'run_step', count: 1 },
] };
const DONE: AssistantState = { busy: false, steps: 5, tokens: 48_200, costUsd: 0.063, canTalk: true, lines: [...BUSY.lines, { kind: 'say', text: 'Đã tải file bao-cao-12.xlsx vào thư mục Tải về. Mình chưa mở file để kiểm nội dung.' }] };
const FAILED: AssistantState = { busy: false, steps: 0, canTalk: false, lines: [{ kind: 'user', text: 'gửi báo cáo cho Lan' }, { kind: 'error', text: 'app AI chưa đăng nhập – mở Terminal, chạy lệnh đó và đăng nhập một lần rồi thử lại' }] };
const no = () => {};
const talk = (now: VoiceState) => ({ now, onDone: no, onHold: no, onSend: no, onCancel: no });
const HEARD: VoiceState = { phase: 'review', level: 0, text: 'mở báo cáo tháng này rồi tải về' };

function Demo(p: Partial<AssistantViewProps>) {
  const [text, setText] = useState(p.text ?? '');
  return <AssistantView chat={NO_CHAT} agent="Claude Code" vendor="Anthropic" direct={false} agreed auto={false} suggestions={[]} error="" saved="" talk={talk(NO_VOICE)} onMic={no} onRun={no} onSend={no} onStop={no} onNew={no} onSave={no} onRemember={async () => true} onAgree={no} onSettings={no} onClose={no} {...p} text={text} onText={setText} />;
}

export default function DemoAssistant() {
  const [form, setForm] = useState<AssistantForm>({ agent: 'api', agreed: 'api:Anthropic', price: { in: 4, cached: 0.2, out: 20 }, taskUsd: 0.5, aliases: [{ name: 'mở mail', target: 'https://mail.example.com' }] });
  const [notes, setNotes] = useState(['Lan = lan@example.com trong Outlook']);
  const [voice, setVoice] = useState<VoiceForm>({ key: 'ralt', engine: 'api', baseUrl: 'http://localhost:8080/v1', stopWord: true });
  return (
    <div className="grid min-h-screen grid-cols-1 items-start gap-6 bg-bg p-6 text-[13px] text-ink lg:grid-cols-2">
      <div className="flex flex-col gap-4">
        <Demo agreed={false} />
        <Demo agent="Google · gemini-3.8-flash" vendor="Google" direct agreed={false} />
        <Demo text="báo cáo doanh thu tuần" suggestions={[{ name: 'Báo cáo doanh thu tuần', path: '/k/bao-cao.json' }]} />
        <Demo chat={{ ...BUSY }} talk={talk({ ...NO_VOICE, next: 'xong thì gửi cho Lan' })} />
        <Demo talk={{ ...talk({ phase: 'listen', level: 0.8 }), toggle: true }} />
        <VoiceBar {...talk({ phase: 'listen', level: 0.6 })} onOpen={no} />
        <VoiceBar {...talk({ phase: 'think', level: 0 })} onOpen={no} />
        <VoiceBar {...talk(HEARD)} onOpen={no} />
        <VoiceBar {...talk({ ...HEARD, text: 'xoá hết ảnh trong thư mục Tải về', hold: true, risk: 'xoá' })} onOpen={no} />
        <VoiceBar {...talk({ phase: 'fail', level: 0, error: 'không nghe thấy tiếng nói – kiểm tra micro đang chọn' })} onOpen={no} />
        <VoiceBar {...talk(NO_VOICE)} onOpen={no} />
      </div>
      <div className="flex flex-col gap-4">
        <Demo chat={DONE} auto />
        <Demo chat={FAILED} agent="" error="trợ lý đang làm việc trước – bấm Dừng nếu muốn giao việc khác" />
        <section className="flex flex-col gap-3 rounded-panel border border-line bg-surface p-4">
          <AssistantSettingsView agents={[{ id: 'claude', path: '/opt/homebrew/bin/claude' }]} use="claude" api={{ name: 'Anthropic', model: 'claude-opus-5-6', local: false }} today={{ in: 210_000, out: 9_400, usd: 0.41 }}
            level="ask" form={form} saved={false} onChange={(p) => setForm({ ...form, ...p })} onSave={no} onTry={async () => 'claude-opus-5-6'} notes={notes} onForget={(n) => setNotes(notes.filter((x) => x !== n))} />
        </section>
        <section className="flex flex-col gap-3 rounded-panel border border-line bg-surface p-4">
          <VoiceSettingsView info={{ settings: voice, keys: ['ralt', 'rcmd', 'f7', 'f12'], engine: voice.engine ?? 'apple', lang: voice.lang ?? 'vi', apple: true, dest: voice.engine === 'apple' ? 'Apple' : '', always: voice.engine === 'apple' ? 'en' : 'vi',
            perms: [{ id: 'microphone', name: 'Micro', state: 'unknown', note: '' }, { id: 'speechRecognition', name: 'Nhận giọng nói', state: 'denied', note: 'Bật ở System Settings.' }] }}
            secrets={['groq']} onChange={(p) => setVoice({ ...voice, ...p })} onGrant={no} onTrySay={no} />
        </section>
      </div>
    </div>
  );
}
