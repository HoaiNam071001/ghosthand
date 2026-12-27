// Giọng nói (bước 75): câu đang nói (event "voice:event" từ Go) và chỗ hiện nó – khung trợ lý hay thanh mini.
import { useSyncExternalStore } from 'react';
import { GetVoiceInfo, VoiceCancel, VoiceHold, VoiceNow, VoiceSend, VoiceStart, VoiceStop } from '../wailsjs/go/app/App';
import type { app } from '../wailsjs/go/models';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { openAssistant } from './assistantStore';
import { NO_VOICE, VoiceState } from './flow/voice';
import { inWails, setWindowMode } from './windowMode';

type VoiceBox = {
  now: VoiceState; info: app.VoiceInfo | null;
  toggle: boolean; // câu này bắt đầu bằng nút micro
  bar: boolean; // thanh mini đang hiện là vì câu nói này, không phải vì lượt chạy
};
let state: VoiceBox = { now: NO_VOICE, info: null, toggle: false, bar: false };
const listeners = new Set<() => void>();
const set = (patch: Partial<VoiceBox>) => {
  state = { ...state, ...patch };
  listeners.forEach((l) => l());
};

export const refreshVoice = () => (inWails ? GetVoiceInfo().then((info) => set({ info })).catch(() => {}) : Promise.resolve());

if (inWails) {
  EventsOn('voice:event', (now: VoiceState) => set(now.phase === '' ? { now, toggle: false } : { now }));
  EventsOn('voice:stage', (bar: boolean) => {
    set({ bar });
    if (bar) void setWindowMode('minibar');
    else openAssistant(true);
  });
  EventsOn('run:started', () => set({ bar: false }));
  EventsOn('assistant:event', () => state.bar && set({ bar: false }));
  VoiceNow().then((now) => set({ now: now as VoiceState })).catch(() => {});
  void refreshVoice();
}

export const useVoice = () => useSyncExternalStore((l) => {
  listeners.add(l);
  return () => listeners.delete(l);
}, () => state);

export const startVoice = () => { set({ toggle: true }); void VoiceStart(); };
export const stopVoice = () => void VoiceStop();
export const holdVoice = () => void VoiceHold();
export const sendVoice = (text: string) => void VoiceSend(text);
export const cancelVoice = () => void VoiceCancel();
export const closeVoiceBar = () => { set({ bar: false }); void setWindowMode('main'); };
