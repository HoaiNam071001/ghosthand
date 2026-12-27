// Cài đặt → AI → Giới hạn AI (70) – chỉ hiển thị (app thật: AiPolicySettings; màn mẫu #demo-policy).
import { useState } from 'react';
import { useT } from '../../i18n';
import type { MsgKey } from '../../i18n/vi';
import type { AppInfo } from '../../flow/app';
import Segmented from '../Segmented';
import { AppPicker } from '../stepform/AppPicker';
import { Switch } from '../Switch';
import { addApps, addHost, AppRule, askAll, asksAll, hasAppRules, Mode, modeOf, notHidden, Rules, setMode } from './aiPolicy';
import RuleList from './RuleList';

type AppKey = 'denyApps' | 'hideApps' | 'onlyApps';
type HostKey = 'denyHosts' | 'onlyHosts';
const APP_LISTS: { key: AppKey; hint?: MsgKey }[] = [{ key: 'denyApps' }, { key: 'hideApps', hint: 'pol.hideApps.hint' }, { key: 'onlyApps', hint: 'pol.onlyApps.hint' }];
const HOST_LISTS: { key: HostKey; hint?: MsgKey }[] = [{ key: 'denyHosts' }, { key: 'onlyHosts', hint: 'pol.onlyHosts.hint' }];
const without = <T,>(l: T[] | undefined, i: number) => (l ?? []).filter((_, k) => k !== i);

export default function AiPolicyView({ rules, classes, privateApps, apps, appsError, onLoadApps, onChange }: {
  rules: Rules; classes: string[]; privateApps: AppRule[]; apps: AppInfo[]; appsError?: string; onLoadApps: () => void; onChange: (patch: Rules) => void;
}) {
  const t = useT();
  const [picking, setPicking] = useState<AppKey | null>(null);
  const toHide = notHidden(rules, privateApps);
  const head = 'mt-2 border-t border-line pt-3 font-semibold';
  return (
    <>
      <span className="text-xs text-muted">{t('pol.desc')}</span>
      <label className="flex items-center justify-between gap-3">
        <span className="flex flex-col">{t('pol.risky')}<span className="text-xs text-muted">{t('pol.risky.hint')}</span></span>
        <Switch on={!rules.skipRisky} onChange={(on) => onChange({ skipRisky: !on })} label={t('pol.risky')} />
      </label>

      <span className={head}>{t('pol.apps')}</span>
      {toHide.length > 0 && (
        <button onClick={() => onChange({ hideApps: addApps(rules.hideApps, toHide) })} className="self-start rounded-control border border-line px-3 py-1.5 text-left hover:bg-hover">
          {t('pol.private', { list: toHide.map((a) => a.name).join(', ') })}
        </button>
      )}
      {APP_LISTS.map(({ key, hint }) => (
        <div key={key} className="flex flex-col gap-1.5">
          <RuleList label={t(`pol.${key}`)} hint={hint && t(hint)} placeholder={t('pol.appPh')} items={(rules[key] ?? []).map((a) => ({ text: a.name || a.id || '', title: a.id }))}
            onAdd={(name) => onChange({ [key]: addApps(rules[key], [{ name }]) })} onRemove={(i) => onChange({ [key]: without(rules[key], i) })}>
            <button type="button" aria-expanded={picking === key} onClick={() => { if (picking !== key) onLoadApps(); setPicking(picking === key ? null : key); }}
              className="h-[34px] rounded-control border border-line px-3 hover:bg-hover">{t(picking === key ? 'pol.close' : 'ap.pickRunning')}</button>
          </RuleList>
          {picking === key && <AppPicker apps={apps} error={appsError} onRefresh={onLoadApps}
            onPick={(a) => { onChange({ [key]: addApps(rules[key], [{ id: a.id, name: a.name }]) }); setPicking(null); }} />}
        </div>
      ))}
      {hasAppRules(rules) && <span className="text-xs text-muted">{t('pol.shellNote')}</span>}

      <span className={head}>{t('pol.hosts')}</span>
      {HOST_LISTS.map(({ key, hint }) => (
        <RuleList key={key} label={t(`pol.${key}`)} hint={hint && t(hint)} placeholder={t('pol.hostPh')} items={(rules[key] ?? []).map((text) => ({ text }))}
          onAdd={(h) => onChange({ [key]: addHost(rules[key], h) })} onRemove={(i) => onChange({ [key]: without(rules[key], i) })} />
      ))}
      <span className="text-xs text-muted">{t('pol.hostNote')}</span>

      <span className={head}>{t('pol.classes')}</span>
      <label className="flex items-center justify-between gap-3">
        <span className="flex flex-col">{t('pol.stepwise')}<span className="text-xs text-muted">{t('pol.stepwise.hint')}</span></span>
        <Switch on={asksAll(rules, classes)} onChange={(on) => onChange(on ? askAll(rules, classes) : { ask: [] })} label={t('pol.stepwise')} />
      </label>
      {classes.map((c) => {
        const label = t(`apv.do.${c}` as MsgKey);
        return (
          <div key={c} className="flex items-center justify-between gap-3">
            <span>{label}</span>
            <Segmented<Mode> value={modeOf(rules, c)} label={label} onChange={(m) => onChange(setMode(rules, c, m))}
              options={[{ id: 'allow', label: t('pol.allow') }, { id: 'ask', label: t('pol.ask') }, { id: 'deny', label: t('pol.deny') }]} />
          </div>
        );
      })}
    </>
  );
}
