// Công tắc AI 5 mức (bước 31b, 73): Tắt = tắt MCP; Chỉ soạn / Hướng dẫn / Hỏi / Tự chạy = MCPSettings.run (khớp store.AIRun* trong Go).
// Dùng chung Cài đặt (AiRunSettings) và chip AI trên thanh mini.
import { tr } from './i18n/lang';
export type RunMode = 'edit' | 'guide' | 'ask' | 'auto';
export type AiLevel = 'off' | RunMode;
type Mcp = { enabled: boolean; run?: string };

export const AI_LEVELS: { id: AiLevel; label: string }[] = [
  { id: 'off', get label() { return tr('ail.0'); } },
  { id: 'edit', get label() { return tr('ail.1'); } },
  { id: 'guide', get label() { return tr('ail.guide'); } },
  { id: 'ask', get label() { return tr('ail.2'); } },
  { id: 'auto', get label() { return tr('ail.3'); } },
];

// runMode – mức chạy khi MCP bật; giá trị lạ / trống = hỏi (mặc định của Go).
export const runMode = (m: Mcp): RunMode => (m.run === 'edit' || m.run === 'guide' || m.run === 'auto' ? m.run : 'ask');

export const aiLevel = (m: Mcp): AiLevel => (m.enabled ? runMode(m) : 'off');

// withLevel – cài đặt MCP sau khi chọn mức l (Tắt giữ nguyên run để bật lại về mức cũ).
export const withLevel = <T extends Mcp>(m: T, l: AiLevel): T => (l === 'off' ? { ...m, enabled: false } : { ...m, enabled: true, run: l });

export const levelLabel = (l: AiLevel) => AI_LEVELS.find((x) => x.id === l)!.label;

