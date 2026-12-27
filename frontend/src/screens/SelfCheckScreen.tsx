// Màn thử của `ghosthand self-check` (76 C3): một nút ở chỗ ngẫu nhiên, bấm thì đổi chữ. Chữ to, nền trơn để đọc chữ chắc chắn.
import { useEffect, useState } from 'react';
import { SelfCheckPressed, SelfCheckReady } from '../../wailsjs/go/app/App';
import { useT } from '../i18n';
import { selfTarget } from '../selfCheckStore';
import { inWails } from '../windowMode';

export default function SelfCheckScreen() {
  const t = useT();
  const [at] = useState(selfTarget);
  const [done, setDone] = useState(false);
  useEffect(() => {
    if (!inWails) return;
    void document.fonts.ready.then(() => requestAnimationFrame(() => requestAnimationFrame(() => void SelfCheckReady()))); // nút đã thật sự lên hình
  }, []);
  const press = () => {
    setDone(true);
    if (inWails) void SelfCheckPressed();
  };
  return (
    <main className="relative h-screen bg-surface text-ink">
      <p className="p-6 text-muted">{t('selfchk.note')}</p>
      <button onClick={press} style={{ left: `${at.x}%`, top: `${at.y}%` }}
        className="absolute -translate-x-1/2 -translate-y-1/2 rounded-panel border-2 border-line-strong bg-surface px-8 py-4 text-2xl font-bold">{done ? at.done : at.label}</button>
    </main>
  );
}
