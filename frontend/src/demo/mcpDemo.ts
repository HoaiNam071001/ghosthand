// Dữ liệu giả cho màn #demo-mcp (bước 55 M8) – không cần Go.
import { app, doctor, mcphost, mcplib } from '../../wailsjs/go/models';

export const DEMO_SERVERS = [
  { id: 's1', name: 'Filesystem', kind: 'stdio', command: 'npx', args: ['-y', '@modelcontextprotocol/server-filesystem', '/Users/ban/Documents'], enabled: true,
    status: { state: 'ok', tools: [{ name: 'read_text_file' }, { name: 'write_file' }, { name: 'list_directory' }], at: 0 } },
  { id: 's2', name: 'GitHub', kind: 'http', url: 'https://api.githubcopilot.com/mcp/', headers: { Authorization: 'Bearer {{secret.github_token}}' }, enabled: true,
    status: { state: 'error', code: 'connect', err: 'không nối được: 401 Unauthorized', at: 0 } },
  { id: 's3', name: 'Fetch', kind: 'stdio', command: 'uvx', args: ['mcp-server-fetch'], enabled: false, status: { state: 'idle' } },
].map((s) => app.MCPServerView.createFrom(s));

export const DEMO_LIBRARY = [
  { id: 'filesystem', group: 'Tệp & tài liệu', name: 'Filesystem', desc: 'Đọc / ghi / tìm file trong thư mục bạn cho phép (server mẫu chính thức).', kind: 'stdio', command: 'npx',
    args: ['-y', '@modelcontextprotocol/server-filesystem', '${dir}'], params: [{ key: 'dir', label: 'Thư mục được phép', placeholder: '/Users/ban/Documents' }],
    warn: 'Tool ghi / xoá file chỉ trong thư mục đã chọn; app hỏi trước mỗi lần.', available: true },
  { id: 'fetch', group: 'Web & tìm kiếm', name: 'Fetch', desc: 'Tải trang web về dạng chữ / Markdown.', kind: 'stdio', command: 'uvx', args: ['mcp-server-fetch'], available: false,
    installHint: 'Cần uv (https://docs.astral.sh/uv) – cài xong mở lại Ghosthand.' },
  { id: 'github', group: 'Dữ liệu & công việc', name: 'GitHub', desc: 'Repo, issue, pull request qua server GitHub chính thức (từ xa).', kind: 'http', url: 'https://api.githubcopilot.com/mcp/',
    secrets: ['github_token'], available: true, thirdParty: false },
  { id: 'brave-search', group: 'Web & tìm kiếm', name: 'Brave Search', desc: 'Tìm web / tin tức / ảnh / địa điểm qua Brave.', kind: 'stdio', command: 'npx',
    args: ['-y', '@brave/brave-search-mcp-server'], env: { BRAVE_API_KEY: '{{secret.brave_api_key}}' }, secrets: ['brave_api_key'], available: true },
].map((e) => mcplib.Entry.createFrom(e));

export const DEMO_SCHEMA = {
  type: 'object', required: ['path'],
  properties: {
    path: { type: 'string', description: 'Đường dẫn file cần đọc' },
    head: { type: 'integer', description: 'Chỉ đọc N dòng đầu' },
    encoding: { type: 'string', enum: ['utf-8', 'utf-16'] },
    follow: { type: 'boolean' },
    tags: { type: 'array', items: { type: 'string' } },
    options: { type: 'object' },
  },
};

export const DEMO_HOSTS = [
  { id: 'claude-desktop', name: 'Claude Desktop', path: '/Users/ban/Library/Application Support/Claude/claude_desktop_config.json', state: 'ok' },
  { id: 'claude-code', name: 'Claude Code', path: '/Users/ban/.claude.json', state: 'none' },
  { id: 'cursor', name: 'Cursor', path: '/Users/ban/.cursor/mcp.json', state: 'missing', target: '/Users/ban/Downloads/Ghosthand.app/Contents/MacOS/ghosthand' },
  { id: 'codex', name: 'Codex', path: '/Users/ban/.codex/config.toml', state: 'other', target: 'http://127.0.0.1:47800/mcp' },
  { id: 'gemini', name: 'Gemini CLI', path: '/Users/ban/.gemini/settings.json', state: 'manual', reason: 'không phải JSON thuần (hỏng hoặc có ghi chú)',
    snippet: '{\n  "mcpServers": {\n    "ghosthand": {\n      "command": "/Applications/Ghosthand.app/Contents/MacOS/ghosthand",\n      "args": ["--mcp"]\n    }\n  }\n}' },
  { id: 'opencode', name: 'OpenCode', path: '', state: 'absent' },
  { id: 'copilot', name: 'GitHub Copilot CLI', path: '', state: 'absent' },
].map((h) => mcphost.Info.createFrom(h));

export const DEMO_CHECKS = [
  { id: 'perm.accessibility', name: 'Trợ năng (Accessibility)', state: 'ok', ms: 1 },
  { id: 'capture', name: 'Chụp màn hình', state: 'fail', msg: 'ảnh chụp đen hoàn toàn', ms: 120,
    fix: 'mở khoá màn hình; vẫn đen thì tắt rồi bật lại quyền Ghi màn hình cho Ghosthand, sau đó mở lại app' },
  { id: 'ocr', name: 'Đọc chữ (OCR)', state: 'ok', ms: 210 },
  { id: 'mcp', name: 'MCP cho AI', state: 'skip', msg: 'đang tắt trong Cài đặt', ms: 0 },
  { id: 'update', name: 'Phiên bản', state: 'warn', msg: 'có bản mới 1.4.0', fix: 'Cài đặt → Giới thiệu → Cập nhật', ms: 640 },
].map((c) => doctor.Check.createFrom(c));
