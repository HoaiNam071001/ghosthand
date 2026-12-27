// Cài đặt – Trợ lý → Điều đã nhớ (bước 74 C10): xem và xoá. Ghi thêm ở khung trợ lý, chỉ do người dùng gõ.
import { useT } from '../../i18n';

export default function AssistantNotes({ notes, onForget }: { notes: string[]; onForget: (note: string) => void }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-1.5">
      <span>{t('ast.set.notes')}</span>
      <span className="text-xs text-muted">{t(notes.length ? 'ast.set.notesHint' : 'ast.set.notesNone')}</span>
      {notes.map((n) => (
        <div key={n} className="flex items-center gap-2 rounded-control border border-line bg-field py-1 pl-2.5 pr-1">
          <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{n}</span>
          <button onClick={() => onForget(n)} aria-label={t('ast.set.notesDel', { n })} className="grid h-7 w-7 flex-none place-items-center rounded-control text-muted hover:bg-hover hover:text-ink">✕</button>
        </div>
      ))}
    </div>
  );
}
