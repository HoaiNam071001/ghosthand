// Dòng thời gian giả của AI cho #demo-runtree?view=ai (76 C6).
import type { AiEvent } from '../flow/aiLog';

const at = (s: number) => new Date(2026, 11, 27, 14, 5, s).toISOString();
const list: Omit<AiEvent, 'seq'>[] = [
  { kind: 'start', at: at(0), runId: 'r1', script: 'Thử bước' },
  { kind: 'node', at: at(1), runId: 'r1', ref: 'n1', type: 'open', what: 'mail.google.com', status: 'success', ms: 900 },
  { kind: 'end', at: at(2), runId: 'r1', status: 'success' },
  { kind: 'start', at: at(10), runId: 'r2', script: 'Trả lời khách' },
  { kind: 'node', at: at(12), runId: 'r2', ref: 'n1', type: 'clickImage', what: 'Trả lời', status: 'success', ms: 700, effect: { verdict: 'seen', by: ['pixels'] }, clip: { before: 'a', after: 'b', x: 50, y: 55 } },
  { kind: 'node', at: at(15), runId: 'r2', ref: 'n2', type: 'type', status: 'success', ms: 1200, chars: 84 },
  { kind: 'ask', at: at(18), runId: 'r2', what: 'Bấm “Gửi” trong Google Chrome' },
  { kind: 'resume', at: at(24), runId: 'r2' },
  { kind: 'pause', at: at(25), runId: 'r2', by: 'mouse' },
  { kind: 'resume', at: at(31), runId: 'r2' },
  { kind: 'node', at: at(33), runId: 'r2', ref: 'n3', type: 'clickImage', name: 'Gửi thư', what: 'Gửi', status: 'fail', code: 'policy_denied', msg: 'bạn không cho AI làm việc này', ms: 6100 },
  { kind: 'end', at: at(33), runId: 'r2', status: 'fail' },
];
export const DEMO_AI_EVENTS: AiEvent[] = list.map((e, i) => ({ ...e, seq: i + 1 }));

const shot = (fill: string, label: string) => `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="320" height="200"><rect width="320" height="200" fill="#eef1f6"/><rect x="100" y="90" width="120" height="40" rx="8" fill="${fill}"/><text x="160" y="115" text-anchor="middle" font-family="sans-serif" font-size="15" fill="#fff">${label}</text></svg>`)}`;
export const demoAiImage = (name: string) => Promise.resolve(name === 'a' ? shot('#4a6cf0', 'Trả lời') : shot('#8a93a5', 'Đang soạn'));
