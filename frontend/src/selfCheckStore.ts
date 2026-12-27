// Tự thử nhìn – tìm – bấm (76 C3): Go phát "selfcheck:show" (lặp lại tới khi màn thử trả lời) → chuyển màn, "selfcheck:close" → về màn cũ.
import { EventsOn } from '../wailsjs/runtime/runtime';
import { inWails } from './windowMode';

export type SelfTarget = { label: string; done: string; x: number; y: number };
let target: SelfTarget = { label: 'GO 1234', done: 'OK 5678', x: 40, y: 50 };
export const selfTarget = () => target;

if (inWails) {
  EventsOn('selfcheck:show', (t: SelfTarget) => {
    if (location.hash === '#selfcheck') return;
    target = t;
    location.hash = 'selfcheck';
  });
  EventsOn('selfcheck:close', (mode: string) => { location.hash = mode === 'main' ? '' : mode; });
}
