// Danh sách app AI trên máy (bước 76 C5): chấm trạng thái, nút Nối / Gỡ / Trỏ về bản này – chỉ hiển thị, dùng chung cho #demo-mcp.
import { mcphost } from '../../../wailsjs/go/models';
import { useT } from '../../i18n';
import { CopyButton, SettingCode } from './parts';

type Props = {
  list: mcphost.Info[]; busy: string; done: string; // done = id vừa nối / gỡ → nhắc mở lại app đó
  onConnect: (h: mcphost.Info, replace: boolean) => void; onDisconnect: (h: mcphost.Info) => void;
};

const DOT: Record<string, string> = { ok: 'bg-ok', none: 'bg-line-strong', other: 'bg-warn', missing: 'bg-danger', manual: 'bg-warn' };

export default function McpHostList({ list, busy, done, onConnect, onDisconnect }: Props) {
  const t = useT();
  const found = list.filter((h) => h.state !== 'absent');
  const absent = list.filter((h) => h.state === 'absent').map((h) => h.name);
  const stateText = (h: mcphost.Info) => {
    switch (h.state) {
      case 'ok': return t('mcph.ok');
      case 'other': return t('mcph.other', { target: h.target ?? '' });
      case 'missing': return t('mcph.missing', { target: h.target ?? '' });
      case 'manual': return t('mcph.manual', { reason: h.reason ?? '' });
      default: return t('mcph.none');
    }
  };
  return (
    <div className="flex flex-col gap-1.5">
      <span className="flex flex-col">{t('mcph.title')}<span className="text-xs text-muted">{t('mcph.hint')}</span></span>
      <ul className="flex flex-col gap-1">
        {found.map((h) => (
          <li key={h.id} className="flex flex-col gap-1 rounded-control border border-line p-2">
            <div className="flex items-center gap-2">
              <span aria-hidden className={`h-2 w-2 flex-none rounded-full ${DOT[h.state] ?? 'bg-line-strong'}`} />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate font-medium">{h.name}</span>
                <span className="truncate font-mono text-xs text-muted" title={h.path}>{h.path}</span>
              </span>
              <HostButton host={h} busy={busy === h.id} onConnect={onConnect} onDisconnect={onDisconnect} />
            </div>
            <span className="text-xs break-all text-muted">{stateText(h)}{done === h.id && ` – ${t('mcph.reopen')}`}</span>
            {h.state === 'manual' && h.snippet && (
              <span className="flex items-start gap-1.5"><span className="min-w-0 flex-1"><SettingCode>{h.snippet}</SettingCode></span>
                <CopyButton text={h.snippet} label={t('mcp.copyCfg')} /></span>
            )}
          </li>
        ))}
      </ul>
      {absent.length > 0 && <span className="text-xs text-muted">{t('mcph.absent', { names: absent.join(', ') })}</span>}
    </div>
  );
}

function HostButton({ host: h, busy, onConnect, onDisconnect }: { host: mcphost.Info; busy: boolean } & Pick<Props, 'onConnect' | 'onDisconnect'>) {
  const t = useT();
  if (h.state === 'manual') return null;
  const on = h.state === 'ok';
  const label = on ? t('mcph.disconnect') : h.state === 'none' ? t('mcph.connect') : t('mcph.repoint');
  return (
    <button disabled={busy} aria-label={`${label} – ${h.name}`} onClick={() => (on ? onDisconnect(h) : onConnect(h, h.state === 'other'))}
      className="flex-none rounded-control border border-line px-3 py-1 text-xs hover:bg-hover disabled:opacity-40">{label}</button>
  );
}
