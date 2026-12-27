// Chữ hiển thị của trợ lý trong app (bước 74) – thuần, không Wails. Khớp internal/assistant State / Line.
import type { MsgKey } from '../i18n/vi';

export type AssistantLine = { kind: string; text: string; count?: number };
export type AssistantState = { busy: boolean; doing?: string; lines: AssistantLine[]; steps: number; costUsd?: number; canTalk: boolean };
export const NO_CHAT: AssistantState = { busy: false, lines: [], steps: 0, canTalk: false };

const TOOLS: Record<string, MsgKey> = {
  run_step: 'ast.do.act', run_script: 'ast.do.run', wait_run: 'ast.do.wait', stop_run: 'ast.do.stop', describe_screen: 'ast.do.look', screenshot: 'ast.do.look',
  screen_changes: 'ast.do.look', list_windows: 'ast.do.look', suggest_selector: 'ast.do.find', get_step_types: 'ast.do.read', draft: 'ast.do.read', list_scripts: 'ast.do.read',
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

export const VENDOR: Record<string, string> = { claude: 'Anthropic', codex: 'OpenAI' };
export const AGENT_NAME: Record<string, string> = { claude: 'Claude Code', codex: 'Codex' };
