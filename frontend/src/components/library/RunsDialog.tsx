// Hộp thoại Lịch sử chạy (thư viện → "Xem tất cả"): trái mọi lần chạy đã lưu, phải nhật ký của lần đang chọn (bấm
// dòng xem output / lỗi / ảnh lúc lỗi ngay trong hộp thoại). "Xem trên flow" mới đóng hộp thoại, mở bảng Nhật ký và
// tô đường đã đi trên canvas. Xoá lần đang chọn / xoá hết (bước 41 – RunsDelete). Xuất gói lỗi (56 D2).
import { useCallback, useEffect, useMemo, useState } from 'react';
import { tr, useLang, useT } from '../../i18n';
import RunLog from '../flow/RunLog';
import { deleteRuns, exportRunBundle, fetchRun, openRun, RunSummary, runShotUrl, useRunLog } from '../../runStore';
import { errorText } from '../../engineStore';
import { setNotice, useEditor } from '../../store';
import { nodeViews } from '../../flow/view';
import { runHead, runRows } from '../../flow/run';
import type { StepResult } from '../../types';
import { libraryRun, runDot, runStatsParts } from './runs';
import RunsDelete from './RunsDelete';
import AiLogView from '../runs/AiLogView';
import RunTreeView from '../runs/RunTreeView';
import Segmented from '../Segmented';

export default function RunsDialog({ onClose }: { onClose: () => void }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  return (
    <div className="fixed inset-0 z-40 flex items-start justify-center bg-black/25 px-4 pt-[6vh]" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div role="dialog" aria-label={tr('runs.title')} className="flex h-[86vh] w-[1240px] max-w-full flex-col overflow-hidden rounded-panel border border-line bg-surface text-ink shadow-[0_16px_48px_rgb(0_0_0/.22)]">
        <RunsBody onClose={onClose} closable />
      </div>
    </div>
  );
}

// onClose chạy khi "Xem trên flow" (đóng hộp thoại / trang Tệp rồi mở nhật ký dưới canvas); closable: có nút ✕ (hộp thoại; trang Tệp thì không).
export function RunsBody({ onClose, closable = false }: { onClose: () => void; closable?: boolean }) {
  const t = useT();
  const { history, stats } = useRunLog();
  const { script } = useEditor();
  const [sel, setSel] = useState(history[0]?.id ?? '');
  const [run, setRun] = useState<{ summary: RunSummary; results: StepResult[] } | null>(null);
  const [error, setError] = useState('');
  const [as, setAs] = useState<'tree' | 'list' | 'ai'>('tree'); // bước 60: cây node (mặc định), danh sách từng bước; 76: mọi việc AI đã làm (không theo kịch bản)
  const loadShot = useCallback((shot: string) => runShotUrl(sel, shot), [sel]);
  useEffect(() => {
    let live = true;
    setRun(null);
    if (sel) fetchRun(sel).then((r) => live && setRun(r));
    return () => { live = false; };
  }, [sel]);
  const lang = useLang();
  const views = useMemo(() => nodeViews(script), [script, lang]);
  const statsLine = useMemo(() => {
    const byId = new Map(views.map((v) => [v.id, `${v.ref} ${v.title}`]));
    return stats ? runStatsParts(stats, (id) => byId.get(id)).join(' · ') : '';
  }, [stats, views]);
  const rows = useMemo(() => (run ? runRows(run.results, script.steps, script.edges) : []), [run, script.steps, script.edges]);
  const head = run && runHead(run.results, run.summary, false, false);
  const remove = (id: string) => {
    const next = id && history[history.findIndex((h) => h.id === id) + 1]?.id; // xoá xong chọn lần cũ hơn kế đó
    deleteRuns(id).then(() => { setSel(next || ''); setError(''); }).catch((e) => setError(errorText(e)));
  };
  const [withLog, setWithLog] = useState(true);
  const exportBundle = () => {
    exportRunBundle(sel, withLog).then((p) => { if (p) { setError(''); setNotice(t('runs.exported', { path: p })); } }).catch((e) => setError(errorText(e)));
  };
  const view = () => {
    onClose();
    openRun(sel);
  };
  return (
    <>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-line px-[18px] py-3 [&>button]:shrink-0 [&>button]:whitespace-nowrap">
          <div className="min-w-[260px] flex-1">
            <div className="text-base font-semibold">{t('runs.title')}</div>
            <div className="text-[13px] text-muted">{t('runs.sub', { name: script.name, n: history.length })}</div>
            {statsLine && <div className="text-xs text-muted" title={t('runs.statsTip')}>{statsLine}</div>}
            {error && <div className="text-[13px] text-danger-text">{error}</div>}
          </div>
          <Segmented label={t('runs.viewKind')} value={as} onChange={setAs} options={[{ id: 'tree', label: t('runs.tree') }, { id: 'list', label: t('runs.list') }, { id: 'ai', label: t('runs.ai') }]} />
          <label className="flex flex-none items-center gap-1.5 text-xs text-muted" title={t('runs.withLogTip')}>
            <input type="checkbox" checked={withLog} onChange={(e) => setWithLog(e.target.checked)} className="accent-accent" />{t('runs.withLog')}</label>
          <button disabled={!sel} onClick={exportBundle} className="h-8 rounded-control border border-line px-2.5 text-[13px] enabled:hover:bg-hover disabled:opacity-50"
            title={t('runs.exportTip')}>{t('runs.export')}</button>
          <RunsDelete count={history.length} canDelete={!!sel} onDelete={() => remove(sel)} onClear={() => remove('')} />
          <button disabled={!run} onClick={view} className="btn-primary h-8 rounded-control px-3 text-[13px] font-semibold disabled:opacity-50"
            title={t('runs.viewFlowTip')}>{t('runs.viewFlow')}</button>
          {closable && <button onClick={onClose} aria-label={t('smp.close')} className="h-8 w-8 rounded-control text-muted hover:bg-hover hover:text-ink">✕</button>}
        </div>
        {as === 'ai' ? <div className="min-h-0 flex-1"><AiLogView /></div> : <div className="flex min-h-0 flex-1">
          <ol className="w-[260px] flex-none overflow-y-auto border-r border-line p-1.5">
            {history.map((h) => {
              const r = libraryRun(h, h.id === sel);
              return (
                <li key={h.id}>
                  <button onClick={() => setSel(h.id)} onDoubleClick={() => { setSel(h.id); onClose(); openRun(h.id); }} aria-current={r.active}
                    className={`flex w-full flex-col gap-0.5 rounded-md px-2.5 py-1.5 text-left text-[13px] ${r.active ? 'bg-accent-soft' : 'hover:bg-hover'}`}>
                    <span className="flex items-center gap-2">
                      <span className={`h-1.5 w-1.5 flex-none rounded-full ${runDot(r)}`} />
                      <span className="min-w-0 flex-1 truncate font-medium">{r.script}</span>
                      <span className="font-mono text-[11px] text-muted">{r.when}</span>
                    </span>
                    <span className="truncate pl-3.5 text-xs text-muted" title={r.result}>{r.result}</span>
                  </button>
                </li>
              );
            })}
            {!history.length && <li className="px-3 py-2 text-[13px] text-muted">{t('runs.empty')}</li>}
          </ol>
          <div className="min-w-0 flex-1">
            {head && as === 'tree' && run ? <RunTreeView key={sel} results={run.results} steps={script.steps} edges={script.edges} loadShot={loadShot} />
              : head ? (
              <RunLog key={sel} fill title={head.title} summary={head.summary} tone={head.tone} rows={rows} nodes={views} selected={null}
                onSelect={() => {}} loadShot={loadShot} />
            ) : <p className="grid h-full place-items-center text-muted">{sel ? t('runs.reading') : t('runs.pick')}</p>}
          </div>
        </div>}
    </>
  );
}

// Trang Tệp → Lịch sử chạy (bước 63)
export function RunsPage({ onDone }: { onDone: () => void }) {
  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden rounded-panel border border-line bg-surface">
      <RunsBody onClose={onDone} />
    </div>
  );
}
