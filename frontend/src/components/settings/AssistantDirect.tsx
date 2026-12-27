// Cài đặt – Trợ lý khi gọi thẳng nhà cung cấp AI (bước 74 C8–C9): model, model nhìn rẻ, giá + trần tiền, Thử kết nối.
import { useEffect, useState } from 'react';
import { errorText } from '../../engineStore';
import { AssistantApi, parseMoney, spentText } from '../../flow/assistant';
import { useT } from '../../i18n';
import { openSettings } from '../../settingsNav';

type Price = { in?: number; cached?: number; out?: number };
export type DirectForm = { model?: string; lookModel?: string; price?: Price; taskUsd?: number; dayUsd?: number };
const input = 'rounded-control border border-line bg-field px-2 py-1.5 text-ink outline-none focus:ring-focus';

export default function AssistantDirect({ form, api, today, onChange, onTry }: {
  form: DirectForm; api: AssistantApi; today: { in: number; out: number; usd: number }; onChange: (p: DirectForm) => void; onTry: () => Promise<string>;
}) {
  const t = useT();
  const price = form.price ?? {};
  const used = spentText({ tokens: today.in + today.out, costUsd: today.usd });
  const setPrice = (p: Price) => onChange({ price: { ...price, ...p } });
  return (
    <div className="flex flex-col gap-3 rounded-panel border border-line p-3">
      <span className="text-xs text-muted">{t('ast.api.desc', { v: api.name })} <button className="underline hover:text-ink" onClick={() => openSettings('askai')}>{t('ast.api.change')}</button></span>
      {api.error && <span className="text-xs text-warn">{api.error}</span>}
      <label className="flex flex-col gap-1">{t('ast.api.model')}
        <input value={form.model ?? ''} onChange={(e) => onChange({ model: e.target.value })} placeholder={api.model || t('ast.api.modelPh')} spellCheck={false} className={`${input} font-mono`} />
      </label>
      <label className="flex flex-col gap-1">{t('ast.api.look')} <span className="text-xs text-muted">{t('ast.api.lookHint')}</span>
        <input value={form.lookModel ?? ''} onChange={(e) => onChange({ lookModel: e.target.value })} spellCheck={false} className={`${input} font-mono`} />
      </label>
      <Try onTry={onTry} />
      <div className="flex flex-col gap-1.5">{t('ast.api.price')} <span className="text-xs text-muted">{t('ast.api.priceHint')}</span>
        <div className="grid grid-cols-3 gap-2">
          <Money label={t('ast.api.in')} value={price.in} onChange={(v) => setPrice({ in: v })} />
          <Money label={t('ast.api.cached')} value={price.cached} onChange={(v) => setPrice({ cached: v })} />
          <Money label={t('ast.api.out')} value={price.out} onChange={(v) => setPrice({ out: v })} />
        </div>
      </div>
      <div className="flex flex-col gap-1.5">{t('ast.api.limit')} <span className="text-xs text-muted">{t('ast.api.limitHint')}</span>
        <div className="grid grid-cols-2 gap-2">
          <Money label={t('ast.api.task')} value={form.taskUsd} onChange={(v) => onChange({ taskUsd: v })} />
          <Money label={t('ast.api.day')} value={form.dayUsd} onChange={(v) => onChange({ dayUsd: v })} />
        </div>
        {used && <span className="text-xs text-muted">{t('ast.api.today', { s: used })}</span>}
      </div>
    </div>
  );
}

function Try({ onTry }: { onTry: () => Promise<string> }) {
  const t = useT();
  const [state, setState] = useState<{ busy?: boolean; ok?: string; error?: string }>({});
  const run = () => { setState({ busy: true }); onTry().then((ok) => setState({ ok })).catch((e) => setState({ error: errorText(e) })); };
  return (
    <div className="flex items-center gap-2 text-xs">
      <button onClick={run} disabled={state.busy} className="h-8 flex-none rounded-control border border-line bg-surface px-3 text-[13px] hover:bg-hover disabled:opacity-50">{t('ast.api.try')}</button>
      <span role="status" className={state.error ? 'text-danger-text' : 'text-muted'}>{state.busy ? t('ast.api.trying') : state.error ?? (state.ok ? t('ast.api.ok', { v: state.ok }) : t('ast.api.tryHint'))}</span>
    </div>
  );
}

// Money – số tiền USD, gõ được dấu phẩy hoặc chấm; trống = không đặt.
function Money({ label, value, onChange }: { label: string; value?: number; onChange: (v: number) => void }) {
  const [text, setText] = useState(value ? String(value) : '');
  useEffect(() => { if (parseMoney(text) !== (value ?? 0)) setText(value ? String(value) : ''); }, [value]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <label className="flex flex-col gap-1 text-xs text-muted">{label}
      <span className={`${input} flex items-center gap-1 font-mono text-[13px]`}>$
        <input value={text} inputMode="decimal" className="w-full min-w-0 bg-transparent outline-none" aria-invalid={parseMoney(text) === null}
          onChange={(e) => { setText(e.target.value); const v = parseMoney(e.target.value); if (v !== null) onChange(v); }} />
      </span>
    </label>
  );
}
