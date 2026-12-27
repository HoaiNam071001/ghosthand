// Chữ hiển thị của trợ lý trong app (bước 74) – thuần, không Wails. Khớp internal/assistant State / Line.
import type { MsgKey } from '../i18n/vi';

export type AssistantLine = { kind: string; text: string; count?: number };
export type AssistantState = { busy: boolean; doing?: string; lines: AssistantLine[]; steps: number; costUsd?: number; tokens?: number; canTalk: boolean };
export const NO_CHAT: AssistantState = { busy: false, lines: [], steps: 0, canTalk: false };

const TOOLS: Record<string, MsgKey> = {
  run_step: 'ast.do.act', run_script: 'ast.do.run', wait_run: 'ast.do.wait', stop_run: 'ast.do.stop', describe_screen: 'ast.do.look', screenshot: 'ast.do.look',
  screen_changes: 'ast.do.look', list_windows: 'ast.do.look', suggest_selector: 'ast.do.find', get_step_types: 'ast.do.read', draft: 'ast.do.read', list_scripts: 'ast.do.read', find_on_screen: 'ast.do.find',
};

// toolKey – tool trợ lý vừa gọi thành việc người dùng hiểu được.
export const toolKey = (tool: string): MsgKey => TOOLS[tool] ?? 'ast.do.other';

// doingKey – dòng trạng thái lúc bận.
export const doingKey = (s: AssistantState): MsgKey => (s.doing ? toolKey(s.doing) : 'ast.thinking');

export type Row = { kind: 'user' | 'say' | 'error' | 'run'; text: string } | { kind: 'do'; keys: { key: MsgKey; n: number }[] };

// rows gộp các việc liền nhau thành một dòng ("nhìn màn hình ×3 · thao tác ×2") để khung trò chuyện chỉ còn lời nói.
export function rows(lines: AssistantLine[]): Row[] {
  const out: Row[] = [];
  for (const l of lines) {
    if (l.kind !== 'do') {
      out.push({ kind: l.kind as 'say', text: l.text });
      continue;
    }
    let last = out[out.length - 1];
    if (last?.kind !== 'do') out.push(last = { kind: 'do', keys: [] });
    const key = toolKey(l.text);
    const seen = last.keys.find((k) => k.key === key);
    if (seen) seen.n += l.count ?? 1;
    else last.keys.push({ key, n: l.count ?? 1 });
  }
  return out;
}

// lastWords – câu cuối của trợ lý (hoặc lỗi) cho thanh mini, cắt một dòng.
export function lastWords(s: AssistantState, max = 58): string {
  const l = [...s.lines].reverse().find((x) => x.kind === 'say' || x.kind === 'error');
  const text = (l?.text ?? '').replace(/\s+/g, ' ').trim();
  return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

export const AGENT_API = 'api'; // không mượn app AI: gọi thẳng nhà cung cấp ở Hỏi AI (store.AgentAPI)
export const VENDOR: Record<string, string> = { claude: 'Anthropic', codex: 'OpenAI' };
export const AGENT_NAME: Record<string, string> = { claude: 'Claude Code', codex: 'Codex' };

export type AssistantApi = { name: string; model: string; local: boolean; error?: string };

// brainName – tên bộ não đang dùng để hiện ở đầu khung và câu xin đồng ý.
export const brainName = (use: string, api?: AssistantApi): string =>
  (use === AGENT_API ? [api?.name, api?.model].filter(Boolean).join(' · ') : AGENT_NAME[use] ?? use);

// agreedName – mã đồng ý đã lưu ("claude", "api:Anthropic") thành tên hãng nhận nội dung màn hình.
export const agreedName = (id: string): string => (id.startsWith(`${AGENT_API}:`) ? id.slice(AGENT_API.length + 1) : `${AGENT_NAME[id] ?? id} (${VENDOR[id] ?? '?'})`);

// spentText – "12,3k token · ≈ $0.04"; '' = chưa dùng gì đo được.
export function spentText(s: { tokens?: number; costUsd?: number }): string {
  const n = s.tokens ?? 0;
  const parts = [];
  if (n > 0) parts.push(`${n < 1000 ? n : `${(n / 1000).toFixed(n < 100_000 ? 1 : 0)}k`} token`);
  if (s.costUsd) parts.push(`≈ $${s.costUsd < 0.01 ? s.costUsd.toFixed(4) : s.costUsd.toFixed(2)}`);
  return parts.join(' · ');
}

// parseMoney – "2", "0,5", "0.20" → số; '' = 0; gõ dở / sai = null.
export function parseMoney(text: string): number | null {
  const t = text.trim().replace(',', '.');
  if (!t) return 0;
  return /^\d+(\.\d*)?$|^\.\d+$/.test(t) ? Number(t) : null;
}
