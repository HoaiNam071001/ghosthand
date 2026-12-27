// Cuộn thân ribbon theo từng hàng nút (tab Chèn node – nhiều nhóm, tự xuống dòng): lăn chuột hay bấm ▲▼ đều nhích đúng một hàng.
import { useCallback, useEffect, useRef, useState } from 'react';
import { nextRow } from './model';

// Đỉnh các hàng so với hàng đầu. Lấy theo cột nút (data-col) chứ không theo nhóm: nhóm dài hơn cửa sổ tự gãy thành nhiều hàng.
const rowTops = (el: HTMLElement) => {
  const tops = [...el.querySelectorAll<HTMLElement>('[data-col]')].map((c) => c.offsetTop);
  const first = Math.min(...tops);
  return [...new Set(tops.map((t) => t - first))].sort((a, b) => a - b);
};

export function useRowScroll(on: boolean, content: unknown) {
  const ref = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ up: false, down: false });

  const step = useCallback((dir: 1 | -1) => {
    const el = ref.current;
    const top = el ? nextRow(rowTops(el), el.scrollTop, dir) : undefined;
    if (top !== undefined) el?.scrollTo({ top, behavior: 'smooth' });
  }, []);

  useEffect(() => {
    const el = ref.current;
    if (!on || !el) return;
    let last = 0;
    const onWheel = (e: WheelEvent) => {
      if (!e.deltaY) return;
      e.preventDefault();
      const now = Date.now();
      if (now - last < 180) return; // lăn nhanh / touchpad cũng chỉ nhích một hàng
      last = now;
      step(e.deltaY > 0 ? 1 : -1);
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, [on, step]);

  // Còn hàng phía trên / dưới không – tính lại khi cuộn, đổi cỡ cửa sổ, lọc node
  useEffect(() => {
    const el = ref.current;
    if (!on || !el) return;
    const sync = () => {
      const tops = rowTops(el);
      const [up, down] = [nextRow(tops, el.scrollTop, -1) !== undefined, nextRow(tops, el.scrollTop, 1) !== undefined];
      setMore((m) => (m.up === up && m.down === down ? m : { up, down }));
    };
    sync();
    const ro = new ResizeObserver(sync);
    ro.observe(el);
    el.addEventListener('scroll', sync, { passive: true });
    return () => { ro.disconnect(); el.removeEventListener('scroll', sync); };
  }, [on, content]);

  return { ref, more, step };
}
