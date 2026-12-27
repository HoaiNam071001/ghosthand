// Dữ liệu giả của #demo-policy (bước 70).
import type { AppInfo } from '../flow/app';
import type { AppRule, Rules } from '../components/settings/aiPolicy';
import type { UserAsk } from '../userAsk';

export const DEMO_CLASSES = ['click', 'drag', 'scroll', 'key', 'text', 'open', 'window', 'clipboard', 'file', 'shell', 'url', 'mcp', 'system'];
export const DEMO_PRIVATE: AppRule[] = [{ id: 'com.1password.1password', name: '1Password' }, { id: 'com.apple.MobileSMS', name: 'Messages' }];
export const DEMO_APPS: AppInfo[] = [{ name: 'Safari', id: 'com.apple.Safari', pid: 11, windows: 2 }, { name: 'Notes', id: 'com.apple.Notes', pid: 12, windows: 1 }];
export const DEMO_RULES: Rules = { denyApps: [{ id: 'com.apple.mail', name: 'Mail' }], hideApps: [DEMO_PRIVATE[0]], denyHosts: ['bank.vn'], ask: ['shell'], deny: ['system'] };

const shot = `data:image/svg+xml,${encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="320" height="120"><rect width="320" height="120" fill="#e8ebf0"/><rect x="85" y="38" width="150" height="44" rx="8" fill="#2f6fed"/><text x="160" y="66" font-family="sans-serif" font-size="17" fill="#fff" text-anchor="middle">Thanh toán</text></svg>')}`;

export const DEMO_ASKS: UserAsk[] = [
  { id: '1', ref: 'n4', kind: 'approve', class: 'click', message: 'Bấm chuột “Thanh toán” trong Safari', label: 'Thanh toán', app: 'Safari', host: 'cuahang.vn', risky: true, rule: 'thao tác hậu quả lớn', shot, canRemember: true },
  { id: '2', ref: 'n5', kind: 'approve', class: 'shell', message: 'Chạy lệnh', rule: 'luôn hỏi loại thao tác shell', chars: 41, preview: 'rm -rf ~/Downloads/tam && open ~/Downloads', canRemember: true },
  { id: '3', ref: 'n6', kind: 'approve', class: 'text', message: 'Gõ chữ trong Notes', app: 'Notes', window: 'Ghi chú mới', secret: true, risky: true, chars: 12, preview: '••••••' },
];
