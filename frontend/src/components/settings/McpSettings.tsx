// Cài đặt – AI qua MCP (bước 31): bật / tắt, mức chạy (31b – AiRunSettings), nối vào app AI trên máy (76 – McpHosts), đoạn cấu hình mẫu cho từng client
// AI, các lệnh AI đã gọi gần đây.
import { useEffect, useState } from 'react';
import { MCPClients, MCPLog, MCPSeenClients, MCPTools } from '../../../wailsjs/go/app/App';
import { mcphost, mcpsrv, store } from '../../../wailsjs/go/models';
import { errorText } from '../../engineStore';
import { tr, useLang } from '../../i18n';
import Select from '../Select';
import { selectBox } from '../stepform/shared';
import { Switch } from '../Switch';
import AiRunSettings from './AiRunSettings';
import McpCallLog from './McpCallLog';
import McpHosts from './McpHosts';
import McpTools from './McpTools';
import { CopyButton, SettingCode } from './parts';

export default function McpSettings({ mcp, onChange }: { mcp: store.MCPSettings; onChange: (patch: Partial<store.MCPSettings>) => void }) {
  useLang();
  const enabled = mcp.enabled;
  const [clients, setClients] = useState<mcphost.ClientConfig[]>([]);
  const [client, setClient] = useState('Claude Desktop');
  const [log, setLog] = useState<mcpsrv.Call[]>([]);
  const [msg, setMsg] = useState('');
  const [tools, setTools] = useState<mcpsrv.ToolInfo[]>([]);
  const [seen, setSeen] = useState<string[]>([]);
  const [toolClient, setToolClient] = useState(''); // '' = mặc định chung

  useEffect(() => {
    if (!enabled) return;
    MCPClients().then(setClients).catch((e) => setMsg(errorText(e)));
    MCPLog().then(setLog).catch(() => {});
    MCPTools().then(setTools).catch(() => {});
    MCPSeenClients().then(setSeen).catch(() => {});
  }, [enabled]);

  const cfg = clients.find((c) => c.client === client) ?? clients[0];

  return (
    <>
      <label className="flex items-center justify-between gap-3">
        <span className="flex flex-col">{tr('mcp.title')}
          <span className="text-xs text-muted">{tr('mcp.hint')}</span>
        </span>
        <Switch on={enabled} onChange={(on) => onChange({ enabled: on })} label={tr('mcp.switch')} />
      </label>
      {enabled && (
        <>
          <AiRunSettings mcp={mcp} onChange={onChange} />
          <McpTools mcp={mcp} tools={tools} seen={seen} client={toolClient} onClient={setToolClient} onChange={onChange} />
          <McpHosts />
          {cfg && (
            <div className="flex flex-col gap-1 text-muted">
              <span className="text-xs">{tr('mcph.byHand')}</span>
              <span className="flex items-center gap-1.5">
                <Select value={cfg.client} onChange={setClient} options={clients.map((c) => ({ value: c.client, label: c.client }))}
                  className={`${selectBox} flex-1`} aria-label={tr('mcp.clientAria')} />
                <CopyButton text={cfg.text} label={tr('mcp.copyCfg')} />
              </span>
              <span className="text-xs">{cfg.where}</span>
              <SettingCode>{cfg.text}</SettingCode>
            </div>
          )}
          <McpCallLog calls={log} />
        </>
      )}
      {msg && <span className="text-xs text-muted">{msg}</span>}
    </>
  );
}
