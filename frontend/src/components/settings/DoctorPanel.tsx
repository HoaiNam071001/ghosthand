// Cài đặt → Quyền → Kiểm tra tất cả (bước 76 C2): danh sách tự khám kèm cách sửa. DoctorList chỉ hiển thị (dùng chung cho #demo-mcp).
import { useState } from 'react';
import { Doctor } from '../../../wailsjs/go/app/App';
import { doctor } from '../../../wailsjs/go/models';
import { errorText } from '../../engineStore';
import { useT } from '../../i18n';

export default function DoctorPanel() {
  const t = useT();
  const [checks, setChecks] = useState<doctor.Check[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const run = () => {
    setBusy(true);
    setError('');
    Doctor().then(setChecks).catch((e) => setError(errorText(e))).finally(() => setBusy(false));
  };
  return (
    <div className="flex flex-col gap-2 border-t border-line pt-3">
      <div className="flex items-center justify-between gap-2">
        <span className="flex flex-col"><span className="font-medium">{t('doc.title')}</span><span className="text-xs text-muted">{t('doc.hint')}</span></span>
        <button onClick={run} disabled={busy} className="h-7 flex-none rounded-control border border-line px-2.5 text-xs hover:bg-hover disabled:opacity-50">{busy ? t('about.checking') : t('doc.run')}</button>
      </div>
      {checks && <DoctorList checks={checks} />}
      {error && <span className="text-xs text-danger-text">{error}</span>}
    </div>
  );
}

const MARK: Record<string, { sign: string; cls: string }> = {
  ok: { sign: '✓', cls: 'text-ok' }, warn: { sign: '!', cls: 'text-warn' }, fail: { sign: '✕', cls: 'text-danger-text' }, skip: { sign: '–', cls: 'text-muted' },
};
const ORDER = ['fail', 'warn', 'skip', 'ok'];

export function DoctorList({ checks }: { checks: doctor.Check[] }) {
  const t = useT();
  const bad = checks.filter((c) => c.state === 'fail' || c.state === 'warn').length;
  const label: Record<string, string> = { ok: t('doc.ok'), warn: t('doc.warn'), fail: t('doc.fail'), skip: t('doc.skip') };
  const sorted = [...checks].sort((a, b) => ORDER.indexOf(a.state) - ORDER.indexOf(b.state));
  return (
    <>
      <span role="status" className={`text-xs ${bad ? 'text-warn' : 'text-ok'}`}>{bad ? t('doc.bad', { n: bad }) : t('doc.ready')}</span>
      <ul className="flex flex-col gap-1.5">
        {sorted.map((c) => (
          <li key={c.id} className="flex gap-2">
            <span role="img" aria-label={label[c.state]} className={`w-3 flex-none text-center font-semibold ${MARK[c.state]?.cls}`}>{MARK[c.state]?.sign}</span>
            <span className="flex min-w-0 flex-col">
              <span className="break-words">{c.name}{c.msg && <span className="text-muted">: {c.msg}</span>}</span>
              {c.fix && (c.state === 'fail' || c.state === 'warn') && <span className="text-xs break-words text-muted">→ {c.fix}</span>}
            </span>
          </li>
        ))}
      </ul>
    </>
  );
}
