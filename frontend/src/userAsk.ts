// Node Hỏi người dùng (bước 56 D1): Go gửi "run:ask" (askapi.go) khi kịch bản dừng hỏi, "run:ask-done" khi đã trả
// lời / hết giờ / Dừng. Thanh mini (và màn chính nếu đang mở) hiện AskCard, trả lời qua AnswerAsk.
import { useSyncExternalStore } from 'react';
import { AnswerAsk } from '../wailsjs/go/app/App';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { inWails } from './windowMode';

// Trường của engine.AskQuestion. kind: handoff = AI nhờ tự nhập mật khẩu (68), approve = AI xin phép trước một thao tác (70, ApproveCard),
// guide = node Chỉ chỗ chờ người dùng tự làm (73).
export type UserAsk = {
  id: string; ref: string; message: string; items?: string[]; input?: boolean; timeoutMs?: number; kind?: 'handoff' | 'approve' | 'guide'; app?: string;
  class?: string; rule?: string; risky?: boolean; secret?: boolean; label?: string; window?: string; host?: string; chars?: number; shot?: string; preview?: string; canRemember?: boolean;
};
export type AskReply = 'approve' | 'deny' | 'always';

let ask: UserAsk | null = null;
const listeners = new Set<() => void>();
const set = (a: UserAsk | null) => {
  ask = a;
  listeners.forEach((l) => l());
};

if (inWails) {
  EventsOn('run:ask', (a: UserAsk) => set(a));
  EventsOn('run:ask-done', (id: string) => ask?.id === id && set(null));
}

/** false = không nhận: thẻ duyệt phải do chuột / phím thật bấm (app.AnswerAsk) – thẻ còn mở. */
export async function answerAsk(reply: AskReply, text = ''): Promise<boolean> {
  const cur = ask;
  if (!cur) return true;
  const ok = await AnswerAsk(cur.id, reply, text);
  if (ok && ask === cur) set(null);
  return ok;
}

export const useUserAsk = () => useSyncExternalStore((l) => {
  listeners.add(l);
  return () => listeners.delete(l);
}, () => ask);
