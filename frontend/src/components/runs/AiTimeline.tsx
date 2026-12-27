// Dòng thời gian của AI (76 C6) – chỉ hiển thị: trái các lượt trong ngày, phải từng mốc kèm ảnh nhỏ trước / sau có chấm đỏ
// ở chỗ bấm. Dùng ở AiLogView và màn #demo-runtree?view=ai.
import { useEffect, useMemo, useState } from 'react';
import { aiLine, aiRuns, clock, type AiEvent } from '../../flow/aiLog';
import { useT } from '../../i18n';

const DOT = { ok: 'bg-ok', fail: 'bg-danger', wait: 'bg-warn', plain: 'bg-line-strong' };

export default function AiTimeline({ events, loadImage }: { events: AiEvent[]; loadImage: (name: string) => Promise<string> }) {
  const t = useT();
  const runs = useMemo(() => aiRuns(events), [events]);
  const [sel, setSel] = useState('');
  const run = runs.find((r) => r.id === sel) ?? runs[0];
  if (!run) return <p className="grid h-full place-items-center text-muted">{t('ait.empty')}</p>;
  return (
    <div className="flex h-full min-h-0">
      <ol className="w-[260px] flex-none overflow-y-auto border-r border-line p-1.5">
        {runs.map((r) => (
          <li key={r.id}>
            <button onClick={() => setSel(r.id)} aria-current={r === run}
              className={`flex w-full flex-col gap-0.5 rounded-md px-2.5 py-1.5 text-left text-[13px] ${r === run ? 'bg-accent-soft' : 'hover:bg-hover'}`}>
              <span className="flex items-center gap-2">
                <span className={`h-1.5 w-1.5 flex-none rounded-full ${r.state === 'success' ? DOT.ok : r.state === 'fail' ? DOT.fail : DOT.plain}`} />
                <span className="min-w-0 flex-1 truncate font-medium">{r.script || t('ait.start')}</span>
                <span className="font-mono text-[11px] text-muted">{clock(r.at)}</span>
              </span>
              <span className="pl-3.5 text-xs text-muted">{t('ait.steps', { n: r.events.filter((e) => e.kind === 'node').length })}{r.bad > 0 && ` · ${t('ait.bad', { n: r.bad })}`}</span>
            </button>
          </li>
        ))}
      </ol>
      <ol className="min-w-0 flex-1 overflow-y-auto p-4">
        {run.events.map((e) => <Row key={e.seq} e={e} loadImage={loadImage} />)}
      </ol>
    </div>
  );
}

function Row({ e, loadImage }: { e: AiEvent; loadImage: (name: string) => Promise<string> }) {
  const line = aiLine(e);
  return (
    <li className="flex gap-3 border-l border-line pb-3 pl-3 text-[13px]">
      <span aria-hidden className={`mt-1.5 -ml-[17px] h-2 w-2 flex-none rounded-full ${DOT[line.tone]}`} />
      <span className="w-16 flex-none font-mono text-xs leading-5 text-muted">{clock(e.at)}</span>
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <span className="break-words"><span className="font-medium">{e.ref && <span className="font-mono text-xs text-muted">{e.ref} </span>}{line.title}</span>
          {line.detail && <span className={line.tone === 'fail' ? 'text-danger-text' : 'text-muted'}> · {line.detail}</span>}</span>
        {e.clip && <Shots clip={e.clip} loadImage={loadImage} />}
      </div>
    </li>
  );
}

function Shots({ clip, loadImage }: { clip: NonNullable<AiEvent['clip']>; loadImage: (name: string) => Promise<string> }) {
  const t = useT();
  return (
    <span className="flex flex-wrap gap-2">
      <Shot name={clip.before} label={t('ait.before')} at={clip} loadImage={loadImage} />
      {clip.after && <Shot name={clip.after} label={t('ait.after')} loadImage={loadImage} />}
    </span>
  );
}

function Shot({ name, label, at, loadImage }: { name: string; label: string; at?: { x: number; y: number }; loadImage: (name: string) => Promise<string> }) {
  const [src, setSrc] = useState('');
  useEffect(() => {
    let live = true;
    loadImage(name).then((s) => live && setSrc(s)).catch(() => {});
    return () => { live = false; };
  }, [name, loadImage]);
  return (
    <figure className="flex flex-col gap-0.5">
      <span className="relative block h-[125px] w-[200px] overflow-hidden rounded-control border border-line bg-soft">
        {src && <img src={src} alt={label} className="h-full w-full" />}
        {src && at && <span aria-hidden className="absolute h-2.5 w-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-white bg-danger" style={{ left: `${at.x}%`, top: `${at.y}%` }} />}
      </span>
      <figcaption className="text-[11px] text-muted">{label}</figcaption>
    </figure>
  );
}
