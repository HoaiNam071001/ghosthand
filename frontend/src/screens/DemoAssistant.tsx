// Màn #demo-assistant (bước 74): khung trợ lý ở các trạng thái + Cài đặt → AI → Trợ lý, dữ liệu giả, không cần Go.
import { useState } from 'react';
import AssistantView, { AssistantViewProps } from '../components/assistant/AssistantView';
import { AssistantForm, AssistantSettingsView } from '../components/settings/AssistantSettings';
import { AssistantState, NO_CHAT } from '../flow/assistant';

const BUSY: AssistantState = { busy: true, doing: 'run_step', steps: 2, canTalk: false, lines: [
  { kind: 'user', text: 'mở trang báo cáo tháng này rồi tải file về' }, { kind: 'do', text: 'describe_screen', count: 2 }, { kind: 'do', text: 'run_step', count: 1 },
  { kind: 'say', text: 'Trang đã mở, mình đang tìm nút tải.' }, { kind: 'do', text: 'run_step', count: 1 },
] };
const DONE: AssistantState = { busy: false, steps: 5, canTalk: true, lines: [...BUSY.lines, { kind: 'say', text: 'Đã tải file bao-cao-12.xlsx vào thư mục Tải về. Mình chưa mở file để kiểm nội dung.' }] };
const FAILED: AssistantState = { busy: false, steps: 0, canTalk: false, lines: [{ kind: 'user', text: 'gửi báo cáo cho Lan' }, { kind: 'error', text: 'app AI chưa đăng nhập – mở Terminal, chạy lệnh đó và đăng nhập một lần rồi thử lại' }] };
const no = () => {};

function Demo(p: Partial<AssistantViewProps>) {
  const [text, setText] = useState(p.text ?? '');
  return <AssistantView chat={NO_CHAT} agent="claude" agreed auto={false} suggestions={[]} error="" saved="" onRun={no} onSend={no} onStop={no} onNew={no} onSave={no} onAgree={no} onSettings={no} onClose={no} {...p} text={text} onText={setText} />;
}

export default function DemoAssistant() {
  const [form, setForm] = useState<AssistantForm>({ agreed: 'claude', aliases: [{ name: 'mở mail', target: 'https://mail.example.com' }] });
  return (
    <div className="grid min-h-screen grid-cols-1 items-start gap-6 bg-bg p-6 text-[13px] text-ink lg:grid-cols-2">
      <div className="flex flex-col gap-4">
        <Demo agreed={false} />
        <Demo text="báo cáo doanh thu tuần" suggestions={[{ name: 'Báo cáo doanh thu tuần', path: '/k/bao-cao.json' }]} />
        <Demo chat={BUSY} />
      </div>
      <div className="flex flex-col gap-4">
        <Demo chat={DONE} auto />
        <Demo chat={FAILED} agent="" error="trợ lý đang làm việc trước – bấm Dừng nếu muốn giao việc khác" />
        <section className="flex flex-col gap-3 rounded-panel border border-line bg-surface p-4">
          <AssistantSettingsView agents={[{ id: 'claude', path: '/opt/homebrew/bin/claude' }]} level="ask" form={form} saved={false} onChange={(p) => setForm({ ...form, ...p })} onSave={no} />
        </section>
      </div>
    </div>
  );
}
