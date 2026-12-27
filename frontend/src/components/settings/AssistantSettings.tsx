// Cài đặt – AI → Trợ lý (bước 74): app AI dùng làm bộ não, hỏi từng bước hay tự làm, tên tắt cho lệnh tức thì. AssistantSettingsView
// chỉ hiển thị (dùng chung với #demo-assistant).
import { useEffect, useState } from 'react';
import { ForgetForAssistant, GetAssistantInfo, SetAssistantSettings, TryAssistantAI } from '../../../wailsjs/go/app/App';
import { app, store } from '../../../wailsjs/go/models';
import { refreshAssistant } from '../../assistantStore';
import { errorText } from '../../engineStore';
import { AGENT_API, AGENT_NAME, agreedName, AssistantApi } from '../../flow/assistant';
import { useT } from '../../i18n';
import Segmented from '../Segmented';
import Select from '../Select';
import { selectBox } from '../stepform/shared';
import AssistantDirect, { DirectForm } from './AssistantDirect';
import AssistantNotes from './AssistantNotes';
import VoiceSettings from './VoiceSettings';

type Alias = { name: string; target: string };
export type AssistantForm = { agent?: string; path?: string; auto?: boolean; agreed?: string; aliases?: Alias[] } & DirectForm;
const input = 'rounded-control border border-line bg-field px-2 py-1.5 text-ink outline-none focus:ring-focus';

export default function AssistantSettings({ onError }: { onError: (msg: string) => void }) {
  const [info, setInfo] = useState<app.AssistantInfo | null>(null);
  const [form, setForm] = useState<AssistantForm>({});
  const [saved, setSaved] = useState(false);
  const load = () => GetAssistantInfo().then((i) => { setInfo(i); setForm(i.settings); });
  useEffect(() => { load().catch((e) => onError(errorText(e))); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const save = () => SetAssistantSettings(store.AssistantSettings.createFrom(form)).then(load)
    .then(() => { setSaved(true); onError(''); void refreshAssistant(); }).catch((e) => onError(errorText(e)));
  if (!info) return null;
  return (
    <>
    <AssistantSettingsView agents={info.agents} use={info.use} api={info.api} today={info.today} level={info.level} form={form} saved={saved} onChange={(p) => { setForm({ ...form, ...p }); setSaved(false); }} onSave={save}
      onTry={() => SetAssistantSettings(store.AssistantSettings.createFrom(form)).then(load).then(TryAssistantAI)}
      notes={info.notes ?? []} onForget={(n) => void ForgetForAssistant(n).then((notes) => setInfo(app.AssistantInfo.createFrom({ ...info, notes }))).catch((e) => onError(errorText(e)))} />
    <VoiceSettings onError={onError} />
    </>
  );
}

export function AssistantSettingsView({ agents, use, api, today, level, form, saved, onChange, onSave, onTry, notes, onForget }: {
  agents: { id: string; path: string }[]; use: string; api: AssistantApi; today: { in: number; out: number; usd: number }; level: string; form: AssistantForm; saved: boolean;
  onChange: (p: Partial<AssistantForm>) => void; onSave: () => void; onTry: () => Promise<string>; notes: string[]; onForget: (note: string) => void;
}) {
  const t = useT();
  const found = (id: string) => agents.find((a) => a.id === id)?.path;
  const name = (id: string) => `${AGENT_NAME[id]}${found(id) ? '' : ` ${t('ast.set.missing')}`}`;
  const direct = form.agent === AGENT_API || (!form.agent && use === AGENT_API);
  const auto = !agents[0] && use === AGENT_API ? t('ast.set.autoApi') : agents[0] ? t('ast.set.autoFound', { a: AGENT_NAME[agents[0].id] }) : t('ast.set.autoNone');
  const levelNote = level === 'off' || level === 'edit' ? 'ast.set.levelOff' : level === 'guide' ? 'ast.set.levelGuide' : level === 'auto' ? 'ast.set.levelAuto' : null;
  return (
    <>
      <span className="font-semibold">{t('st.assistant')}</span>
      <span className="text-xs text-muted">{t('ast.set.desc')}</span>
      <label className="flex flex-col gap-1">{t('ast.set.agent')}
        <Select value={form.agent ?? ''} className={selectBox} aria-label={t('ast.set.agent')} onChange={(agent) => onChange({ agent })}
          options={[{ value: '', label: auto }, ...Object.keys(AGENT_NAME).map((id) => ({ value: id, label: name(id) })), { value: AGENT_API, label: t('ast.set.api') }]} />
      </label>
      {direct && <AssistantDirect form={form} api={api} today={today} onChange={onChange} onTry={onTry} />}
      {!direct && <label className="flex flex-col gap-1">{t('ast.set.path')} <span className="text-xs text-muted">{t('ast.set.pathHint')}</span>
        <input value={form.path ?? ''} onChange={(e) => onChange({ path: e.target.value })} placeholder={found(form.agent || agents[0]?.id || '') ?? ''} spellCheck={false} className={`${input} font-mono`} />
      </label>}
      <div className="flex flex-col gap-1.5">{t('ast.set.mode')}
        <Segmented value={form.auto ? 'auto' : 'ask'} label={t('ast.set.mode')} onChange={(v) => onChange({ auto: v === 'auto' })}
          options={[{ id: 'ask', label: t('ast.modeAsk') }, { id: 'auto', label: t('ast.modeAuto') }]} />
        <span className="text-xs text-muted">{t(form.auto ? 'ast.set.autoHint' : 'ast.set.askHint')}</span>
        {levelNote && <span className="text-xs text-warn">{t(levelNote)}</span>}
      </div>
      <div className="flex flex-col gap-1 text-xs text-muted">
        {!direct && <span>{t('ast.set.privacy')}</span>}
        {form.agreed && <span>{t('ast.set.agreed', { a: agreedName(form.agreed) })} <button className="underline hover:text-ink" onClick={() => onChange({ agreed: '' })}>{t('ast.set.revoke')}</button></span>}
      </div>
      <AssistantNotes notes={notes} onForget={onForget} />
      <Aliases list={form.aliases ?? []} onChange={(aliases) => onChange({ aliases })} />
      <div className="flex items-center gap-2">
        <button onClick={onSave} className="btn-primary rounded-control px-3 py-1.5 text-on-accent">{t('askai.save')}</button>
        {saved && <span className="text-xs text-muted">{t('askai.saved')}</span>}
      </div>
    </>
  );
}

function Aliases({ list, onChange }: { list: Alias[]; onChange: (l: Alias[]) => void }) {
  const t = useT();
  const edit = (i: number, p: Partial<Alias>) => onChange(list.map((a, k) => (k === i ? { ...a, ...p } : a)));
  return (
    <div className="flex flex-col gap-1.5">
      <span>{t('ast.set.aliases')}</span>
      <span className="text-xs text-muted">{t('ast.set.aliasHint')}</span>
      {list.map((a, i) => (
        <div key={i} className="flex gap-2">
          <input value={a.name} onChange={(e) => edit(i, { name: e.target.value })} aria-label={t('ast.set.aliasName')} placeholder={t('ast.set.aliasNamePh')} className={`${input} w-44 flex-none`} />
          <input value={a.target} onChange={(e) => edit(i, { target: e.target.value })} aria-label={t('ast.set.aliasTarget')} placeholder={t('ast.set.aliasTargetPh')} spellCheck={false} className={`${input} min-w-0 flex-1 font-mono text-xs`} />
          <button onClick={() => onChange(list.filter((_, k) => k !== i))} aria-label={t('ast.set.aliasDel', { n: a.name || i + 1 })} className="grid w-8 flex-none place-items-center rounded-control text-muted hover:bg-hover hover:text-ink">✕</button>
        </div>
      ))}
      <button onClick={() => onChange([...list, { name: '', target: '' }])} className="h-8 w-fit rounded-control border border-line bg-surface px-3 hover:bg-hover">{t('ast.set.aliasAdd')}</button>
    </div>
  );
}
