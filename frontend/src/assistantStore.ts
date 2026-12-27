// Trợ lý trong app (bước 74): khung đang mở hay không, cuộc trò chuyện (event "assistant:event" từ Go), thông tin app AI.
import { useSyncExternalStore } from 'react';
import { AskAssistant, AssistantState as LoadState, GetAssistantInfo, RememberForAssistant, RunSaved, SaveAssistantScript, SetAssistantSettings, StopAssistant } from '../wailsjs/go/app/App';
import { store } from '../wailsjs/go/models';
import type { app } from '../wailsjs/go/models';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { errorText } from './engineStore';
import { AssistantState, NO_CHAT } from './flow/assistant';
import { inWails } from './windowMode';

export type AssistantBox = { open: boolean; chat: AssistantState; info: app.AssistantInfo | null; error: string; saved: string;
  last: boolean; // việc gần nhất trên máy là của trợ lý (thanh mini nói thay nó), không phải lượt chạy khác
};

let state: AssistantBox = { open: false, chat: NO_CHAT, info: null, error: '', saved: '', last: false };
const listeners = new Set<() => void>();
const set = (patch: Partial<AssistantBox>) => {
  state = { ...state, ...patch };
  listeners.forEach((l) => l());
};

if (inWails) {
  EventsOn('assistant:event', (chat: AssistantState) => set({ chat, last: true }));
  EventsOn('run:started', () => { if (!state.chat.busy) set({ last: false }); });
  LoadState().then((chat) => set({ chat: chat as AssistantState })).catch(() => {});
}

export const useAssistant = () => useSyncExternalStore((l) => {
  listeners.add(l);
  return () => listeners.delete(l);
}, () => state);

const fail = (e: unknown) => set({ error: errorText(e) });

// Đọc lại mỗi lần mở: người dùng có thể vừa cài app AI hoặc đổi mức AI.
export const refreshAssistant = () => (inWails ? GetAssistantInfo().then((info) => set({ info })).catch(fail) : Promise.resolve());

export function openAssistant(open = true) {
  set({ open, error: '', saved: '' });
  if (open) void refreshAssistant();
}
export const toggleAssistant = () => openAssistant(!state.open);

const attempt = async (f: () => Promise<unknown>): Promise<boolean> => {
  set({ error: '', saved: '' });
  try {
    await f();
    return true;
  } catch (e) {
    fail(e);
    return false;
  }
};

/** false = bị từ chối, giữ nguyên câu trong ô nhập. */
export const askAssistant = (text: string, fresh: boolean) => attempt(() => AskAssistant(text, fresh));
export const runSuggested = (path: string) => attempt(() => RunSaved(path));
export const stopAssistant = () => void StopAssistant();
export const saveAssistant = () => attempt(async () => set({ saved: await SaveAssistantScript('') }));
export const agreeAssistant = (agent: string) => attempt(async () => {
  await SetAssistantSettings(store.AssistantSettings.createFrom({ ...state.info?.settings, agreed: agent }));
  await refreshAssistant();
});
export const rememberNote = (text: string) => attempt(async () => {
  await RememberForAssistant(text);
  await refreshAssistant();
});
