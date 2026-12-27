// Một danh sách luật của Giới hạn AI: các mục đã thêm + ô thêm (app: gõ tên hoặc chọn app đang chạy). Chỉ hiển thị.
import { ReactNode, useState } from 'react';
import { useT } from '../../i18n';
import { fieldBox } from '../NumInput';

export default function RuleList({ label, hint, items, placeholder, onAdd, onRemove, children }: {
  label: string; hint?: string; items: { text: string; title?: string }[]; placeholder: string; onAdd: (text: string) => void; onRemove: (index: number) => void; children?: ReactNode;
}) {
  const t = useT();
  const [text, setText] = useState('');
  return (
    <div className="flex flex-col gap-1.5">
      <span className="flex flex-col">{label}{hint && <span className="text-xs text-muted">{hint}</span>}</span>
      {items.length > 0 && (
        <ul className="flex flex-wrap gap-1.5">
          {items.map((it, i) => (
            <li key={`${it.text}${it.title}`} title={it.title} className="flex h-7 items-center gap-1 rounded-control bg-soft pl-2.5">
              <span className="max-w-60 truncate">{it.text}</span>
              <button onClick={() => onRemove(i)} aria-label={t('pol.remove', { n: it.text })} className="grid h-7 w-7 place-items-center rounded-control text-muted hover:bg-hover hover:text-ink">×</button>
            </li>
          ))}
        </ul>
      )}
      <form className="flex gap-1.5" onSubmit={(e) => { e.preventDefault(); if (text.trim()) { onAdd(text.trim()); setText(''); } }}>
        <input value={text} onChange={(e) => setText(e.target.value)} placeholder={placeholder} aria-label={label} spellCheck={false} autoComplete="off" className={`${fieldBox} min-w-0 max-w-72 flex-1 outline-none`} />
        <button type="submit" disabled={!text.trim()} className="h-[34px] rounded-control border border-line px-3 hover:bg-hover disabled:opacity-50">{t('pol.add')}</button>
        {children}
      </form>
    </div>
  );
}
