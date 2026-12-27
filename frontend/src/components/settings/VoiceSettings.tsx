// Cài đặt – AI → Trợ lý → Giọng nói (bước 75): phím giữ để nói, cách nhận giọng, nghe suốt, đọc trả lời. Mỗi lần đổi là lưu ngay.
// VoiceSettingsView chỉ hiển thị (dùng chung với #demo-assistant).
import { useEffect, useState } from 'react';
import { OpenPermissionSettings, RequestPermission, SetVoiceSettings, TryVoiceOut } from '../../../wailsjs/go/app/App';
import { store } from '../../../wailsjs/go/models';
import { errorText } from '../../engineStore';
import { VOICE_KEY } from '../../flow/voice';
import { useT } from '../../i18n';
import { openSettings } from '../../settingsNav';
import { useSecretNames } from '../../store';
import { refreshVoice, useVoice } from '../../voiceStore';
import Segmented from '../Segmented';
import Select from '../Select';
import { selectBox } from '../stepform/shared';
import { Switch } from '../Switch';

export type VoiceForm = { key?: string; engine?: string; lang?: string; baseUrl?: string; model?: string; apiKey?: string; stopWord?: boolean; wake?: boolean; readAloud?: boolean };
export type VoicePerm = { id: string; name: string; state: string; note: string };
export type VoiceInfoView = { settings: VoiceForm; keys: string[]; engine: string; lang: string; apple: boolean; dest: string; always: string; error?: string; perms: VoicePerm[] };
const input = 'rounded-control border border-line bg-field px-2 py-1.5 text-ink outline-none focus:ring-focus';
const btn = 'h-7 flex-none rounded-control border border-line px-2.5 text-xs hover:bg-hover disabled:opacity-50';

export default function VoiceSettings({ onError }: { onError: (msg: string) => void }) {
  const t = useT();
  const { info } = useVoice();
  const names = useSecretNames();
  useEffect(() => { void refreshVoice(); }, []);
  if (!info) return null;
  const run = (p: Promise<unknown>) => void p.then(() => onError('')).catch((e) => onError(errorText(e))).finally(refreshVoice);
  return (
    <VoiceSettingsView info={info} secrets={names} onChange={(p) => run(SetVoiceSettings(store.VoiceSettings.createFrom({ ...info.settings, ...p })))}
      onGrant={(id, denied) => run(denied ? OpenPermissionSettings(id) : RequestPermission(id))} onTrySay={() => run(TryVoiceOut(t('vc.set.sample')))} />
  );
}

export function VoiceSettingsView({ info, secrets, onChange, onGrant, onTrySay }: {
  info: VoiceInfoView; secrets: string[]; onChange: (p: VoiceForm) => void; onGrant: (id: string, denied: boolean) => void; onTrySay: () => void;
}) {
  const t = useT();
  const { settings: s } = info;
  const api = info.engine === 'api';
  const always = info.always ? t('vc.set.alwaysOn', { w: t(info.always === 'en' ? 'vc.set.wordEn' : 'vc.set.wordVi') }) : t('vc.set.alwaysNone');
  return (
    <section className="flex flex-col gap-3 border-t border-line pt-4">
      <span className="font-semibold">{t('vc.set.title')}</span>
      <span className="text-xs text-muted">{t('vc.set.desc')}</span>
      <label className="flex flex-col gap-1">{t('vc.set.key')}
        <Select value={s.key ?? ''} className={selectBox} aria-label={t('vc.set.key')} onChange={(key) => onChange({ key })}
          options={[{ value: '', label: t('vc.set.keyOff') }, ...info.keys.map((k) => ({ value: k, label: VOICE_KEY[k] ? t(VOICE_KEY[k]) : k }))]} />
      </label>
      <div className="flex flex-col gap-1.5">{t('vc.set.lang')}
        <Segmented value={info.lang === 'en' ? 'en' : 'vi'} label={t('vc.set.lang')} onChange={(lang) => onChange({ lang })} options={[{ id: 'vi', label: 'Tiếng Việt' }, { id: 'en', label: 'English' }]} />
      </div>
      {info.apple && (
        <div className="flex flex-col gap-1.5">{t('vc.set.engine')}
          <Segmented value={info.engine} label={t('vc.set.engine')} onChange={(engine) => onChange({ engine })} options={[{ id: 'apple', label: 'macOS' }, { id: 'api', label: 'API' }]} />
        </div>
      )}
      {api && <ApiFields form={s} secrets={secrets} onChange={onChange} />}
      <span className="text-xs text-muted">{t('vc.set.memory')} {info.dest ? t('vc.set.dest', { v: info.dest }) : t('vc.set.destLocal')}</span>
      {info.error && <span className="text-xs text-warn">{info.error}</span>}
      {info.perms.filter((p) => p.state !== 'granted').map((p) => (
        <div key={p.id} className="flex items-center gap-2 text-xs">
          <span className="min-w-0 flex-1">{t('vc.set.perm', { p: p.name })} {p.state === 'denied' && <span className="text-warn">{p.note}</span>}</span>
          <button onClick={() => onGrant(p.id, p.state === 'denied')} className={btn}>{t(p.state === 'denied' ? 'perm.openSettings' : 'perm.grant')}</button>
        </div>
      ))}
      <Toggle label={t('vc.set.stop')} hint={always} on={!!s.stopWord} onChange={(stopWord) => onChange({ stopWord })} />
      <Toggle label={t('vc.set.wake')} hint={t('vc.set.wakeHint')} on={!!s.wake} onChange={(wake) => onChange({ wake })} />
      <Toggle label={t('vc.set.read')} hint={t('vc.set.readHint')} on={!!s.readAloud} onChange={(readAloud) => onChange({ readAloud })}>
        <button onClick={onTrySay} className={btn}>{t('vc.set.trySay')}</button>
      </Toggle>
    </section>
  );
}

function ApiFields({ form, secrets, onChange }: { form: VoiceForm; secrets: string[]; onChange: (p: VoiceForm) => void }) {
  const t = useT();
  const name = /^\{\{secret\.(\w+)\}\}$/.exec(form.apiKey ?? '')?.[1] ?? '';
  return (
    <div className="flex flex-col gap-3 rounded-panel border border-line p-3">
      <TextField label={t('vc.set.url')} hint={t('vc.set.urlHint')} value={form.baseUrl ?? ''} placeholder="https://api.openai.com/v1" onSave={(baseUrl) => onChange({ baseUrl })} />
      <TextField label={t('ast.api.model')} value={form.model ?? ''} placeholder="gpt-transcribe" onSave={(model) => onChange({ model })} />
      <label className="flex flex-col gap-1">{t('askai.key')}
        <Select value={name} className={selectBox} aria-label={t('askai.key')} onChange={(n) => onChange({ apiKey: n ? `{{secret.${n}}}` : '' })}
          options={[{ value: '', label: t('vc.set.keyShared') }, ...secrets.map((n) => ({ value: n, label: n }))]} />
        <span className="text-xs text-muted"><button className="underline hover:text-ink" onClick={() => openSettings('secrets')}>{t('vc.set.keyAdd')}</button></span>
      </label>
    </div>
  );
}

// TextField – lưu khi rời ô hoặc Enter, không lưu từng chữ (địa chỉ gõ dở là địa chỉ sai).
function TextField({ label, hint, value, placeholder, onSave }: { label: string; hint?: string; value: string; placeholder: string; onSave: (v: string) => void }) {
  const [text, setText] = useState(value);
  useEffect(() => setText(value), [value]);
  const save = () => { if (text.trim() !== value) onSave(text.trim()); };
  return (
    <label className="flex flex-col gap-1">{label} {hint && <span className="text-xs text-muted">{hint}</span>}
      <input value={text} placeholder={placeholder} spellCheck={false} onChange={(e) => setText(e.target.value)} onBlur={save} onKeyDown={(e) => e.key === 'Enter' && save()} className={`${input} font-mono`} />
    </label>
  );
}

function Toggle({ label, hint, on, onChange, children }: { label: string; hint: string; on: boolean; onChange: (on: boolean) => void; children?: React.ReactNode }) {
  return (
    <div className="flex items-start gap-3">
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">{label}<span className="text-xs text-muted">{hint}</span></span>
      {children}
      <Switch on={on} label={label} onChange={onChange} />
    </div>
  );
}
