// Dòng thời gian của AI (76 C6): gom mốc theo lượt, chữ + màu của từng mốc. Thuần, test ở aiLog.test.ts.
import type { model } from '../../wailsjs/go/models';
import { tr } from '../i18n/lang';
import type { MsgKey } from '../i18n/vi';
import { stepLabel, type Step } from '../types';

export type AiEvent = Omit<model.RunEvent, 'convertValues' | 'at'> & { at: string };
export type AiRun = { id: string; script: string; at: string; state: string; events: AiEvent[]; bad: number };
export type AiLine = { title: string; detail: string; tone: 'ok' | 'fail' | 'wait' | 'plain' };

// Các lượt trong ngày, mới nhất trước. bad = số node lỗi; lượt chưa có mốc kết thúc thì state ''.
export function aiRuns(events: AiEvent[]): AiRun[] {
  const runs = new Map<string, AiRun>();
  for (const e of events) {
    const id = e.runId ?? '';
    let r = runs.get(id);
    if (!r) runs.set(id, r = { id, script: '', at: e.at, state: '', events: [], bad: 0 });
    if (e.kind === 'start') r.script = e.script ?? '';
    if (e.kind === 'end') r.state = e.status ?? '';
    if (e.kind === 'node' && e.status === 'fail') r.bad++;
    r.events.push(e);
  }
  return [...runs.values()].reverse();
}

const TOUCH: Record<string, MsgKey> = { mouse: 'ait.by.mouse', button: 'ait.by.mouse', scroll: 'ait.by.mouse', key: 'ait.by.key', esc: 'ait.by.esc' };
const EFFECT: Record<string, MsgKey> = { seen: 'ait.seen', none: 'ait.none' };
const STOP: Record<string, MsgKey> = { ai: 'ait.by.ai', f8: 'ait.by.f8', corner: 'ait.by.corner', button: 'ait.by.stop', esc: 'ait.by.esc', voice: 'ait.by.voice', settings: 'ait.by.settings', api: 'ait.by.api' };
const END: Record<string, MsgKey> = { success: 'ait.done', fail: 'ait.failed', stopped: 'ait.stopped' };

export function aiLine(e: AiEvent): AiLine {
  switch (e.kind) {
    case 'start': return { title: tr('ait.start'), detail: e.script ?? '', tone: 'plain' };
    case 'end': return { title: tr(END[e.status ?? ''] ?? 'ait.stopped'), detail: STOP[e.by ?? ''] ? tr(STOP[e.by ?? '']) : '', tone: e.status === 'success' ? 'ok' : e.status === 'fail' ? 'fail' : 'plain' };
    case 'ask': return { title: tr('ait.ask'), detail: e.what ?? '', tone: 'wait' };
    case 'handoff': return { title: tr('ait.handoff'), detail: e.what ?? '', tone: 'wait' };
    case 'guide': return { title: tr('ait.guide'), detail: e.what ?? '', tone: 'wait' };
    case 'pause': return { title: tr('ait.pause'), detail: tr(TOUCH[e.by ?? ''] ?? 'ait.by.button'), tone: 'wait' };
    case 'resume': return { title: tr('ait.resume'), detail: '', tone: 'plain' };
    case 'gap': return { title: tr('ait.gap', { n: e.lost ?? 0 }), detail: '', tone: 'fail' };
  }
  const parts = [
    e.name ? stepLabel({ type: e.type } as Step) : '',
    e.what ? `“${e.what}”` : '',
    e.chars ? tr('ait.chars', { n: e.chars }) : '',
    e.status === 'fail' ? e.msg || e.code || '' : '',
    e.effect && EFFECT[e.effect.verdict] ? tr(EFFECT[e.effect.verdict]) : '',
  ];
  return { title: e.name || stepLabel({ type: e.type } as Step), detail: parts.filter(Boolean).join(' · '), tone: e.status === 'success' ? 'ok' : e.status === 'fail' ? 'fail' : 'plain' };
}

export const clock = (at: string) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false });
