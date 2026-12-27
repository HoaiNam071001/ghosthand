// Cài đặt → AI → Giới hạn AI: nối Go (loại thao tác, app riêng tư, app đang chạy) với AiPolicyView.
import { useEffect, useState } from 'react';
import { ListApps, PolicyClasses, PrivateApps } from '../../../wailsjs/go/app/App';
import { errorText } from '../../engineStore';
import type { AppInfo } from '../../flow/app';
import type { AppRule, Rules } from './aiPolicy';
import AiPolicyView from './AiPolicyView';

export default function AiPolicySettings({ rules, onChange, onError }: { rules: Rules; onChange: (patch: Rules) => void; onError: (msg: string) => void }) {
  const [classes, setClasses] = useState<string[]>([]);
  const [privateApps, setPrivateApps] = useState<AppRule[]>([]);
  const [apps, setApps] = useState<AppInfo[]>([]);
  const [appsError, setAppsError] = useState('');
  useEffect(() => {
    PolicyClasses().then((c) => setClasses(c ?? [])).catch((e) => onError(errorText(e)));
    PrivateApps().then((a) => setPrivateApps(a ?? [])).catch((e) => onError(errorText(e)));
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const load = () => ListApps().then((a) => { setApps(a ?? []); setAppsError(''); }).catch((e) => setAppsError(errorText(e)));
  return <AiPolicyView rules={rules} classes={classes} privateApps={privateApps} apps={apps} appsError={appsError} onLoadApps={load} onChange={onChange} />;
}
